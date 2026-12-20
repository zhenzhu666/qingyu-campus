package storage

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"regexp"

	"github.com/huaweicloud/huaweicloud-sdk-go-obs/obs"
)

type obsStore struct {
	bucket string
	client func(context.Context) (*obs.ObsClient, error)
}

func huawei(c *http.Client) (Store, error) {
	region, bucket := os.Getenv("OBS_REGION"), os.Getenv("OBS_BUCKET")
	ak, sk, token := os.Getenv("OBS_ACCESS_KEY_ID"), os.Getenv("OBS_SECRET_ACCESS_KEY"), os.Getenv("OBS_SECURITY_TOKEN")
	label := regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$`)
	if !label.MatchString(region) || !label.MatchString(bucket) || ak == "" || sk == "" {
		return nil, errors.New("incomplete OBS configuration")
	}
	endpoint := "https://obs." + region + ".myhuaweicloud.com"
	// OBS binds a context to the SDK client. Keep it per operation and reuse the HTTP transport.
	return obsStore{bucket, func(ctx context.Context) (*obs.ObsClient, error) {
		return obs.New(ak, sk, endpoint, obs.WithSecurityToken(token), obs.WithRequestContext(ctx),
			obs.WithSignature(obs.SignatureObs), obs.WithHttpClient(c), obs.WithSslVerify(true), obs.WithMaxRedirectCount(0), obs.WithMaxRetryCount(0))
	}}, nil
}
func (s obsStore) Put(ctx context.Context, key string, data []byte) error {
	c, err := s.client(ctx)
	if err != nil {
		return errors.New("OBS initialization failed")
	}
	acl, err := c.GetBucketAcl(s.bucket)
	if err != nil || acl.Owner.ID == "" || len(acl.Grants) == 0 {
		return errors.New("cannot verify OBS ACL")
	}
	for _, g := range acl.Grants {
		if g.Grantee.ID != acl.Owner.ID || g.Grantee.URI != "" {
			return errors.New("owner-only OBS bucket required")
		}
	}
	input := &obs.PutObjectInput{Body: bytes.NewReader(data)}
	input.Bucket = s.bucket
	input.Key = key
	input.ContentType = "application/octet-stream"
	input.ContentLength = int64(len(data))
	_, err = c.PutObject(input, obs.WithCustomHeader("x-obs-forbid-overwrite", "true"))
	if err != nil {
		return errors.New("OBS upload failed")
	}
	return nil
}
func (s obsStore) Get(ctx context.Context, key string) ([]byte, error) {
	c, err := s.client(ctx)
	if err != nil {
		return nil, errors.New("OBS initialization failed")
	}
	input := &obs.GetObjectInput{}
	input.Bucket = s.bucket
	input.Key = key
	out, err := c.GetObject(input)
	if err != nil {
		return nil, errors.New("OBS download failed")
	}
	return read(out.Body)
}
