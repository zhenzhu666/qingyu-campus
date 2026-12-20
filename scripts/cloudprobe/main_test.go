package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func reply(body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), ContentLength: int64(len(body))}
}

func TestNoRequestByDefault(t *testing.T) {
	calls := 0
	c := &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) { calls++; return nil, fmt.Errorf("unexpected call") })}
	if err := run(context.Background(), nil, c); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DASHSCOPE_API_KEY", "")
	t.Setenv("OSS_ACCESS_KEY_SECRET", "")
	for _, arg := range []string{"--live-model", "--live-oss", "--live-all"} {
		if run(context.Background(), []string{arg}, c) == nil {
			t.Errorf("must reject %s", arg)
		}
	}
	if calls != 0 {
		t.Fatal("attempted outbound request")
	}
}

func TestOSSOffline(t *testing.T) {
	for _, name := range []string{"private", "public-read", "corrupt"} {
		t.Run(name, func(t *testing.T) {
			for k, v := range map[string]string{"OSS_ACCESS_KEY_ID": "test-only", "OSS_ACCESS_KEY_SECRET": "test-only", "OSS_SESSION_TOKEN": "", "OSS_REGION": "cn-hangzhou", "OSS_BUCKET": "test-w7-bucket"} {
				t.Setenv(k, v)
			}
			var key, payload string
			calls := 0
			c := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.Host != "test-w7-bucket.oss-cn-hangzhou.aliyuncs.com" || r.URL.Scheme != "https" {
					t.Fatal("unexpected host")
				}
				switch calls {
				case 1:
					if r.Method != "GET" || !r.URL.Query().Has("acl") {
						t.Fatal("must check bucket ACL first")
					}
					acl := "private"
					if name == "public-read" {
						acl = name
					}
					return reply("<AccessControlPolicy><AccessControlList><Grant>" + acl + "</Grant></AccessControlList></AccessControlPolicy>"), nil
				case 2:
					if r.Method != "PUT" || !strings.HasPrefix(r.URL.Path, "/w7-p0/") || r.Header.Get("x-oss-forbid-overwrite") != "true" {
						t.Fatal("unsafe write")
					}
					key = r.URL.Path
					b, _ := io.ReadAll(r.Body)
					payload = string(b)
					if len(payload) == 0 {
						t.Fatal("empty sample")
					}
					return reply(""), nil
				case 3:
					if r.Method != "GET" || r.URL.Path != key {
						t.Fatal("wrong readback")
					}
					if name == "corrupt" {
						return reply("bad data"), nil
					}
					return reply(payload), nil
				}
				t.Fatal("unexpected extra request")
				return nil, nil
			})}
			err := run(context.Background(), []string{"--live-oss"}, c)
			want := 3
			if name == "public-read" {
				want = 1
			}
			if calls != want || (err == nil) != (name == "private") {
				t.Fatalf("calls=%d err=%v", calls, err)
			}
		})
	}
}

func TestModelOffline(t *testing.T) {
	t.Setenv("DASHSCOPE_API_KEY", "unit-test-only")
	t.Setenv("DASHSCOPE_WORKSPACE_ID", "llm-test")
	good := `{"score":0,"highlights":[],"gaps":["未体现"],"questions":["如何避免冲突？"]}`
	for _, content := range []string{good, strings.Replace(good, "0", "101", 1), strings.Replace(good, `"score":0,`, "", 1), strings.Replace(good, "如何避免冲突？", " ", 1), `{}`, "invalid"} {
		calls := 0
		c := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Method != "POST" || r.URL.Host != "llm-test.cn-beijing.maas.aliyuncs.com" || r.Header.Get("Authorization") != "Bearer unit-test-only" {
				t.Fatal("unexpected model request")
			}
			var input map[string]any
			if json.NewDecoder(r.Body).Decode(&input) != nil || input["model"] != "qwen-plus" || input["enable_thinking"] != false {
				t.Fatal("invalid payload")
			}
			encoded, _ := json.Marshal(content)
			return reply(fmt.Sprintf(`{"model":"qwen-plus","choices":[{"message":{"content":%s}}],"usage":{"total_tokens":123}}`, encoded)), nil
		})}
		err := run(context.Background(), []string{"--live-model"}, c)
		if calls != 1 || (err == nil) != (content == good) {
			t.Fatalf("unexpected calls=%d err=%v", calls, err)
		}
	}
}

func TestModelFailureDoesNotRetryOrLeak(t *testing.T) {
	t.Setenv("DASHSCOPE_API_KEY", "auth-test-sentinel")
	t.Setenv("DASHSCOPE_WORKSPACE_ID", "llm-test")
	for _, code := range []int{0, 401, 429, 503} {
		calls := 0
		c := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
			calls++
			if code == 0 {
				return nil, fmt.Errorf("timeout: auth-test-sentinel")
			}
			response := reply("provider detail: auth-test-sentinel")
			response.StatusCode = code
			return response, nil
		})}
		err := run(context.Background(), []string{"--live-model"}, c)
		if err == nil || strings.Contains(err.Error(), "auth-test-sentinel") || calls != 1 {
			t.Fatalf("status %d: unexpected error handling (calls=%d)", code, calls)
		}
	}
}
