package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	sniffBytes      = 512
	maxFilenameLen  = 255
	mimeOctetStream = "application/octet-stream"
	mimeZIP         = "application/zip"
	mimePDF         = "application/pdf"
	mimeJSON        = "application/json"
	mimeCSV         = "text/csv"
	mimePlain       = "text/plain"
	mimeDOCX        = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	mimeXLSX        = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	mimePPTX        = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
)

// SniffResult contains server-derived file metadata validated from magic bytes.
type SniffResult struct {
	OriginalName string
	Ext          string
	MIMEType     string
}

// ValidationPolicy restricts permitted MIME types for an upload category.
type ValidationPolicy struct {
	AllowedMIMEs map[string]struct{}
}

// NewMIMEAllowlist constructs a normalized allowlist set from MIME strings.
func NewMIMEAllowlist(mimes ...string) map[string]struct{} {
	out := make(map[string]struct{}, len(mimes))
	for _, m := range mimes {
		norm := normalizeMIME(m)
		if norm != "" {
			out[norm] = struct{}{}
		}
	}
	return out
}

// SniffAndValidate reads up to 512 leading bytes from r to verify the actual
// file signature against policy.AllowedMIMEs, then returns a reconstructed
// io.Reader that yields the full original stream without data loss.
func SniffAndValidate(r io.Reader, filename string, policy ValidationPolicy) (SniffResult, io.Reader, error) {
	if r == nil {
		return SniffResult{}, nil, ErrEmptyFile
	}

	safeName := SanitizeFilename(filename)
	ext := strings.ToLower(filepath.Ext(safeName))

	buf := make([]byte, sniffBytes)
	n, err := io.ReadFull(r, buf)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return SniffResult{}, nil, fmt.Errorf("read file header: %w", err)
	}
	if n == 0 {
		return SniffResult{}, nil, ErrEmptyFile
	}
	header := buf[:n]

	detected := detectCanonicalMIME(header, ext)
	if _, ok := policy.AllowedMIMEs[detected]; !ok {
		return SniffResult{}, nil, fmt.Errorf("%w: detected %s", ErrInvalidMIME, detected)
	}

	// Ensure stored extension matches a safe canonical value when absent or misleading.
	if ext == "" || !isSafeExtension(ext) {
		ext = defaultExtensionForMIME(detected)
	}

	reconstructed := io.MultiReader(bytes.NewReader(header), r)
	return SniffResult{
		OriginalName: safeName,
		Ext:          ext,
		MIMEType:     detected,
	}, reconstructed, nil
}

// IsSafeInlineImage reports whether mimeType may be rendered inline safely
// in browsers (explicitly excluding SVG and HTML to eliminate stored XSS).
func IsSafeInlineImage(mimeType string) bool {
	switch normalizeMIME(mimeType) {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
		return true
	default:
		return false
	}
}

// SanitizeFilename strips directory paths, control characters, quotes, and
// caps length to 255 UTF-8 bytes while preserving the extension.
func SanitizeFilename(raw string) string {
	cleaned := strings.ReplaceAll(raw, "\\", "/")
	base := filepath.Base(strings.TrimSpace(cleaned))

	var b strings.Builder
	b.Grow(len(base))
	for _, r := range base {
		if unicode.IsControl(r) || r == '"' || r == '/' || r == '\\' {
			continue
		}
		b.WriteRune(r)
	}

	name := strings.TrimSpace(b.String())
	if name == "" || name == "." || name == ".." {
		return "file"
	}
	if len(name) <= maxFilenameLen {
		return name
	}

	ext := filepath.Ext(name)
	if len(ext) > 32 {
		ext = ""
	}
	maxStem := maxFilenameLen - len(ext)
	stem := name[:len(name)-len(ext)]
	for len(stem) > maxStem {
		_, size := utf8.DecodeLastRuneInString(stem)
		stem = stem[:len(stem)-size]
	}
	return strings.TrimSpace(stem) + ext
}

