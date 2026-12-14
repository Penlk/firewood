package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"github.com/Penlk/firewood/backend/internal/config"
	"github.com/Penlk/firewood/backend/internal/domain/problem"
)

type Storage struct {
	client          *minio.Client
	bucket, baseURL string
}

func New(cfg *config.Config) (*Storage, error) {
	endpoint, err := url.Parse(cfg.S3Endpoint)
	if err != nil || endpoint.Host == "" || (endpoint.Scheme != "https" && endpoint.Scheme != "http") || endpoint.Path != "" {
		return nil, errors.New("invalid S3_ENDPOINT")
	}
	client, err := minio.New(endpoint.Host, &minio.Options{
		Creds: credentials.NewStaticV4(cfg.S3AccessKey, cfg.S3SecretKey, ""), Secure: endpoint.Scheme == "https",
	})
	if err != nil {
		return nil, err
	}
	return &Storage{client: client, bucket: cfg.S3Bucket, baseURL: cfg.MediaURL}, nil
}

func (s *Storage) URL(id string) string { return s.baseURL + "/" + id }

func (s *Storage) Put(ctx context.Context, key, contentType string, data []byte) error {
	_, err := s.client.PutObject(ctx, s.bucket, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{ContentType: contentType})
	return err
}

func (s *Storage) Delete(ctx context.Context, key string) error {
	return s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
}

func (s *Storage) Open(ctx context.Context, key string) (io.ReadCloser, string, int64, error) {
	obj, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, "", 0, err
	}
	info, err := obj.Stat()
	if err != nil {
		obj.Close()
		if minio.ToErrorResponse(err).Code == "NoSuchKey" {
			err = problem.NotFound()
		}
		return nil, "", 0, err
	}
	return obj, info.ContentType, info.Size, nil
}

func (s *Storage) Prepare(ctx context.Context, dir string, keys []string) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return err
	}
	if !exists {
		if err := s.client.MakeBucket(ctx, s.bucket, minio.MakeBucketOptions{}); err != nil &&
			minio.ToErrorResponse(err).Code != "BucketAlreadyOwnedByYou" {
			return err
		}
	}
	for _, key := range keys {
		_, err = s.client.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{})
		if err == nil {
			continue
		}
		if minio.ToErrorResponse(err).Code != "NoSuchKey" {
			return err
		}
		data, err := os.ReadFile(filepath.Join(dir, filepath.Base(key)))
		if err != nil {
			return err
		}
		if err = s.Put(ctx, key, "image/jpeg", data); err != nil {
			return err
		}
	}
	return nil
}
