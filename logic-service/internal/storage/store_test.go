//go:build integration

package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"net/http"
	"os"
	"testing"
	"time"
)

func TestPrivateBucket(t *testing.T) {
	if os.Getenv("S3_ADDR") != "127.0.0.1:19001" || os.Getenv("STORAGE_DRIVER") != "s3" {
		t.Skip("requires local verification stack")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	store, err := Open()
	if err != nil {
		t.Fatal("invalid config")
	}
	for _, ext := range []string{"pdf", "docx"} {
		data, err := os.ReadFile("../../../scripts/fixtures/resume." + ext)
		if err != nil {
			t.Fatal(err)
		}
		key := "resumes/" + rand.Text() + "." + ext
		if err = store.Put(ctx, key, data); err != nil {
			t.Fatal("write failed", err)
		}
		b, err := store.Get(ctx, key)
		if err != nil || !bytes.Equal(b, data) {
			t.Fatal("readback mismatch")
		}
		if err = store.Put(ctx, key, []byte("duplicate")); err == nil {
			t.Fatal("overwrite accepted")
		}
		r, err := http.Get("http://127.0.0.1:19001/" + bucketName + "/" + key)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != 403 {
			t.Fatalf("unexpected anonymous status %d", r.StatusCode)
		}
		t.Logf("%s: %d bytes equal, anonymous HTTP %d", ext, len(b), r.StatusCode)
	}
}
