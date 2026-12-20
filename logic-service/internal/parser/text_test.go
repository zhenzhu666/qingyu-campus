package parser

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSyntheticResume(t *testing.T) {
	dir := filepath.Join("..", "..", "..", "scripts", "fixtures")
	raw, err := os.ReadFile(filepath.Join(dir, "expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]string
	if err = json.Unmarshal(raw, &want); err != nil || len(want) != 5 {
		t.Fatal("expected five labels", err)
	}
	for _, ext := range []string{"pdf", "docx"} {
		t.Run(ext, func(t *testing.T) {
			b, err := os.ReadFile(filepath.Join(dir, "resume."+ext))
			if err != nil {
				t.Fatal(err)
			}
			text, err := Extract(context.Background(), ext, bytes.NewReader(b))
			if err != nil {
				t.Fatal(err)
			}
			for k, v := range want {
				if v == "" || !strings.Contains(text, v) {
					t.Errorf("missing %s", k)
				}
			}
			if ext == "docx" && !strings.Contains(text, "校园自习室预约系统\n使用 Go") {
				t.Error("split runs or paragraphs lost")
			}
		})
	}
}

func TestInvalidInput(t *testing.T) {
	for _, format := range []string{"doc", "pdf", "docx"} {
		if _, err := Extract(context.Background(), format, strings.NewReader("broken")); err == nil {
			t.Error("invalid input accepted", format)
		}
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	if _, err := z.Create("other"); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Extract(context.Background(), "docx", &buf); err == nil {
		t.Error("missing word/document.xml")
	}
}
