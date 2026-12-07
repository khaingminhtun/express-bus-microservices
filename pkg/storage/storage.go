package storage

import (
	"context"
	"errors"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type Client struct{ signer *s3.PresignClient }

// New uses the client-facing endpoint so consumers can use the URLs directly.
func New(cfg aws.Config, endpoint string) *Client {
	client := s3.NewFromConfig(cfg, func(o *s3.Options) { o.BaseEndpoint = aws.String(endpoint); o.UsePathStyle = true })
	return &Client{s3.NewPresignClient(client)}
}

func validate(bucket, key string, ttl time.Duration) error {
	if bucket == "" || key == "" {
		return errors.New("bucket and object key are required")
	}
	if ttl < time.Second || ttl > 7*24*time.Hour {
		return errors.New("presign ttl must be between one second and seven days")
	}
	return nil
}

// PresignPutURL requires the uploader to send the supplied content type and length.
func (c *Client) PresignPutURL(ctx context.Context, bucket, key, contentType string, contentLength int64, ttl time.Duration) (string, error) {
	if err := validate(bucket, key, ttl); err != nil {
		return "", err
	}
	if contentType == "" || contentLength < 0 {
		return "", errors.New("content type and nonnegative content length are required")
	}
	r, err := c.signer.PresignPutObject(ctx, &s3.PutObjectInput{Bucket: &bucket, Key: &key, ContentType: &contentType, ContentLength: &contentLength}, func(o *s3.PresignOptions) { o.Expires = ttl })
	if err != nil {
		return "", err
	}
	return r.URL, nil
}

func (c *Client) PresignGetURL(ctx context.Context, bucket, key string, ttl time.Duration) (string, error) {
	if err := validate(bucket, key, ttl); err != nil {
		return "", err
	}
	r, err := c.signer.PresignGetObject(ctx, &s3.GetObjectInput{Bucket: &bucket, Key: &key}, func(o *s3.PresignOptions) { o.Expires = ttl })
	if err != nil {
		return "", err
	}
	return r.URL, nil
}
