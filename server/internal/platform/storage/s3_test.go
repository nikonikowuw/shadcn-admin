package storage

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

// fakeS3 is a minimal S3-compatible endpoint that verifies SigV4 signatures and
// stores objects in memory for store contract tests.
type fakeS3 struct {
	t *testing.T

	accessKey string
	secretKey string
	region    string
	bucket    string

	mu          sync.Mutex
	objects     map[string][]byte
	contentType map[string]string
	meta        map[string]map[string]string
}

func newFakeS3(t *testing.T) *fakeS3 {
	t.Helper()
	return &fakeS3{
		t:           t,
		accessKey:   "test-access-key",
		secretKey:   "test-secret-key",
		region:      "us-east-1",
		bucket:      "tianshu-files",
		objects:     make(map[string][]byte),
		contentType: make(map[string]string),
		meta:        make(map[string]map[string]string),
	}
}

func (f *fakeS3) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if err := f.verifySignature(r); err != nil {
		f.t.Errorf("signature verification failed: %v", err)
		http.Error(w, "signature mismatch", http.StatusForbidden)
		return
	}

	prefix := "/" + f.bucket + "/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		f.t.Errorf("unexpected object path %q (want prefix %q)", r.URL.Path, prefix)
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	key := strings.TrimPrefix(r.URL.Path, prefix)

	f.mu.Lock()
	defer f.mu.Unlock()

	switch r.Method {
	case http.MethodPut:
		if slices.Contains(r.TransferEncoding, "chunked") || r.ContentLength < 0 {
			f.t.Errorf("PUT must send explicit Content-Length instead of chunked transfer encoding")
			http.Error(w, "length required", http.StatusLengthRequired)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "read body", http.StatusInternalServerError)
			return
		}
		if got := sha256Hex(body); got != r.Header.Get("X-Amz-Content-Sha256") {
			f.t.Errorf("payload hash mismatch: got %s, header %s", got, r.Header.Get("X-Amz-Content-Sha256"))
			http.Error(w, "hash mismatch", http.StatusBadRequest)
			return
		}
		f.objects[key] = body
		f.contentType[key] = r.Header.Get("Content-Type")
		meta := make(map[string]string)
		for name, values := range r.Header {
			lower := strings.ToLower(name)
			if strings.HasPrefix(lower, "x-amz-meta-") {
				meta[strings.TrimPrefix(lower, "x-amz-meta-")] = strings.Join(values, ",")
			}
		}
		f.meta[key] = meta
		w.WriteHeader(http.StatusOK)
	case http.MethodGet:
		body, ok := f.objects[key]
		if !ok {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		_, _ = w.Write(body)
	case http.MethodHead:
		body, ok := f.objects[key]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		w.WriteHeader(http.StatusOK)
	case http.MethodDelete:
		if _, ok := f.objects[key]; !ok {
			http.NotFound(w, r)
			return
		}
		delete(f.objects, key)
		w.WriteHeader(http.StatusNoContent)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (f *fakeS3) verifySignature(r *http.Request) error {
	auth := r.Header.Get("Authorization")
	const scheme = "AWS4-HMAC-SHA256 "
	if !strings.HasPrefix(auth, scheme) {
		return fmt.Errorf("missing AWS4-HMAC-SHA256 Authorization header, got %q", auth)
	}
	var credential, signedHeaders, signature string
	for _, part := range strings.Split(strings.TrimPrefix(auth, scheme), ", ") {
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			return fmt.Errorf("malformed authorization part %q", part)
		}
		switch k {
		case "Credential":
			credential = v
		case "SignedHeaders":
			signedHeaders = v
		case "Signature":
			signature = v
		}
	}
	credParts := strings.Split(credential, "/")
	if len(credParts) != 5 {
		return fmt.Errorf("malformed credential %q", credential)
	}
	if credParts[0] != f.accessKey || credParts[2] != f.region || credParts[3] != "s3" || credParts[4] != "aws4_request" {
		return fmt.Errorf("unexpected credential scope %q", credential)
	}

	amzDate := r.Header.Get("X-Amz-Date")
	if len(amzDate) < 8 {
		return fmt.Errorf("missing or malformed X-Amz-Date %q", amzDate)
	}
	dateStamp := amzDate[:8]
	if credParts[1] != dateStamp {
		return fmt.Errorf("credential date %q does not match X-Amz-Date %q", credParts[1], amzDate)
	}

	payloadHash := r.Header.Get("X-Amz-Content-Sha256")
	names := strings.Split(signedHeaders, ";")
	for _, required := range []string{"host", "x-amz-content-sha256", "x-amz-date"} {
		if !slices.Contains(names, required) {
			return fmt.Errorf("signed headers %q missing %q", signedHeaders, required)
		}
	}
	var canonHeaders strings.Builder
	for _, name := range names {
		var value string
		if name == "host" {
			value = r.Host
		} else {
			value = strings.Join(r.Header.Values(http.CanonicalHeaderKey(name)), ",")
		}
		canonHeaders.WriteString(name)
		canonHeaders.WriteByte(':')
		canonHeaders.WriteString(collapseSpaces(value))
		canonHeaders.WriteByte('\n')
	}
	canonicalRequest := strings.Join([]string{
		r.Method,
		r.URL.EscapedPath(),
		"",
		canonHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")
	scope := dateStamp + "/" + f.region + "/s3/aws4_request"
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	secret := f.secretKey
	kDate := hmacSHA256([]byte("AWS4"+secret), dateStamp)
	kRegion := hmacSHA256(kDate, f.region)
	kService := hmacSHA256(kRegion, "s3")
	expected := hex.EncodeToString(hmacSHA256(hmacSHA256(kService, "aws4_request"), stringToSign))
	if expected != signature {
		return fmt.Errorf("signature %s does not match expected %s", signature, expected)
	}
	return nil
}

func newTestS3Store(t *testing.T, fake *fakeS3, endpoint string) *S3Store {
	t.Helper()
	store, err := NewS3Store(&S3Config{
		Endpoint:        endpoint,
		Region:          fake.region,
		Bucket:          fake.bucket,
		AccessKeyID:     fake.accessKey,
		SecretAccessKey: fake.secretKey,
		PathStyle:       true,
		Prefix:          "tianshu",
	})
	if err != nil {
		t.Fatalf("NewS3Store: %v", err)
	}
	return store
}

func TestS3StorePutOpenStatDelete(t *testing.T) {
	fake := newFakeS3(t)
	server := httptest.NewServer(fake)
	defer server.Close()

	store := newTestS3Store(t, fake, server.URL)
	ctx := context.Background()
	key, err := BuildKey("attachment", uuid.New())
	if err != nil {
		t.Fatalf("BuildKey: %v", err)
	}
	payload := []byte("hello from s3 store")

	res, err := store.Put(ctx, key, bytes.NewReader(payload), PutOptions{
		ContentType: "image/png",
		MaxBytes:    1024,
		Metadata:    map[string]string{"biz-type": "user_avatar"},
	})
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if res.Key != key || res.Size != int64(len(payload)) {
		t.Fatalf("unexpected Put result: %+v", res)
	}

	fake.mu.Lock()
	stored := fake.objects["tianshu/"+key]
	contentType := fake.contentType["tianshu/"+key]
	meta := fake.meta["tianshu/"+key]
	fake.mu.Unlock()
	if !bytes.Equal(stored, payload) {
		t.Fatalf("stored payload mismatch: %q", stored)
	}
	if contentType != "image/png" {
		t.Fatalf("expected content-type image/png, got %q", contentType)
	}
	if meta["biz-type"] != "user_avatar" {
		t.Fatalf("expected x-amz-meta-biz-type metadata, got %v", meta)
	}

	rc, err := store.Open(ctx, key)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	got, readErr := io.ReadAll(rc)
	closeErr := rc.Close()
	if readErr != nil || closeErr != nil {
		t.Fatalf("read object: %v / close: %v", readErr, closeErr)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("Open payload mismatch: %q", got)
	}

	info, err := store.Stat(ctx, key)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if info.Key != key || info.Size != int64(len(payload)) {
		t.Fatalf("unexpected Stat result: %+v", info)
	}

	if err := store.Delete(ctx, key); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	// Delete is idempotent even when the object is already gone.
	if err := store.Delete(ctx, key); err != nil {
		t.Fatalf("second Delete: %v", err)
	}
	if _, err := store.Open(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound after delete, got %v", err)
	}
	if _, err := store.Stat(ctx, key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected Stat ErrNotFound after delete, got %v", err)
	}
	if store.Driver() != "s3" {
		t.Fatalf("expected driver s3, got %q", store.Driver())
	}
}

func TestS3StoreCanonicalizesNonCanonicalKeysAndEmptyPut(t *testing.T) {
	fake := newFakeS3(t)
	server := httptest.NewServer(fake)
	defer server.Close()

	store := newTestS3Store(t, fake, server.URL)
	ctx := context.Background()
	id := uuid.New()
	canonical := "avatar/" + id.String()
	nonCanonical := "  Avatar/" + strings.ToUpper(strings.ReplaceAll(id.String(), "-", "")) + " "

	// Empty 0-byte upload must send Content-Length: 0 (no chunked transfer encoding)
	// and normalize the key consistently across Put, Open, Stat, and Delete.
	res, err := store.Put(ctx, nonCanonical, bytes.NewReader(nil), PutOptions{
		ContentType: "application/octet-stream",
	})
	if err != nil {
		t.Fatalf("Put empty object: %v", err)
	}
	if res.Key != canonical || res.Size != 0 || res.SHA256 != emptyPayloadSHA256 {
		t.Fatalf("unexpected empty Put result: %+v", res)
	}

	info, err := store.Stat(ctx, nonCanonical)
	if err != nil {
		t.Fatalf("Stat with non-canonical key: %v", err)
	}
	if info.Key != canonical || info.Size != 0 {
		t.Fatalf("unexpected Stat result: %+v", info)
	}

	rc, err := store.Open(ctx, nonCanonical)
	if err != nil {
		t.Fatalf("Open with non-canonical key: %v", err)
	}
	body, readErr := io.ReadAll(rc)
	closeErr := rc.Close()
	if readErr != nil || closeErr != nil || len(body) != 0 {
		t.Fatalf("unexpected Open result: len=%d readErr=%v closeErr=%v", len(body), readErr, closeErr)
	}

	if err := store.Delete(ctx, nonCanonical); err != nil {
		t.Fatalf("Delete with non-canonical key: %v", err)
	}
	if _, err := store.Stat(ctx, canonical); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected object deleted under canonical key, got %v", err)
	}
}

func TestS3StorePutEnforcesMaxBytes(t *testing.T) {
	fake := newFakeS3(t)
	server := httptest.NewServer(fake)
	defer server.Close()

	store := newTestS3Store(t, fake, server.URL)
	key, err := BuildKey("attachment", uuid.New())
	if err != nil {
		t.Fatalf("BuildKey: %v", err)
	}
	_, err = store.Put(context.Background(), key, bytes.NewReader([]byte("too-large-payload")), PutOptions{
		MaxBytes: 4,
	})
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("expected ErrTooLarge, got %v", err)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.objects) != 0 {
		t.Fatalf("expected no object persisted, got %d", len(fake.objects))
	}
}

