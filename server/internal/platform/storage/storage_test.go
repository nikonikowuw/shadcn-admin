package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestLocalDiskStoreLifecycleAndSharding(t *testing.T) {
	dir := t.TempDir()
	store, err := NewLocalDiskStore(dir)
	if err != nil {
		t.Fatalf("NewLocalDiskStore: %v", err)
	}
	if store.Driver() != "local" {
		t.Fatalf("Driver() = %q, want local", store.Driver())
	}

	id := uuid.MustParse("01960000-1234-7000-8000-000000000001")
	key, err := BuildKey("avatar", id)
	if err != nil {
		t.Fatalf("BuildKey: %v", err)
	}

	payload := []byte("hello sharded storage")
	wantHash := sha256.Sum256(payload)
	res, err := store.Put(context.Background(), key, bytes.NewReader(payload), PutOptions{
		ContentType: "text/plain",
		MaxBytes:    1024,
	})
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if res.Size != int64(len(payload)) {
		t.Fatalf("Size = %d, want %d", res.Size, len(payload))
	}
	if res.SHA256 != hex.EncodeToString(wantHash[:]) {
		t.Fatalf("SHA256 = %q, want %q", res.SHA256, hex.EncodeToString(wantHash[:]))
	}

	// Verify two-level sharded path exists on disk.
	expectedPath := filepath.Join(dir, "avatar", "01", "96", id.String())
	if _, statErr := os.Stat(expectedPath); statErr != nil {
		t.Fatalf("expected sharded file at %s: %v", expectedPath, statErr)
	}

	info, err := store.Stat(context.Background(), key)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if info.Size != int64(len(payload)) {
		t.Fatalf("Stat.Size = %d, want %d", info.Size, len(payload))
	}

	rc, err := store.Open(context.Background(), key)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	got, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("Open content = %q, want %q", got, payload)
	}

	if err := store.Delete(context.Background(), key); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	// Delete is idempotent.
	if err := store.Delete(context.Background(), key); err != nil {
		t.Fatalf("second Delete: %v", err)
	}
	if _, err := store.Open(context.Background(), key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Open after Delete error = %v, want ErrNotFound", err)
	}
}

func TestLocalDiskStoreRejectsOversizeAndPathTraversal(t *testing.T) {
	dir := t.TempDir()
	store, err := NewLocalDiskStore(dir)
	if err != nil {
		t.Fatalf("NewLocalDiskStore: %v", err)
	}

	id := uuid.New()
	key, err := BuildKey("attachment", id)
	if err != nil {
		t.Fatalf("BuildKey: %v", err)
	}

	_, err = store.Put(context.Background(), key, bytes.NewReader([]byte("0123456789")), PutOptions{
		MaxBytes: 5,
	})
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("Put oversize error = %v, want ErrTooLarge", err)
	}
	if _, statErr := store.Stat(context.Background(), key); !errors.Is(statErr, ErrNotFound) {
		t.Fatalf("oversized file should not be committed, got err=%v", statErr)
	}

	badKeys := []string{
		"",
		"../etc/passwd",
		"avatar/../../secret",
		"INVALID UPPER/" + id.String(),
		"avatar/not-a-uuid",
		"a/b/" + id.String(),
	}
	for _, bad := range badKeys {
		if _, err := store.Open(context.Background(), bad); !errors.Is(err, ErrInvalidKey) {
			t.Errorf("Open(%q) error = %v, want ErrInvalidKey", bad, err)
		}
	}
}

