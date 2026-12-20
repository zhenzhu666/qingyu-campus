// Command cloudprobe is inert unless explicitly given a single live operation.
// Use only with an authorized test bucket or a model account with approved quota.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss"
	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss/credentials"
)

func main() {
	client := &http.Client{Timeout: 45 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := run(ctx, os.Args[1:], client); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, client *http.Client) error {
	if len(args) == 0 {
		fmt.Println("OFFLINE: no cloud requests. Run go test ./scripts/cloudprobe for simulated checks.")
		return nil
	}
	if len(args) == 1 {
		switch args[0] {
		case "--live-oss":
			if err := require("OSS_ACCESS_KEY_ID", "OSS_ACCESS_KEY_SECRET", "OSS_REGION", "OSS_BUCKET"); err != nil {
				return err
			}
			return checkOSS(ctx, client)
		case "--live-model":
			if err := require("DASHSCOPE_WORKSPACE_ID", "DASHSCOPE_API_KEY"); err != nil {
				return err
			}
			return checkModel(ctx, client)
		}
	}
	return errors.New("specify exactly one operation: --live-oss or --live-model")
}

func require(keys ...string) error {
	for _, k := range keys {
		if strings.TrimSpace(os.Getenv(k)) == "" {
			return fmt.Errorf("missing %s", k)
		}
	}
	return nil
}

var label = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$`)

func checkOSS(ctx context.Context, httpClient *http.Client) error {
	region, bucket := os.Getenv("OSS_REGION"), os.Getenv("OSS_BUCKET")
	if !label.MatchString(region) || !label.MatchString(bucket) {
		return errors.New("invalid bucket or region")
	}
	cfg := oss.LoadDefaultConfig().WithRegion(region).WithCredentialsProvider(credentials.NewEnvironmentVariableCredentialsProvider()).
		WithHttpClient(httpClient).WithRetryMaxAttempts(1).WithLogLevel(oss.LogOff)
	client := oss.NewClient(cfg)
	acl, err := client.GetBucketAcl(ctx, &oss.GetBucketAclRequest{Bucket: &bucket})
	if err != nil {
		return ossError("ACL", err)
	}
	if acl.ACL == nil || *acl.ACL != "private" {
		return errors.New("refusing write: private bucket ACL required")
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return errors.New("unable to generate object key")
	}
	key := fmt.Sprintf("w7-p0/%x.txt", id)
	data := []byte("W7 合成测试文件 / Go / MySQL")
	// Keep the object key visible even if the connection drops after the write.
	fmt.Println("OSS test key:", key)
	_, err = client.PutObject(ctx, &oss.PutObjectRequest{Bucket: &bucket, Key: &key, Body: bytes.NewReader(data), ForbidOverwrite: oss.Ptr("true")})
	if err != nil {
		return ossError("PUT", err)
	}
	out, err := client.GetObject(ctx, &oss.GetObjectRequest{Bucket: &bucket, Key: &key})
	if err != nil {
		return ossError("GET", err)
	}
	defer out.Body.Close()
	got, err := io.ReadAll(io.LimitReader(out.Body, int64(len(data)+1)))
	if err != nil || !bytes.Equal(data, got) {
		return errors.New("OSS readback mismatch")
	}
	fmt.Printf("OSS: private ACL, %d bytes verified, object retained\n", len(got))
	return nil
}

func ossError(op string, err error) error {
	var service *oss.ServiceError
	if errors.As(err, &service) {
		return fmt.Errorf("OSS %s HTTP %d", op, service.StatusCode)
	}
	return fmt.Errorf("OSS %s failed, check network and configuration", op)
}

func checkModel(ctx context.Context, c *http.Client) error {
	workspace := os.Getenv("DASHSCOPE_WORKSPACE_ID")
	if !label.MatchString(workspace) {
		return errors.New("invalid workspace ID")
	}
	url := "https://" + workspace + ".cn-beijing.maas.aliyuncs.com/compatible-mode/v1/chat/completions"
	const prompt = "只输出 JSON 对象。对以下合成投递做匹配分析。岗位要求 Go 和 MySQL，候选人使用 Go 和 MySQL 开发预约接口。score 为 0 至 100 的整数，highlights 和 gaps 为字符串数组，questions 为至少一个面试问题的字符串数组。不要编造经历。"
	payload, err := json.Marshal(map[string]any{
		"model": "qwen-plus", "enable_thinking": false, "max_tokens": 512,
		"messages":        []map[string]string{{"role": "user", "content": prompt}},
		"response_format": map[string]string{"type": "json_object"},
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return errors.New("invalid request")
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv("DASHSCOPE_API_KEY"))
	req.Header.Set("Content-Type", "application/json")
	start := time.Now()
	res, err := c.Do(req)
	if err != nil {
		return errors.New("model network error or timeout; no automatic retry")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("model HTTP %d; no automatic retry", res.StatusCode)
	}
	var reply struct {
		Model   string
		Choices []struct{ Message struct{ Content string } }
		Usage   struct {
			Total *int `json:"total_tokens"`
		}
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&reply); err != nil || len(reply.Choices) != 1 {
		return errors.New("invalid model response")
	}
	var result struct {
		Score                       *int
		Highlights, Gaps, Questions []string
	}
	if err := json.Unmarshal([]byte(reply.Choices[0].Message.Content), &result); err != nil ||
		result.Score == nil || *result.Score < 0 || *result.Score > 100 || result.Highlights == nil || result.Gaps == nil || len(result.Questions) == 0 {
		return errors.New("invalid analysis fields")
	}
	for _, items := range [][]string{result.Highlights, result.Gaps, result.Questions} {
		for _, v := range items {
			if strings.TrimSpace(v) == "" {
				return errors.New("empty analysis item")
			}
		}
	}
	usage := "not provided"
	if reply.Usage.Total != nil {
		usage = fmt.Sprint(*reply.Usage.Total)
	}
	fmt.Printf("model=qwen-plus elapsed=%s total_tokens=%s score=%d highlights=%d gaps=%d questions=%d\n", time.Since(start).Round(time.Millisecond), usage, *result.Score, len(result.Highlights), len(result.Gaps), len(result.Questions))
	return nil
}