func detectCanonicalMIME(header []byte, ext string) string {
	// Check unambiguous binary signatures first so literal "<svg" bytes inside
	// binary metadata never misclassify valid images, PDFs, or OOXML containers.
	if len(header) >= 12 && bytes.Equal(header[0:4], []byte("RIFF")) && bytes.Equal(header[8:12], []byte("WEBP")) {
		return "image/webp"
	}

	if bytes.HasPrefix(header, []byte("%PDF-")) {
		return mimePDF
	}

	// ZIP signatures identify only the container; Upload performs a structural OOXML check before acceptance.
	if isZIPHeader(header) {
		switch ext {
		case ".docx":
			return mimeDOCX
		case ".xlsx":
			return mimeXLSX
		case ".pptx":
			return mimePPTX
		default:
			return mimeZIP
		}
	}

	detected := normalizeMIME(http.DetectContentType(header))
	if strings.HasPrefix(detected, "image/") {
		return detected
	}

	// Reject SVG documents explicitly even when http.DetectContentType classifies
	// them as text/xml or text/plain, without flagging arbitrary CSV/JSON text that
	// merely contains the substring "<svg".
	if looksLikeSVG(header) {
		return "image/svg+xml"
	}

	if detected == mimePlain {
		if bytes.IndexByte(header, 0) >= 0 {
			return mimeOctetStream
		}
		switch ext {
		case ".csv":
			return mimeCSV
		case ".json":
			if looksLikeJSON(header) {
				return mimeJSON
			}
			return mimePlain
		default:
			return mimePlain
		}
	}

	return detected
}

func looksLikeSVG(header []byte) bool {
	sample := bytes.TrimPrefix(header, []byte{0xEF, 0xBB, 0xBF})
	sample = bytes.ToLower(bytes.TrimSpace(sample))
	if bytes.HasPrefix(sample, []byte("<svg")) {
		return true
	}
	if bytes.HasPrefix(sample, []byte("<!doctype svg")) {
		return true
	}
	if bytes.HasPrefix(sample, []byte("<?xml")) && bytes.Contains(sample, []byte("<svg")) {
		return true
	}
	return false
}

func looksLikeJSON(header []byte) bool {
	trimmed := bytes.TrimPrefix(header, []byte{0xEF, 0xBB, 0xBF})
	trimmed = bytes.TrimSpace(trimmed)
	if len(trimmed) == 0 {
		return false
	}
	if len(header) < sniffBytes {
		return json.Valid(trimmed)
	}
	if trimmed[0] != '{' && trimmed[0] != '[' {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	tok, err := dec.Token()
	if err != nil {
		return false
	}
	delim, ok := tok.(json.Delim)
	if !ok || (delim != '{' && delim != '[') {
		return false
	}
	// Peek the next token so obvious malformed prefixes like "{not json..." are rejected
	// even when the full document exceeds sniffBytes.
	next, err := dec.Token()
	if err != nil {
		// Allow truncation strictly inside a long opening string/number token.
		return errors.Is(err, io.ErrUnexpectedEOF)
	}
	if delim == '{' {
		if next == json.Delim('}') {
			return true
		}
		_, isKey := next.(string)
		return isKey
	}
	return true
}

func isZIPHeader(header []byte) bool {
	if len(header) < 4 {
		return false
	}
	return bytes.Equal(header[0:4], []byte("PK\x03\x04")) ||
		bytes.Equal(header[0:4], []byte("PK\x05\x06")) ||
		bytes.Equal(header[0:4], []byte("PK\x07\x08"))
}

func normalizeMIME(raw string) string {
	mediaType, _, err := mime.ParseMediaType(strings.TrimSpace(raw))
	if err != nil {
		return strings.ToLower(strings.TrimSpace(raw))
	}
	return strings.ToLower(mediaType)
}

func isSafeExtension(ext string) bool {
	if len(ext) < 2 || len(ext) > 16 || ext[0] != '.' {
		return false
	}
	for _, r := range ext[1:] {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

func defaultExtensionForMIME(m string) string {
	switch m {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case mimePDF:
		return ".pdf"
	case mimeZIP:
		return ".zip"
	case mimeDOCX:
		return ".docx"
	case mimeXLSX:
		return ".xlsx"
	case mimePPTX:
		return ".pptx"
	case mimeCSV:
		return ".csv"
	case mimeJSON:
		return ".json"
	case mimePlain:
		return ".txt"
	default:
		return ".bin"
	}
}
