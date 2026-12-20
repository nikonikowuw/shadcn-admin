package storage

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"testing"
)

func buildTestZIP(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", name, err)
		}
		if _, err := io.WriteString(w, content); err != nil {
			t.Fatalf("write zip entry %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}
	return buf.Bytes()
}

func validOOXMLArchive(t *testing.T, mimeType string) []byte {
	t.Helper()
	spec, ok := ooxmlPackageSpecs[mimeType]
	if !ok {
		t.Fatalf("unknown OOXML mime %q", mimeType)
	}
	return buildTestZIP(t, map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8"?>` +
			`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Override PartName="/` + spec.mainPart + `" ContentType="` + spec.mainContentType + `"/>` +
			`</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8"?>` +
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="` + officeDocumentRelType + `" Target="` + spec.mainPart + `"/>` +
			`</Relationships>`,
		spec.mainPart: `<?xml version="1.0" encoding="UTF-8"?>` +
			`<` + spec.rootLocal + ` xmlns="` + spec.rootNamespace + `"/>`,
	})
}

type plainReader struct {
	r io.Reader
}

func (p plainReader) Read(b []byte) (int, error) {
	return p.r.Read(b)
}

func TestValidateOOXMLValidPackages(t *testing.T) {
	for _, mimeType := range []string{mimeDOCX, mimeXLSX, mimePPTX} {
		t.Run(mimeType, func(t *testing.T) {
			if !IsOOXMLMIME(mimeType) {
				t.Fatalf("IsOOXMLMIME(%q) = false, want true", mimeType)
			}
			data := validOOXMLArchive(t, mimeType)

			// ReaderAt fast path (e.g., *os.File / *bytes.Reader) validates without spooling.
			if err := ValidateOOXML(bytes.NewReader(data), int64(len(data)), mimeType); err != nil {
				t.Fatalf("ValidateOOXML(ReaderAt) failed: %v", err)
			}

			// Plain io.Reader streaming path (e.g., S3 response body) spools and validates.
			if err := ValidateOOXML(plainReader{r: bytes.NewReader(data)}, int64(len(data)), mimeType); err != nil {
				t.Fatalf("ValidateOOXML(plainReader) failed: %v", err)
			}
		})
	}
}

func TestValidateOOXMLRejectsInvalidPackages(t *testing.T) {
	plainZIP := buildTestZIP(t, map[string]string{
		"hello.txt": "not an office document",
	})
	docxBytes := validOOXMLArchive(t, mimeDOCX)
	missingRel := buildTestZIP(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Override PartName="/xl/workbook.xml" ContentType="` + ooxmlPackageSpecs[mimeXLSX].mainContentType + `"/>` +
			`</Types>`,
		"_rels/.rels":     `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"/>`,
		"xl/workbook.xml": `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"/>`,
	})
	wrongRootNS := buildTestZIP(t, map[string]string{
		"[Content_Types].xml": `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Override PartName="/xl/workbook.xml" ContentType="` + ooxmlPackageSpecs[mimeXLSX].mainContentType + `"/>` +
			`</Types>`,
		"_rels/.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="` + officeDocumentRelType + `" Target="xl/workbook.xml"/>` +
			`</Relationships>`,
		"xl/workbook.xml": `<workbook xmlns="http://evil.example/ns"/>`,
	})

	cases := []struct {
		name     string
		data     []byte
		mimeType string
	}{
		{name: "plain zip disguised as xlsx", data: plainZIP, mimeType: mimeXLSX},
		{name: "docx validated as xlsx", data: docxBytes, mimeType: mimeXLSX},
		{name: "missing officeDocument relationship", data: missingRel, mimeType: mimeXLSX},
		{name: "wrong xml root namespace", data: wrongRootNS, mimeType: mimeXLSX},
		{name: "non-zip bytes", data: []byte("not a zip archive"), mimeType: mimeDOCX},
		{name: "unsupported mime type", data: docxBytes, mimeType: mimeZIP},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateOOXML(bytes.NewReader(tc.data), int64(len(tc.data)), tc.mimeType)
			if !errors.Is(err, ErrInvalidOOXML) {
				t.Fatalf("ValidateOOXML(%s) = %v, want ErrInvalidOOXML", tc.name, err)
			}
		})
	}

	if err := ValidateOOXML(nil, 10, mimeDOCX); !errors.Is(err, ErrInvalidOOXML) {
		t.Fatalf("nil reader: got %v, want ErrInvalidOOXML", err)
	}
	if err := ValidateOOXML(bytes.NewReader(docxBytes), 0, mimeDOCX); !errors.Is(err, ErrInvalidOOXML) {
		t.Fatalf("zero size: got %v, want ErrInvalidOOXML", err)
	}
}
