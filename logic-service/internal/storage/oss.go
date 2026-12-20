package storage

import (
	"bytes"
	"context"
	"errors"
	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss"
	"github.com/aliyun/alibabacloud-oss-go-sdk-v2/oss/credentials"
	"net/http"
	"os"
	"regexp"
)

type cloud struct {
	client *oss.Client
	bucket string
}

func aliyun(c *http.Client) (Store, error) {
	region, bucket := os.Getenv("OSS_REGION"), os.Getenv("OSS_BUCKET")
	label := regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$`)
	if !label.MatchString(region) || !label.MatchString(bucket) || os.Getenv("OSS_ACCESS_KEY_ID") == "" || os.Getenv("OSS_ACCESS_KEY_SECRET") == "" {
		return nil, errors.New("incomplete OSS configuration")
	}
	cfg := oss.LoadDefaultConfig().WithRegion(region).WithCredentialsProvider(credentials.NewEnvironmentVariableCredentialsProvider()).WithHttpClient(c).WithRetryMaxAttempts(1).WithLogLevel(oss.LogOff)
	return cloud{oss.NewClient(cfg), bucket}, nil
}
func (c cloud) Put(ctx context.Context, key string, data []byte) error {
	acl, err := c.client.GetBucketAcl(ctx, &oss.GetBucketAclRequest{Bucket: &c.bucket})
	if err != nil || acl.ACL == nil || *acl.ACL != "private" {
		return errors.New("private OSS bucket required")
	}
	_, err = c.client.PutObject(ctx, &oss.PutObjectRequest{Bucket: &c.bucket, Key: &key, Body: bytes.NewReader(data), ForbidOverwrite: oss.Ptr("true")})
	if err != nil {
		return errors.New("OSS upload failed")
	}
	return nil
}
func (c cloud) Get(ctx context.Context, key string) ([]byte, error) {
	r, err := c.client.GetObject(ctx, &oss.GetObjectRequest{Bucket: &c.bucket, Key: &key})
	if err != nil {
		return nil, errors.New("OSS download failed")
	}
	return read(r.Body)
}
