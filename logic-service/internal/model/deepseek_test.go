package model

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestDeepSeek(t *testing.T) {
	for _, x := range []struct {
		status int
		body   string
		want   error
	}{
		{200, `{"choices":[{"finish_reason":"stop","message":{"content":"{}"}}],"usage":{"prompt_tokens":12,"completion_tokens":18}}`, nil},
		{200, "not json", ErrFormat}, {200, `{"choices":[{"finish_reason":"length","message":{"content":"{}"}}]}`, ErrFormat},
		{200, `{"choices":[{"finish_reason":"stop","message":{"content":" "}}]}`, ErrFormat},
		{401, "secret", ErrAuth}, {402, "secret", ErrBalance}, {429, "secret", ErrRate}, {503, "secret", ErrUnavailable},
	} {
		count := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			count++
			b, _ := io.ReadAll(r.Body)
			for _, part := range []string{`"type":"json_object"`, `"type":"disabled"`, "Go", "json", "deepseek-flash"} {
				if !strings.Contains(string(b), part) {
					t.Error("missing", part)
				}
			}
			if r.Header.Get("Authorization") != "Bearer test" {
				t.Error("missing key")
			}
			w.WriteHeader(x.status)
			io.WriteString(w, x.body)
		}))
		c := New("test")
		c.endpoint = srv.URL
		result, err := c.Match(context.Background(), Input{Skills: "Go"})
		srv.Close()
		if !errors.Is(err, x.want) || count != 1 {
			t.Fatalf("%d: %v calls=%d", x.status, err, count)
		}
		if err == nil && (result.InputTokens != 12 || result.OutputTokens != 18 || result.Content != "{}") {
			t.Fatal("response mapping")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	<-ctx.Done()
	if _, err := New("test").Match(ctx, Input{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if _, err := New("").Match(context.Background(), Input{}); !errors.Is(err, ErrConfig) {
		t.Fatal(err)
	}
}

// T15: verify cancellation during a real HTTP response, not just a pre-cancelled request.
func TestSlowResponse(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		close(started)
		<-release
	}))
	defer upstream.Close()
	defer close(release)
	client := New("test")
	client.endpoint = upstream.URL
	ctx, cancel := context.WithTimeout(context.Background(), 750*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := client.Match(ctx, Input{}); done <- err }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("local provider failed to receive the request")
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("wrong error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("request did not observe deadline")
	}
}
