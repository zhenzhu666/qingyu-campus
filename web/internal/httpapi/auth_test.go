package httpapi

import (
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"jobportal/internal/auth"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRouteAccess(t *testing.T) {
	conn, err := grpc.NewClient("passthrough:///127.0.0.1:0", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	key := []byte(strings.Repeat("k", 32))
	router := New(conn, key)
	student, _ := auth.Issue(key, 1, "STUDENT")
	hr, _ := auth.Issue(key, 2, "HR")
	for _, tc := range []struct {
		path, token string
		code        int
	}{
		{"/jobs", "", 401}, {"/jobs", student + "x", 401}, {"/hr/jobs", student, 403}, {"/jobs", hr, 403},
		{"/jobs?page=0", student, 400}, {"/jobs/0", student, 400}, {"/jobs", student, 503},
	} {
		req := httptest.NewRequest("GET", "/api/v1"+tc.path, nil)
		req.Header.Set("Authorization", "Bearer "+tc.token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != tc.code {
			t.Errorf("%s: got %d, want %d", tc.path, rec.Code, tc.code)
		}
	}
}
