package storage

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
)

const (
	maxOOXMLPackageEntries = 10_000
	maxOOXMLMetadataBytes  = 1 << 20
	maxOOXMLRootBytes      = 64 << 10
	officeDocumentRelType  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument"
)

type ooxmlPackageSpec struct {
	mainPart        string
	mainContentType string
	rootLocal       string
	rootNamespace   string
}

var ooxmlPackageSpecs = map[string]ooxmlPackageSpec{
	mimeDOCX: {
		mainPart:        "word/document.xml",
		mainContentType: "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml",
		rootLocal:       "document",
		rootNamespace:   "http://schemas.openxmlformats.org/wordprocessingml/2006/main",
	},
	mimeXLSX: {
		mainPart:        "xl/workbook.xml",
		mainContentType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml",
		rootLocal:       "workbook",
		rootNamespace:   "http://schemas.openxmlformats.org/spreadsheetml/2006/main",
	},
	mimePPTX: {
		mainPart:        "ppt/presentation.xml",
		mainContentType: "application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml",
		rootLocal:       "presentation",
		rootNamespace:   "http://schemas.openxmlformats.org/presentationml/2006/main",
	},
}

type ooxmlContentTypes struct {
	XMLName   xml.Name `xml:"Types"`
	Overrides []struct {
		PartName    string `xml:"PartName,attr"`
		ContentType string `xml:"ContentType,attr"`
	} `xml:"Override"`
}

type ooxmlRelationships struct {
	XMLName       xml.Name `xml:"Relationships"`
	Relationships []struct {
		Type   string `xml:"Type,attr"`
		Target string `xml:"Target,attr"`
	} `xml:"Relationship"`
}

// IsOOXMLMIME reports whether mimeType names a supported Office Open XML package.
func IsOOXMLMIME(mimeType string) bool {
	_, ok := ooxmlPackageSpecs[normalizeMIME(mimeType)]
	return ok
}

// ValidateOOXML checks ZIP metadata and the main XML part against the declared Office format.
// Readers that already implement io.ReaderAt (such as *os.File from LocalDiskStore) are
// validated directly without copying; non-seekable streams spool to a temporary file.
func ValidateOOXML(r io.Reader, size int64, mimeType string) (validationErr error) {
	spec, ok := ooxmlPackageSpecs[normalizeMIME(mimeType)]
	if !ok || r == nil || size <= 0 {
		return ErrInvalidOOXML
	}

	readerAt, ok := r.(io.ReaderAt)
	if !ok {
		temp, err := os.CreateTemp("", "tianshu-ooxml-*.zip")
		if err != nil {
			return fmt.Errorf("create OOXML validation spool: %w", err)
		}
		tempName := temp.Name()
		defer func() {
			if closeErr := temp.Close(); closeErr != nil {
				validationErr = errors.Join(validationErr, fmt.Errorf("close OOXML validation spool: %w", closeErr))
			}
			if removeErr := os.Remove(tempName); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
				validationErr = errors.Join(validationErr, fmt.Errorf("remove OOXML validation spool: %w", removeErr))
			}
		}()

		if _, copyErr := io.CopyN(temp, r, size); copyErr != nil {
			return fmt.Errorf("%w: read package: %w", ErrInvalidOOXML, copyErr)
		}
		readerAt = temp
	}

	archive, err := zip.NewReader(readerAt, size)
	if err != nil {
		return fmt.Errorf("%w: parse ZIP directory", ErrInvalidOOXML)
	}
	if len(archive.File) > maxOOXMLPackageEntries {
		return ErrInvalidOOXML
	}

	parts := make(map[string]*zip.File, 3)
	for _, file := range archive.File {
		switch file.Name {
		case "[Content_Types].xml", "_rels/.rels", spec.mainPart:
			if file.FileInfo().IsDir() || parts[file.Name] != nil {
				return ErrInvalidOOXML
			}
			parts[file.Name] = file
		}
	}
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", spec.mainPart} {
		if parts[name] == nil {
			return ErrInvalidOOXML
		}
	}

	var contentTypes ooxmlContentTypes
	contentErr := decodeOOXMLMetadata(parts["[Content_Types].xml"], &contentTypes)
	if contentErr != nil || contentTypes.XMLName.Local != "Types" {
		return ErrInvalidOOXML
	}
	contentTypeFound := false
	for _, override := range contentTypes.Overrides {
		if path.Clean(strings.TrimPrefix(override.PartName, "/")) == spec.mainPart && override.ContentType == spec.mainContentType {
			contentTypeFound = true
			break
		}
	}
	if !contentTypeFound {
		return ErrInvalidOOXML
	}

	var relationships ooxmlRelationships
	relationshipErr := decodeOOXMLMetadata(parts["_rels/.rels"], &relationships)
	if relationshipErr != nil || relationships.XMLName.Local != "Relationships" {
		return ErrInvalidOOXML
	}
	relationshipFound := false
	for _, relationship := range relationships.Relationships {
		if relationship.Type == officeDocumentRelType && path.Clean(strings.TrimPrefix(relationship.Target, "/")) == spec.mainPart {
			relationshipFound = true
			break
		}
	}
	if !relationshipFound {
		return ErrInvalidOOXML
	}

	root, err := readOOXMLRoot(parts[spec.mainPart])
	if err != nil || root.Local != spec.rootLocal || root.Space != spec.rootNamespace {
		return ErrInvalidOOXML
	}
	return nil
}

func decodeOOXMLMetadata(file *zip.File, target any) (decodeErr error) {
	reader, err := file.Open()
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := reader.Close(); closeErr != nil {
			decodeErr = errors.Join(decodeErr, closeErr)
		}
	}()

	data, err := io.ReadAll(io.LimitReader(reader, maxOOXMLMetadataBytes+1))
	if err != nil || len(data) > maxOOXMLMetadataBytes {
		return ErrInvalidOOXML
	}
	return xml.Unmarshal(data, target)
}

func readOOXMLRoot(file *zip.File) (root xml.Name, readErr error) {
	reader, err := file.Open()
	if err != nil {
		return xml.Name{}, err
	}
	defer func() {
		if closeErr := reader.Close(); closeErr != nil {
			readErr = errors.Join(readErr, closeErr)
		}
	}()

	decoder := xml.NewDecoder(io.LimitReader(reader, maxOOXMLRootBytes))
	for {
		token, err := decoder.Token()
		if err != nil {
			return xml.Name{}, err
		}
		if start, ok := token.(xml.StartElement); ok {
			return start.Name, nil
		}
	}
}
