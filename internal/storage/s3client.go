package storage

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	smithylogging "github.com/aws/smithy-go/logging"

	"github.com/tasso-gomes/storage-service/internal/config"
)

// s3API is the subset of *s3.Client methods used by Client.
// Defined as an interface to enable unit-testing with mocks.
type s3API interface {
	PutObject(ctx context.Context, params *s3.PutObjectInput, optFns ...func(*s3.Options)) (*s3.PutObjectOutput, error)
	GetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.Options)) (*s3.GetObjectOutput, error)
	DeleteObject(ctx context.Context, params *s3.DeleteObjectInput, optFns ...func(*s3.Options)) (*s3.DeleteObjectOutput, error)
	HeadObject(ctx context.Context, params *s3.HeadObjectInput, optFns ...func(*s3.Options)) (*s3.HeadObjectOutput, error)
	CreateMultipartUpload(ctx context.Context, params *s3.CreateMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CreateMultipartUploadOutput, error)
	CompleteMultipartUpload(ctx context.Context, params *s3.CompleteMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.CompleteMultipartUploadOutput, error)
	AbortMultipartUpload(ctx context.Context, params *s3.AbortMultipartUploadInput, optFns ...func(*s3.Options)) (*s3.AbortMultipartUploadOutput, error)
}

// s3PresignAPI is the subset of *s3.PresignClient methods used by Client.
type s3PresignAPI interface {
	PresignGetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.PresignOptions)) (*smithyPresignedHTTPRequest, error)
	PresignUploadPart(ctx context.Context, params *s3.UploadPartInput, optFns ...func(*s3.PresignOptions)) (*smithyPresignedHTTPRequest, error)
}

// smithyPresignedHTTPRequest is an alias for the presigned request type returned by the SDK.
// Using a local alias so the test mock doesn't need to import smithy packages.
type smithyPresignedHTTPRequest = presignedHTTPRequest

// presignedHTTPRequest is a minimal representation of a presigned HTTP request.
type presignedHTTPRequest struct {
	URL string
}

// Client is the S3-compatible storage client implementing the Storage interface.
type Client struct {
	api     s3API
	presign s3PresignAPI
	bucket  string
	logger  *slog.Logger
}

// sdkPresignClient wraps *s3.PresignClient to satisfy s3PresignAPI.
type sdkPresignClient struct {
	c *s3.PresignClient
}

func (p *sdkPresignClient) PresignGetObject(ctx context.Context, params *s3.GetObjectInput, optFns ...func(*s3.PresignOptions)) (*presignedHTTPRequest, error) {
	req, err := p.c.PresignGetObject(ctx, params, optFns...)
	if err != nil {
		return nil, err
	}
	return &presignedHTTPRequest{URL: req.URL}, nil
}

func (p *sdkPresignClient) PresignUploadPart(ctx context.Context, params *s3.UploadPartInput, optFns ...func(*s3.PresignOptions)) (*presignedHTTPRequest, error) {
	req, err := p.c.PresignUploadPart(ctx, params, optFns...)
	if err != nil {
		return nil, err
	}
	return &presignedHTTPRequest{URL: req.URL}, nil
}

// slogAdapter bridges slog.Logger to the smithy-go logging.Logger interface.
type slogAdapter struct {
	log *slog.Logger
}

func (a slogAdapter) Logf(classification smithylogging.Classification, format string, v ...interface{}) {
	switch classification {
	case smithylogging.Warn:
		a.log.Warn(fmt.Sprintf(format, v...))
	case smithylogging.Debug:
		a.log.Debug(fmt.Sprintf(format, v...))
	default:
		a.log.Info(fmt.Sprintf(format, v...))
	}
}

// NewClient creates a new S3-compatible Client using the provided configuration.
// It configures adaptive retry with at least RetryMaxAttempts attempts and
// logs SDK-level retry activity via the provided logger.
func NewClient(ctx context.Context, cfg *config.S3Config, logger *slog.Logger) (*Client, error) {
	awscfg, err := awsconfig.LoadDefaultConfig(ctx,
		awsconfig.WithRegion(cfg.Region),
		awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		),
		awsconfig.WithRetryMode(aws.RetryModeAdaptive),
		awsconfig.WithRetryMaxAttempts(cfg.RetryMaxAttempts),
		awsconfig.WithLogger(slogAdapter{log: logger}),
		awsconfig.WithClientLogMode(aws.LogRetries),
	)
	if err != nil {
		return nil, fmt.Errorf("load aws config: %w", err)
	}

	s3Client := s3.NewFromConfig(awscfg, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(cfg.Endpoint)
		o.UsePathStyle = cfg.UsePathStyle
	})

	return &Client{
		api:     s3Client,
		presign: &sdkPresignClient{c: s3.NewPresignClient(s3Client)},
		bucket:  cfg.Bucket,
		logger:  logger,
	}, nil
}

// newClientFromAPI constructs a Client from existing interface implementations.
// Used in tests to inject mocks.
func newClientFromAPI(api s3API, presign s3PresignAPI, bucket string, logger *slog.Logger) *Client {
	return &Client{
		api:     api,
		presign: presign,
		bucket:  bucket,
		logger:  logger,
	}
}

