package storage

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
)

func TestPresign(t *testing.T) {
	cfg := aws.Config{Region: "us-east-1", Credentials: aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
		return aws.Credentials{AccessKeyID: "local", SecretAccessKey: "secret"}, nil
	})}
	for _, endpoint := range []string{"http://127.0.0.1:9000", "https://account.r2.cloudflarestorage.com"} {
		client := New(cfg, endpoint)
		for _, put := range []bool{true, false} {
			var raw string
			var err error
			if put {
				raw, err = client.PresignPutURL(t.Context(), "bucket", "a b/key", "image/png", 48, time.Minute)
			} else {
				raw, err = client.PresignGetURL(t.Context(), "bucket", "a b/key", time.Minute)
			}
			if err != nil {
				t.Fatal(err)
			}
			u, err := url.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			q := u.Query()
			if u.Scheme+"://"+u.Host != endpoint || u.Path != "/bucket/a b/key" || q.Get("X-Amz-Signature") == "" || q.Get("X-Amz-Expires") != "60" {
				t.Fatalf("invalid URL: %s", raw)
			}
			if put {
				headers := q.Get("X-Amz-SignedHeaders")
				if !strings.Contains(headers, "content-type") || !strings.Contains(headers, "content-length") {
					t.Fatalf("missing upload constraints in %s", headers)
				}
			}
		}
		if _, err := client.PresignGetURL(t.Context(), "bucket", "key", 0); err == nil {
			t.Fatal("accepted zero TTL")
		}
	}
}
