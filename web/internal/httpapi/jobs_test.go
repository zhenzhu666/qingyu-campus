package httpapi

import (
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUnavailable(t *testing.T) {
	conn, err := grpc.NewClient("passthrough:///127.0.0.1:0", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	router := New(conn, []byte(strings.Repeat("x", 32)))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"email":"nobody@example.org","password":"offline-test"}`)))
	if rec.Code != 503 || !strings.Contains(rec.Body.String(), "UNAVAILABLE") || rec.Header().Get("X-Request-ID") == "" {
		t.Fatalf("unexpected response: %d %s", rec.Code, rec.Body.String())
	}
}
