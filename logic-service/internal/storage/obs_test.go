package storage

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestHuaweiOffline(t *testing.T) {
	for _, public := range []bool{true, false} {
		for k, v := range map[string]string{"OBS_REGION": "cn-north-4", "OBS_BUCKET": "w7-obs-test", "OBS_ACCESS_KEY_ID": "offline", "OBS_SECRET_ACCESS_KEY": "offline", "OBS_SECURITY_TOKEN": "offline"} {
			t.Setenv(k, v)
		}
		calls := 0
		client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			calls++
			// The SDK sets some lowercase keys directly. Normalize as an HTTP server would.
			headers := http.Header{}
			for name, values := range r.Header {
				for _, value := range values {
					headers.Add(name, value)
				}
			}
			if r.URL.Scheme != "https" || r.URL.Hostname() != "w7-obs-test.obs.cn-north-4.myhuaweicloud.com" || headers.Get("Authorization") == "" || headers.Get("x-obs-security-token") == "" {
				t.Error("invalid signed OBS request")
			}
			body := ""
			switch calls {
			case 1:
				if r.Method != "GET" || !r.URL.Query().Has("acl") {
					t.Error("must check ACL")
				}
				body = "<AccessControlPolicy><Owner><ID>owner</ID></Owner><AccessControlList><Grant><Grantee><ID>owner</ID></Grantee><Permission>FULL_CONTROL</Permission></Grant>"
				if public {
					body += "<Grant><Grantee><Canned>Everyone</Canned></Grantee><Permission>READ</Permission></Grant>"
				}
				body += "</AccessControlList></AccessControlPolicy>"
			case 2:
				if r.Method != "PUT" || headers.Get("x-obs-forbid-overwrite") != "true" || r.URL.Path != "/resumes/test.pdf" {
					t.Error("invalid upload")
				}
				b, err := io.ReadAll(r.Body)
				if err != nil || !bytes.Equal(b, []byte("sample")) {
					t.Error("changed body")
				}
			case 3:
				if r.Method != "GET" || r.URL.Path != "/resumes/test.pdf" {
					t.Error("invalid read")
				}
				body = "sample"
			default:
				t.Fatal("unexpected request")
			}
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body))}, nil
		})}
		s, err := huawei(client)
		if err != nil {
			t.Fatal("invalid test config")
		}
		err = s.Put(context.Background(), "resumes/test.pdf", []byte("sample"))
		if public {
			if err == nil || calls != 1 {
				t.Fatal("unsafe ACL accepted")
			}
			continue
		}
		if err != nil {
			t.Fatal("write failed", calls)
		}
		data, err := s.Get(context.Background(), "resumes/test.pdf")
		if err != nil || string(data) != "sample" || calls != 3 {
			t.Fatal("unexpected readback")
		}
	}
}