func TestS3StoreRejectsInvalidKeys(t *testing.T) {
	store, err := NewS3Store(&S3Config{
		Endpoint:        "http://127.0.0.1:9000",
		Bucket:          "bucket",
		AccessKeyID:     "ak",
		SecretAccessKey: "sk",
	})
	if err != nil {
		t.Fatalf("NewS3Store: %v", err)
	}
	for _, key := range []string{"", "../escape", "ns/not-a-uuid", "a/b/c"} {
		if _, putErr := store.Put(context.Background(), key, strings.NewReader("x"), PutOptions{}); !errors.Is(putErr, ErrInvalidKey) {
			t.Errorf("expected ErrInvalidKey for Put(%q), got %v", key, putErr)
		}
		if _, openErr := store.Open(context.Background(), key); !errors.Is(openErr, ErrInvalidKey) {
			t.Errorf("expected ErrInvalidKey for Open(%q), got %v", key, openErr)
		}
	}
}

func TestS3StoreConfigValidationAndURLStyle(t *testing.T) {
	if _, err := NewS3Store(nil); err == nil {
		t.Fatal("expected nil config to fail")
	}
	if _, err := NewS3Store(&S3Config{}); err == nil {
		t.Fatal("expected empty endpoint to fail")
	}
	if _, err := NewS3Store(&S3Config{Endpoint: "not-a-url", Bucket: "b", AccessKeyID: "a", SecretAccessKey: "s"}); err == nil {
		t.Fatal("expected invalid endpoint URL to fail")
	}
	if _, err := NewS3Store(&S3Config{Endpoint: "http://localhost:9000", Bucket: "b"}); err == nil {
		t.Fatal("expected missing credentials to fail")
	}
	if _, err := NewS3Store(&S3Config{
		Endpoint: "http://localhost:9000", Bucket: "b", AccessKeyID: "a", SecretAccessKey: "s", Prefix: "Bad Prefix!",
	}); err == nil {
		t.Fatal("expected invalid prefix to fail")
	}

	store, err := NewS3Store(&S3Config{
		Endpoint:        "https://s3.example.com/base",
		Region:          "eu-west-1",
		Bucket:          "tianshu",
		AccessKeyID:     "a",
		SecretAccessKey: "s",
		PathStyle:       false,
		Prefix:          "files",
	})
	if err != nil {
		t.Fatalf("NewS3Store virtual-hosted: %v", err)
	}
	target, host := store.objectURL("attachment/" + uuid.NewString())
	if host != "tianshu.s3.example.com" {
		t.Fatalf("expected virtual-hosted host, got %q", host)
	}
	if !strings.HasPrefix(target.Path, "/base/files/attachment/") {
		t.Fatalf("expected prefix-aware virtual-hosted path, got %q", target.Path)
	}

	pathStore, err := NewS3Store(&S3Config{
		Endpoint:        "http://localhost:9000",
		Bucket:          "tianshu",
		AccessKeyID:     "a",
		SecretAccessKey: "s",
		PathStyle:       true,
	})
	if err != nil {
		t.Fatalf("NewS3Store path style: %v", err)
	}
	pathTarget, _ := pathStore.objectURL("attachment/" + uuid.NewString())
	if !strings.HasPrefix(pathTarget.Path, "/tianshu/attachment/") {
		t.Fatalf("expected path-style object URL, got %q", pathTarget.Path)
	}
	if _, parseErr := url.Parse(pathTarget.String()); parseErr != nil {
		t.Fatalf("generated URL must parse: %v", parseErr)
	}
}
