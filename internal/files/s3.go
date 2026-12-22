package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"

	"example.com/dynamis-code/apps-template/internal/platform/config"
)

type s3Store struct {
	client                *s3.Client
	presign               *s3.PresignClient
	bucket                string
	confirmedPutSemantics bool
	versionedSnapshots    bool
	publicationProvider   string
}

func newS3Store(ctx context.Context, cfg config.Storage) (*s3Store, error) {
	if (cfg.S3AccessKeyID == "") != (cfg.S3SecretAccessKey == "") {
		missing := "STORAGE_S3_SECRET_ACCESS_KEY"
		if cfg.S3AccessKeyID == "" {
			missing = "STORAGE_S3_ACCESS_KEY_ID"
		}
		return nil, fmt.Errorf("%s is required when the other S3 credential is set", missing)
	}
	loadOptions := []func(*awsconfig.LoadOptions) error{awsconfig.WithRegion(cfg.S3Region)}
	if cfg.S3AccessKeyID != "" {
		loadOptions = append(loadOptions, awsconfig.WithCredentialsProvider(aws.CredentialsProviderFunc(
			func(context.Context) (aws.Credentials, error) {
				return aws.Credentials{AccessKeyID: cfg.S3AccessKeyID, SecretAccessKey: cfg.S3SecretAccessKey}, nil
			},
		)))
	}
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx, loadOptions...)
	if err != nil {
		return nil, err
	}
	client := s3.NewFromConfig(awsCfg, func(options *s3.Options) {
		options.UsePathStyle = cfg.S3ForcePathStyle
		// Generic S3-compatible endpoints reject unsolicited flexible checksum
		// trailers on large uploads; require explicit checksum inputs instead.
		options.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		options.ResponseChecksumValidation = aws.ResponseChecksumValidationWhenRequired
		if cfg.S3Endpoint != "" {
			options.BaseEndpoint = aws.String(cfg.S3Endpoint)
		}
	})
	providerHash := sha256.Sum256([]byte(fmt.Sprintf("%q:%q:%q:%t", cfg.S3Endpoint, cfg.S3Region, cfg.S3Bucket, cfg.S3ForcePathStyle)))
	return &s3Store{
		client: client, presign: s3.NewPresignClient(client), bucket: cfg.S3Bucket, confirmedPutSemantics: cfg.S3ConfirmedPutSemantics, versionedSnapshots: cfg.S3VersionedSnapshots, publicationProvider: hex.EncodeToString(providerHash[:]),
	}, nil
}

func (s *s3Store) Put(ctx context.Context, key string, source io.Reader, size int64, contentType string) error {
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key), Body: source,
		ContentLength: aws.Int64(size), ContentType: aws.String(contentType), IfNoneMatch: aws.String("*"),
	})
	return err
}

func (*s3Store) FenceAndDelete(context.Context, string) error {
	return ErrNotSupported
}

func (*s3Store) Stage(_ context.Context, key string) (*os.File, func() error, error) {
	return s3Stage(key)
}

func (*s3Store) InspectStage(context.Context, string) (int64, func(), error) {
	return 0, nil, ErrNotSupported
}

func (s *s3Store) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	result, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key),
	})
	if err != nil {
		if isS3NotFound(err) {
			return nil, ErrObjectNotFound
		}
		return nil, err
	}
	return result.Body, nil
}

func (s *s3Store) Head(ctx context.Context, key string) (ObjectInfo, error) {
	result, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key),
	})
	if err != nil {
		if isS3NotFound(err) {
			return ObjectInfo{}, ErrObjectNotFound
		}
		return ObjectInfo{}, err
	}
	if result.ContentLength == nil {
		return ObjectInfo{}, ErrSizeMismatch
	}
	contentType := ""
	if result.ContentType != nil {
		contentType = *result.ContentType
	}
	return ObjectInfo{Size: *result.ContentLength, ContentType: contentType}, nil
}

func isS3NotFound(err error) bool {
	var responseErr *smithyhttp.ResponseError
	if errors.As(err, &responseErr) && responseErr.HTTPStatusCode() == http.StatusNotFound {
		return true
	}
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		return apiErr.ErrorCode() == "NoSuchKey" || apiErr.ErrorCode() == "NotFound"
	}
	return false
}

// RequiresCompletion is true because a streamed object written through the
// application is verified by Complete before the file becomes ready.
func (*s3Store) RequiresCompletion() bool { return true }

func (s *s3Store) ProvesSuccessfulPut() bool { return s.confirmedPutSemantics && s.versionedSnapshots }

func (s *s3Store) PublicationProvider() string { return s.publicationProvider }

func (s *s3Store) PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error) {
	result, err := s.presign.PresignGetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key),
	}, s3.WithPresignExpires(ttl))
	if err != nil {
		return "", err
	}
	return result.URL, nil
}