// PutObject uploads an object to the bucket. The originalFilename is stored in
// the Content-Disposition metadata header so downloads restore the original name.
func (c *Client) PutObject(ctx context.Context, key string, body io.Reader, size int64,
	contentType, originalFilename string,
) error {
	disposition := fmt.Sprintf(`attachment; filename="%s"`, originalFilename)
	_, err := c.api.PutObject(ctx, &s3.PutObjectInput{
		Bucket:             aws.String(c.bucket),
		Key:                aws.String(key),
		Body:               body,
		ContentLength:      aws.Int64(size),
		ContentType:        aws.String(contentType),
		ContentDisposition: aws.String(disposition),
	})
	if err != nil {
		return fmt.Errorf("put object %q: %w", key, err)
	}
	return nil
}

// GetObject downloads an object from the bucket and returns a streaming reader.
// The caller is responsible for closing the returned ReadCloser.
func (c *Client) GetObject(ctx context.Context, key string) (io.ReadCloser, error) {
	out, err := c.api.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, fmt.Errorf("get object %q: %w", key, err)
	}
	return out.Body, nil
}

// DeleteObject removes an object from the bucket.
func (c *Client) DeleteObject(ctx context.Context, key string) error {
	_, err := c.api.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return fmt.Errorf("delete object %q: %w", key, err)
	}
	return nil
}

// HeadObject returns metadata for an object without downloading its body.
// Returns an error wrapping a *types.NoSuchKey if the object does not exist.
func (c *Client) HeadObject(ctx context.Context, key string) (*ObjectInfo, error) {
	out, err := c.api.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, fmt.Errorf("head object %q: %w", key, err)
	}

	info := &ObjectInfo{
		ETag: aws.ToString(out.ETag),
	}
	if out.ContentLength != nil {
		info.Size = *out.ContentLength
	}
	if out.ContentType != nil {
		info.ContentType = *out.ContentType
	}
	return info, nil
}

// CreateMultipartUpload initiates a multipart upload and returns the upload ID.
func (c *Client) CreateMultipartUpload(ctx context.Context, key, contentType string) (string, error) {
	out, err := c.api.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{
		Bucket:      aws.String(c.bucket),
		Key:         aws.String(key),
		ContentType: aws.String(contentType),
	})
	if err != nil {
		return "", fmt.Errorf("create multipart upload for %q: %w", key, err)
	}
	return aws.ToString(out.UploadId), nil
}

// CompleteMultipartUpload finalises a multipart upload assembling the provided parts.
func (c *Client) CompleteMultipartUpload(ctx context.Context, key, uploadID string, parts []CompletedPart) error {
	completed := make([]types.CompletedPart, len(parts))
	for i, p := range parts {
		completed[i] = types.CompletedPart{
			PartNumber: aws.Int32(p.PartNumber),
			ETag:       aws.String(p.ETag),
		}
	}

	_, err := c.api.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
		Bucket:   aws.String(c.bucket),
		Key:      aws.String(key),
		UploadId: aws.String(uploadID),
		MultipartUpload: &types.CompletedMultipartUpload{
			Parts: completed,
		},
	})
	if err != nil {
		return fmt.Errorf("complete multipart upload %q (uploadID=%s): %w", key, uploadID, err)
	}
	return nil
}

// AbortMultipartUpload cancels an in-progress multipart upload and frees staged parts.
func (c *Client) AbortMultipartUpload(ctx context.Context, key, uploadID string) error {
	_, err := c.api.AbortMultipartUpload(ctx, &s3.AbortMultipartUploadInput{
		Bucket:   aws.String(c.bucket),
		Key:      aws.String(key),
		UploadId: aws.String(uploadID),
	})
	if err != nil {
		return fmt.Errorf("abort multipart upload %q (uploadID=%s): %w", key, uploadID, err)
	}
	return nil
}

// PresignUploadPart generates a presigned PUT URL for a single multipart upload part.
func (c *Client) PresignUploadPart(ctx context.Context, key, uploadID string, partNumber int32,
	expiry time.Duration,
) (string, error) {
	req, err := c.presign.PresignUploadPart(ctx, &s3.UploadPartInput{
		Bucket:     aws.String(c.bucket),
		Key:        aws.String(key),
		UploadId:   aws.String(uploadID),
		PartNumber: aws.Int32(partNumber),
	}, func(o *s3.PresignOptions) {
		o.Expires = expiry
	})
	if err != nil {
		return "", fmt.Errorf("presign upload part %d for %q: %w", partNumber, key, err)
	}
	return req.URL, nil
}

// PresignGetObject generates a presigned GET URL for downloading an object.
// The disposition parameter sets the Content-Disposition response header
// (e.g. `attachment; filename="file.pdf"`).
func (c *Client) PresignGetObject(ctx context.Context, key string, expiry time.Duration,
	disposition string,
) (string, error) {
	input := &s3.GetObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	}
	if disposition != "" {
		input.ResponseContentDisposition = aws.String(disposition)
	}

	req, err := c.presign.PresignGetObject(ctx, input, func(o *s3.PresignOptions) {
		o.Expires = expiry
	})
	if err != nil {
		return "", fmt.Errorf("presign get object %q: %w", key, err)
	}
	return req.URL, nil
}
