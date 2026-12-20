package parser

import (
	"archive/zip"
	"bytes"
	"context"
	"testing"
)

func TestFakeDocument(t *testing.T) {
	for _, body := range []string{"<test/>", "<w:document xmlns:w='x'/>", "<html><t>fake</t></html>"} {
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		f, _ := z.Create("word/document.xml")
		f.Write([]byte(body))
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := Extract(context.Background(), "docx", &buf); err == nil {
			t.Fatal("plain ZIP accepted as a DOCX")
		}
	}
}
