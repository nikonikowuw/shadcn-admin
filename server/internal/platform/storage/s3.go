package storage

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	driverS3           = "s3"
	emptyPayloadSHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	s3MaxErrorSnippet  = 512
)

var (
	// s3PrefixPattern restricts the key prefix so canonical URIs need no extra escaping.
	s3PrefixPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9/_-]{0,63}$`)
	// s3MetaKeyPattern filters metadata header names to valid, header-safe tokens.
	s3MetaKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)
)

// S3Config configures an S3-compatible object store (AWS S3, MinIO, Cloudflare R2, ...).
type S3Config struct {
	Endpoint        string
	Region          string
	Bucket          string
	AccessKeyID     string
	SecretAccessKey string
	PathStyle       bool
	Prefix          string
}

// S3Store implements Store against any S3-compatible endpoint using hand-rolled
// AWS Signature Version 4, so multi-replica deployments share object storage
// without adding an SDK dependency.
type S3Store struct {
	cfg      S3Config
	endpoint *url.URL
	client   *http.Client
}

// NewS3Store validates cfg and constructs an S3-compatible store.
func NewS3Store(rawCfg *S3Config) (*S3Store, error) {
	if rawCfg == nil {
		return nil, errors.New("s3 config must not be nil")
	}
	cfg := *rawCfg
	rawEndpoint := strings.TrimSpace(cfg.Endpoint)
	if rawEndpoint == "" {
		return nil, errors.New("s3 endpoint must not be empty")
	}
	endpoint, err := url.Parse(rawEndpoint)
	if err != nil || endpoint.Scheme == "" || endpoint.Host == "" {
		return nil, fmt.Errorf("s3 endpoint %q must be an absolute URL", cfg.Endpoint)
	}
	if strings.TrimSpace(cfg.Bucket) == "" {
		return nil, errors.New("s3 bucket must not be empty")
	}
	if strings.TrimSpace(cfg.Region) == "" {
		cfg.Region = "us-east-1"
	}
	if strings.TrimSpace(cfg.AccessKeyID) == "" || strings.TrimSpace(cfg.SecretAccessKey) == "" {
		return nil, errors.New("s3 access_key_id and secret_access_key must not be empty")
	}
	cfg.Prefix = strings.Trim(strings.TrimSpace(cfg.Prefix), "/")
	if cfg.Prefix != "" && !s3PrefixPattern.MatchString(cfg.Prefix) {
		return nil, fmt.Errorf("s3 prefix %q must match %s", cfg.Prefix, s3PrefixPattern.String())
	}
	return &S3Store{
		cfg:      cfg,
		endpoint: endpoint,
		client:   &http.Client{Timeout: 5 * time.Minute},
	}, nil
}

// Driver returns the driver identifier ("s3").
func (s *S3Store) Driver() string {
	return driverS3
}

// Put spools the payload to a temporary file to obtain its exact size and SHA-256
// (both required by SigV4), then uploads it with a single signed PUT.
func (s *S3Store) Put(ctx context.Context, key string, r io.Reader, opts PutOptions) (PutResult, error) {
	if err := ctx.Err(); err != nil {
		return PutResult{}, err
	}
	_, canonicalKey, err := canonicalizeKey(key)
	if err != nil {
		return PutResult{}, err
	}

	spool, err := os.CreateTemp("", "s3-put-*")
	if err != nil {
		return PutResult{}, fmt.Errorf("create s3 upload spool: %w", err)
	}
	spoolName := spool.Name()
	defer removeSpoolFile(spoolName)

	src := r
	if opts.MaxBytes > 0 {
		src = io.LimitReader(r, opts.MaxBytes+1)
	}
	hasher := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(spool, hasher), src)
	if copyErr != nil {
		closeErr := spool.Close()
		return PutResult{}, errors.Join(fmt.Errorf("spool s3 upload: %w", copyErr), closeErr)
	}
	if opts.MaxBytes > 0 && written > opts.MaxBytes {
		closeErr := spool.Close()
		return PutResult{}, errors.Join(ErrTooLarge, closeErr)
	}
	if closeErr := spool.Close(); closeErr != nil {
		return PutResult{}, fmt.Errorf("close s3 upload spool: %w", closeErr)
	}
	payloadHash := hex.EncodeToString(hasher.Sum(nil))

	var body io.Reader = http.NoBody
	var file *os.File
	if written > 0 {
		file, err = os.Open(spoolName) //nolint:gosec // G304: spoolName comes from os.CreateTemp, not user input
		if err != nil {
			return PutResult{}, fmt.Errorf("open s3 upload spool: %w", err)
		}
		body = file
	}

	req, err := s.newRequest(ctx, http.MethodPut, canonicalKey, body)
	if err != nil {
		if file != nil {
			closeErr := file.Close()
			return PutResult{}, errors.Join(err, closeErr)
		}
		return PutResult{}, err
	}
	req.ContentLength = written
	if opts.ContentType != "" {
		req.Header.Set("Content-Type", opts.ContentType)
	}
	sanitizeMetadata(opts.Metadata, req.Header)
	s.sign(req, payloadHash, time.Now())

	resp, doErr := s.client.Do(req)
	// http.Transport closes the request body (*os.File) once the request completes.
	if doErr != nil {
		return PutResult{}, fmt.Errorf("s3 put object: %w", doErr)
	}
	defer resp.Body.Close() //nolint:errcheck // response body close error is not actionable for PUT
	if statusErr := s.statusError(resp); statusErr != nil {
		return PutResult{}, statusErr
	}

	return PutResult{
		Key:    canonicalKey,
		Size:   written,
		SHA256: payloadHash,
	}, nil
}

// Open streams a stored object for reading.
func (s *S3Store) Open(ctx context.Context, key string) (io.ReadCloser, error) {
	req, _, err := s.signedRequest(ctx, http.MethodGet, key)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("s3 get object: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close() //nolint:errcheck // error path: body is discarded
		if statusErr := s.statusError(resp); statusErr != nil {
			return nil, statusErr
		}
		return nil, fmt.Errorf("s3 get object: unexpected status %d", resp.StatusCode)
	}
	return resp.Body, nil
}

// Stat returns size metadata for a stored object without downloading it.
func (s *S3Store) Stat(ctx context.Context, key string) (ObjectInfo, error) {
	req, canonicalKey, err := s.signedRequest(ctx, http.MethodHead, key)
	if err != nil {
		return ObjectInfo{}, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return ObjectInfo{}, fmt.Errorf("s3 head object: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck // HEAD responses carry no body
	if statusErr := s.statusError(resp); statusErr != nil {
		return ObjectInfo{}, statusErr
	}

	return ObjectInfo{
		Key:  canonicalKey,
		Size: resp.ContentLength,
	}, nil
}

// Delete removes a stored object if it exists (idempotent).
func (s *S3Store) Delete(ctx context.Context, key string) error {
	req, _, err := s.signedRequest(ctx, http.MethodDelete, key)
	if err != nil {
		return err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("s3 delete object: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck // DELETE responses carry no actionable body
	// S3 returns 204 on delete and 404 when already gone; both are success here.
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNotFound {
		return nil
	}
	return s.statusError(resp)
}

func (s *S3Store) signedRequest(ctx context.Context, method, key string) (*http.Request, string, error) {
	_, canonicalKey, err := canonicalizeKey(key)
	if err != nil {
		return nil, "", err
	}
	req, err := s.newRequest(ctx, method, canonicalKey, nil)
	if err != nil {
		return nil, "", err
	}
	s.sign(req, emptyPayloadSHA256, time.Now())
	return req, canonicalKey, nil
}

func (s *S3Store) newRequest(ctx context.Context, method, key string, body io.Reader) (*http.Request, error) {
	target, host := s.objectURL(key)
	req, err := http.NewRequestWithContext(ctx, method, target.String(), body)
	if err != nil {
		return nil, fmt.Errorf("build s3 request: %w", err)
	}
	req.Host = host
	return req, nil
}

// objectURL builds either path-style (<endpoint>/<bucket>/<key>) or virtual-hosted
// (<bucket>.<host>/<key>) URLs depending on cfg.PathStyle.
func (s *S3Store) objectURL(canonicalKey string) (target *url.URL, host string) {
	fullKey := canonicalKey
	if s.cfg.Prefix != "" {
		fullKey = s.cfg.Prefix + "/" + canonicalKey
	}
	u := *s.endpoint
	base := strings.TrimRight(u.Path, "/")
	host = u.Host
	if s.cfg.PathStyle {
		u.Path = base + "/" + s.cfg.Bucket + "/" + fullKey
	} else {
		host = s.cfg.Bucket + "." + u.Host
		u.Host = host
		u.Path = base + "/" + fullKey
	}
	return &u, host
}

// statusError converts a non-2xx S3 response into a storage error. The caller
// remains responsible for closing resp.Body.
func (s *S3Store) statusError(resp *http.Response) error {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, s3MaxErrorSnippet))
	snippet := strings.TrimSpace(string(body))
	if readErr != nil && snippet == "" {
		snippet = readErr.Error()
	}

	switch resp.StatusCode {
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusRequestEntityTooLarge:
		return ErrTooLarge
	default:
		return fmt.Errorf("s3 request failed with status %d: %s", resp.StatusCode, snippet)
	}
}

// removeSpoolFile cleans up the temporary upload spool; a failure to remove it
// is not actionable because the Put outcome has already been decided.
func removeSpoolFile(path string) {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return
	}
}

func sanitizeMetadata(metadata map[string]string, header http.Header) {
	for k, v := range metadata {
		key := strings.ToLower(strings.TrimSpace(k))
		if !s3MetaKeyPattern.MatchString(key) {
			continue
		}
		header.Set("X-Amz-Meta-"+key, v)
	}
}

// sign attaches SigV4 headers covering host, content-type, every x-amz-* header,
// and the payload hash, so S3-compatible endpoints accept the request as-is.
func (s *S3Store) sign(req *http.Request, payloadHash string, now time.Time) {
	amzDate := now.UTC().Format("20060102T150405Z")
	dateStamp := now.UTC().Format("20060102")
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)

	headerNames := []string{"host"}
	for name := range req.Header {
		lower := strings.ToLower(name)
		if lower == "content-type" || strings.HasPrefix(lower, "x-amz-") {
			headerNames = append(headerNames, lower)
		}
	}
	sort.Strings(headerNames)

	var canonicalHeaders strings.Builder
	signedNames := make([]string, 0, len(headerNames))
	for _, name := range headerNames {
		var value string
		if name == "host" {
			value = req.Host
		} else {
			value = strings.Join(req.Header.Values(http.CanonicalHeaderKey(name)), ",")
		}
		canonicalHeaders.WriteString(name)
		canonicalHeaders.WriteByte(':')
		canonicalHeaders.WriteString(collapseSpaces(value))
		canonicalHeaders.WriteByte('\n')
		signedNames = append(signedNames, name)
	}
	signedHeaders := strings.Join(signedNames, ";")

	canonicalURI := req.URL.EscapedPath()
	if canonicalURI == "" {
		canonicalURI = "/"
	}
	canonicalRequest := strings.Join([]string{
		req.Method,
		canonicalURI,
		"",
		canonicalHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	scope := dateStamp + "/" + s.cfg.Region + "/s3/aws4_request"
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	signature := hex.EncodeToString(hmacSHA256(s.signingKey(dateStamp), stringToSign))
	req.Header.Set("Authorization", fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.cfg.AccessKeyID, scope, signedHeaders, signature,
	))
}

func (s *S3Store) signingKey(dateStamp string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+s.cfg.SecretAccessKey), dateStamp)
	kRegion := hmacSHA256(kDate, s.cfg.Region)
	kService := hmacSHA256(kRegion, "s3")
	return hmacSHA256(kService, "aws4_request")
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}

func collapseSpaces(value string) string {
	return strings.Join(strings.Fields(value), " ")
}