func TestSniffAndValidateMagicBytes(t *testing.T) {
	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
	webpBytes := append([]byte("RIFF\x24\x00\x00\x00WEBPVP8 "), make([]byte, 16)...)
	imagePolicy := ValidationPolicy{
		AllowedMIMEs: NewMIMEAllowlist("image/png", "image/jpeg", "image/gif", "image/webp"),
	}

	res, reconstructed, err := SniffAndValidate(bytes.NewReader(pngBytes), "../../evil\r\nname.png", imagePolicy)
	if err != nil {
		t.Fatalf("SniffAndValidate png: %v", err)
	}
	if res.MIMEType != "image/png" {
		t.Fatalf("MIMEType = %q, want image/png", res.MIMEType)
	}
	if strings.Contains(res.OriginalName, "..") || strings.Contains(res.OriginalName, "\r") || strings.Contains(res.OriginalName, "\n") {
		t.Fatalf("OriginalName not sanitized: %q", res.OriginalName)
	}
	full, err := io.ReadAll(reconstructed)
	if err != nil || !bytes.Equal(full, pngBytes) {
		t.Fatalf("reconstructed stream corrupted: err=%v len=%d", err, len(full))
	}

	webpRes, _, err := SniffAndValidate(bytes.NewReader(webpBytes), "avatar.webp", imagePolicy)
	if err != nil {
		t.Fatalf("SniffAndValidate webp: %v", err)
	}
	if webpRes.MIMEType != "image/webp" {
		t.Fatalf("MIMEType = %q, want image/webp", webpRes.MIMEType)
	}

	// Spoofed extension: HTML or SVG disguised as .png must be rejected.
	if _, _, sniffErr := SniffAndValidate(bytes.NewReader([]byte("<script>alert(1)</script>")), "fake.png", imagePolicy); !errors.Is(sniffErr, ErrInvalidMIME) {
		t.Fatalf("expected ErrInvalidMIME for spoofed HTML, got %v", sniffErr)
	}
	if _, _, sniffErr := SniffAndValidate(bytes.NewReader([]byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`)), "fake.png", imagePolicy); !errors.Is(sniffErr, ErrInvalidMIME) {
		t.Fatalf("expected ErrInvalidMIME for SVG, got %v", sniffErr)
	}
	xmlSVG := []byte("\xEF\xBB\xBF  <?xml version=\"1.0\"?>\n<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>")
	if _, _, sniffErr := SniffAndValidate(bytes.NewReader(xmlSVG), "fake.png", imagePolicy); !errors.Is(sniffErr, ErrInvalidMIME) {
		t.Fatalf("expected ErrInvalidMIME for XML-prefixed SVG with BOM, got %v", sniffErr)
	}
	if _, _, sniffErr := SniffAndValidate(bytes.NewReader(nil), "empty.png", imagePolicy); !errors.Is(sniffErr, ErrEmptyFile) {
		t.Fatalf("expected ErrEmptyFile for empty stream, got %v", sniffErr)
	}

	docPolicy := ValidationPolicy{
		AllowedMIMEs: NewMIMEAllowlist(mimeCSV, mimeJSON, mimeXLSX, mimePDF),
	}
	csvRes, _, err := SniffAndValidate(bytes.NewReader([]byte("id,name\n1,alice\n")), "report.csv", docPolicy)
	if err != nil || csvRes.MIMEType != mimeCSV {
		t.Fatalf("expected text/csv, got %+v err=%v", csvRes, err)
	}
	// Legitimate CSV containing literal "<svg" in a cell value must not be misclassified as SVG.
	csvWithSVG, _, err := SniffAndValidate(bytes.NewReader([]byte("id,markup\n1,\"<svg>icon</svg>\"\n")), "icons.csv", docPolicy)
	if err != nil || csvWithSVG.MIMEType != mimeCSV {
		t.Fatalf("expected text/csv for CSV mentioning <svg, got %+v err=%v", csvWithSVG, err)
	}
	jsonRes, _, err := SniffAndValidate(bytes.NewReader([]byte(`{"hello":"world"}`)), "data.json", docPolicy)
	if err != nil || jsonRes.MIMEType != mimeJSON {
		t.Fatalf("expected application/json, got %+v err=%v", jsonRes, err)
	}
	// Malformed JSON must not be accepted as application/json.
	if _, _, badJSONErr := SniffAndValidate(bytes.NewReader([]byte(`{not valid json`)), "bad.json", docPolicy); !errors.Is(badJSONErr, ErrInvalidMIME) {
		t.Fatalf("expected ErrInvalidMIME for malformed short JSON, got %v", badJSONErr)
	}
	badLongJSON := append([]byte("{not valid json "), bytes.Repeat([]byte("x"), 600)...)
	if _, _, badLongErr := SniffAndValidate(bytes.NewReader(badLongJSON), "bad-long.json", docPolicy); !errors.Is(badLongErr, ErrInvalidMIME) {
		t.Fatalf("expected ErrInvalidMIME for malformed long JSON, got %v", badLongErr)
	}
	zipXLSX := append([]byte("PK\x03\x04"), make([]byte, 32)...)
	xlsxRes, _, err := SniffAndValidate(bytes.NewReader(zipXLSX), "sheet.xlsx", docPolicy)
	if err != nil || xlsxRes.MIMEType != mimeXLSX {
		t.Fatalf("expected xlsx MIME, got %+v err=%v", xlsxRes, err)
	}
}
