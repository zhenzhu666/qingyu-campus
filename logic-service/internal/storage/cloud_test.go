//go:build cloud

package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"
)

// TestExistingOBSFixtures is read-only. Select only the synthetic pair produced by verify-obs-flow.mjs.
func TestExistingOBSFixtures(t *testing.T) {
	if os.Getenv("W7_LIVE_STORE") != "read-existing" {
		t.Skip("not opted in")
	}
	if os.Getenv("STORAGE_DRIVER") != "obs" || os.Getenv("W7_CLOUD") != "obs" || os.Getenv("OBS_REGION") != "cn-east-3" {
		t.Fatal("expected isolated Shanghai OBS stack")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "compose", "-f", "compose.yaml", "-f", "compose.cloud.yaml", "-p", "qingyu-obs", "exec", "-T", "db", "mysql", "--defaults-extra-file=/dev/shm/mysql-client.cnf", "jobportal", "-Nse",
		`SELECT confirmed_key,draft_key FROM resumes JOIN users ON student_id=users.id
 WHERE email REGEXP '^test-[0-9a-f-]{36}@example[.]org$' AND revision=4
 AND confirmed_json->>'$.filename'='resume.pdf' AND draft_json->>'$.filename'='resume-alt.docx'
 ORDER BY student_id DESC LIMIT 1`)
	cmd.Dir = "../../.."
	output, err := cmd.Output()
	if err != nil {
		t.Fatal("cannot read the isolated OBS database")
	}
	keys := strings.Fields(string(output))
	if len(keys) != 2 || !regexp.MustCompile(`^resumes/[A-Za-z0-9_-]+\.pdf$`).MatchString(keys[0]) || !regexp.MustCompile(`^resumes/[A-Za-z0-9_-]+\.docx$`).MatchString(keys[1]) {
		t.Fatal("expected an existing synthetic pair")
	}
	store, err := Open()
	if err != nil {
		t.Fatal("invalid OBS configuration")
	}
	client := http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for i, name := range []string{"resume.pdf", "resume-alt.docx"} {
		want, err := os.ReadFile("../../../scripts/fixtures/" + name)
		if err != nil {
			t.Fatal("missing fixture")
		}
		data, err := store.Get(ctx, keys[i])
		if err != nil || !bytes.Equal(data, want) {
			t.Fatalf("%s: authenticated read or comparison failed", name)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+os.Getenv("OBS_BUCKET")+".obs.cn-east-3.myhuaweicloud.com/"+keys[i], nil)
		if err != nil {
			t.Fatal("bad OBS endpoint")
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal("anonymous GET failed")
		}
		res.Body.Close()
		if res.StatusCode != 403 {
			t.Fatalf("expected 403, got %d", res.StatusCode)
		}
		t.Logf("%s: %d bytes identical, anonymous GET 403", name, len(data))
	}
}

// Requires explicit opt-in. Uses only synthetic fixtures and leaves both objects in the test bucket.
func TestPrivateCloudBucket(t *testing.T) {
	driver := os.Getenv("STORAGE_DRIVER")
	if os.Getenv("W7_LIVE_STORE") != "write-two-fixtures" || (driver != "obs" && driver != "aliyun") {
		t.Skip("cloud write not requested")
	}
	store, err := Open()
	if err != nil {
		t.Fatal("check provider and required environment variables")
	}
	host := os.Getenv("OBS_BUCKET") + ".obs." + os.Getenv("OBS_REGION") + ".myhuaweicloud.com"
	if driver == "aliyun" {
		host = os.Getenv("OSS_BUCKET") + ".oss-" + os.Getenv("OSS_REGION") + ".aliyuncs.com"
	}
	anonymous := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, ext := range []string{"pdf", "docx"} {
		ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
		defer cancel()
		data, err := os.ReadFile("../../../scripts/fixtures/resume." + ext)
		if err != nil {
			t.Fatal("missing synthetic fixture")
		}
		key := "resumes/probe-" + rand.Text() + "." + ext
		if err = store.Put(ctx, key, data); err != nil {
			t.Fatal("failed private ACL check or upload")
		}
		got, err := store.Get(ctx, key)
		if err != nil || !bytes.Equal(data, got) {
			t.Fatal("authenticated readback failed")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+host+"/"+key, nil)
		if err != nil {
			t.Fatal("invalid host")
		}
		res, err := anonymous.Do(req)
		if err != nil {
			t.Fatal("anonymous request failed")
		}
		res.Body.Close()
		if res.StatusCode != 403 {
			t.Fatalf("anonymous read returned HTTP %d, expected 403", res.StatusCode)
		}
		t.Logf("%s: %d bytes identical, anonymous HTTP 403", ext, len(data))
	}
}
