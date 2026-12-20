package storage

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestAliyunOffline(t *testing.T) {
	for _, private := range []bool{false, true} {
		for k, v := range map[string]string{"OSS_ACCESS_KEY_ID": "test-only", "OSS_ACCESS_KEY_SECRET": "test-only", "OSS_SESSION_TOKEN": "", "OSS_REGION": "cn-hangzhou", "OSS_BUCKET": "test-w7-bucket"} {
			t.Setenv(k, v)
		}
		calls := 0
		c := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			calls++
			body := ""
			switch calls {
			case 1:
				if !r.URL.Query().Has("acl") {
					t.Fatal("must check ACL")
				}
				acl := "public-read"
				if private {
					acl = "private"
				}
				body = "<AccessControlPolicy><AccessControlList><Grant>" + acl + "</Grant></AccessControlList></AccessControlPolicy>"
			case 2:
				if r.Method != "PUT" || r.Header.Get("x-oss-forbid-overwrite") != "true" {
					t.Fatal("unsafe upload")
				}
			case 3:
				body = "sample"
			default:
				t.Fatal("extra request")
			}
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body))}, nil
		})}
		store, err := aliyun(c)
		if err != nil {
			t.Fatal("invalid test config")
		}
		err = store.Put(context.Background(), "resumes/test.pdf", []byte("sample"))
		if !private {
			if err == nil || calls != 1 {
				t.Fatal("unsafe ACL accepted")
			}
			continue
		}
		if err != nil {
			t.Fatal("write refused")
		}
		got, err := store.Get(context.Background(), "resumes/test.pdf")
		if err != nil || string(got) != "sample" || calls != 3 {
			t.Fatal("invalid read")
		}
	}
}
