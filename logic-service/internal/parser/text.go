// Package parser extracts text locally. It does not confirm a resume or call a model.
package parser

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"os/exec"
	"strings"
	"time"
)

const maxInput = 10 << 20

func Extract(ctx context.Context, format string, src io.Reader) (string, error) {
	b, err := io.ReadAll(io.LimitReader(src, maxInput+1))
	if err != nil {
		return "", err
	}
	if len(b) == 0 || len(b) > maxInput {
		return "", errors.New("invalid file size")
	}
	switch format {
	case "pdf":
		if !bytes.HasPrefix(b, []byte("%PDF-")) {
			return "", errors.New("invalid PDF header")
		}
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "pdftotext", "-layout", "-enc", "UTF-8", "-", "-")
		cmd.Stdin = bytes.NewReader(b)
		out, err := cmd.StdoutPipe()
		if err != nil {
			return "", err
		}
		if err := cmd.Start(); err != nil {
			return "", err
		}
		text, readErr := io.ReadAll(io.LimitReader(out, maxInput+1))
		if readErr != nil || len(text) > maxInput {
			cancel()
		}
		waitErr := cmd.Wait()
		if readErr != nil {
			return "", readErr
		}
		if len(text) > maxInput {
			return "", errors.New("extracted text too large")
		}
		if waitErr != nil {
			return "", waitErr
		}
		return strings.TrimSpace(string(text)), nil
	case "docx":
		return docxText(ctx, b)
	default:
		return "", errors.New("unsupported format")
	}
}

func docxText(ctx context.Context, b []byte) (string, error) {
	if !bytes.HasPrefix(b, []byte("PK\x03\x04")) {
		return "", errors.New("invalid DOCX signature")
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return "", err
	}
	if len(z.File) > 1024 {
		return "", errors.New("too many DOCX entries")
	}
	var uncompressed uint64
	seen := map[string]bool{}
	for _, item := range z.File {
		if seen[item.Name] || item.Flags&1 != 0 || item.UncompressedSize64 > 64<<20 || strings.HasSuffix(strings.ToLower(item.Name), "vbaproject.bin") {
			return "", errors.New("unsupported DOCX archive")
		}
		seen[item.Name] = true
		uncompressed += item.UncompressedSize64
	}
	if uncompressed > 64<<20 || !seen["[Content_Types].xml"] || !seen["_rels/.rels"] {
		return "", errors.New("invalid DOCX package")
	}
	// Read just the document body, never extract archive paths to disk.
	f, err := z.Open("word/document.xml")
	if err != nil {
		return "", errors.New("missing DOCX body")
	}
	defer f.Close()
	body := &io.LimitedReader{R: f, N: 16 << 20}
	dec := xml.NewDecoder(body)
	var text strings.Builder
	var document, hasBody bool
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		token, err := dec.Token()
		if body.N == 0 {
			return "", errors.New("DOCX body too large")
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
		switch el := token.(type) {
		case xml.StartElement:
			if !document {
				if el.Name.Local != "document" || (el.Name.Space != "http://schemas.openxmlformats.org/wordprocessingml/2006/main" && el.Name.Space != "http://purl.oclc.org/ooxml/wordprocessingml/main") {
					return "", errors.New("invalid DOCX root")
				}
				document = true
			}
			switch el.Name.Local {
			case "body":
				hasBody = true
			case "t":
				var run string
				if err := dec.DecodeElement(&run, &el); err != nil {
					return "", err
				}
				text.WriteString(run)
			case "tab":
				text.WriteByte('\t')
			case "br":
				text.WriteByte('\n')
			}
		case xml.EndElement:
			if el.Name.Local == "p" {
				text.WriteByte('\n')
			}
		}
	}
	if !hasBody {
		return "", errors.New("invalid DOCX document")
	}
	return strings.TrimSpace(text.String()), nil
}
