// Package storage is imported only by Logic. Keys are random and never sent to clients.
package storage

import (
	"bytes"
	"context"
	"errors"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"io"
	"jobportal/internal/config"
	"net/http"
	"time"
)

type Store interface {
	Put(context.Context, string, []byte) error
	Get(context.Context, string) ([]byte, error)
}

func Open() (Store, error) {
	switch config.Env("STORAGE_DRIVER", "s3") {
	case "s3":
		client, err := minio.New(config.Env("S3_ADDR", "127.0.0.1:19000"), &minio.Options{
			Creds:  credentials.NewStaticV4(config.Secret("store-id"), config.Secret("store-key"), ""),
			Secure: false, Region: "us-east-1", BucketLookup: minio.BucketLookupPath, MaxRetries: 1,
		})
		if err != nil {
			return nil, errors.New("invalid local storage address")
		}
		return local{client}, nil
	case "aliyun", "obs":
		client := &http.Client{Timeout: 35 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		if config.Env("STORAGE_DRIVER", "") == "obs" {
			return huawei(client)
		}
		return aliyun(client)
	default:
		return nil, errors.New("unknown storage driver")
	}
}

const bucketName = "w7-resumes"

type local struct{ client *minio.Client }

func (l local) Put(ctx context.Context, key string, data []byte) error {
	exists, err := l.client.BucketExists(ctx, bucketName)
	if err != nil {
		return errors.New("bucket lookup failed")
	}
	if !exists {
		err = l.client.MakeBucket(ctx, bucketName, minio.MakeBucketOptions{Region: "us-east-1"})
		if err != nil && minio.ToErrorResponse(err).Code != "BucketAlreadyOwnedByYou" {
			return errors.New("bucket creation failed")
		}
	}
	opts := minio.PutObjectOptions{ContentType: "application/octet-stream", DisableMultipart: true}
	opts.SetMatchETagExcept("*")
	if _, err = l.client.PutObject(ctx, bucketName, key, bytes.NewReader(data), int64(len(data)), opts); err != nil {
		return errors.New("object write failed")
	}
	return nil
}
func (l local) Get(ctx context.Context, key string) ([]byte, error) {
	obj, err := l.client.GetObject(ctx, bucketName, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, errors.New("object read failed")
	}
	return read(obj)
}
func read(r io.ReadCloser) ([]byte, error) {
	defer r.Close()
	const limit = 10 << 20
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || len(data) == 0 || len(data) > limit {
		return nil, errors.New("invalid stored object")
	}
	return data, nil
}
