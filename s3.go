package main

import (
	"context"
	"io"
	"log/slog"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// S3Storage defines the interface for S3-like storage operations.
// This allows for different implementations (AWS S3, local file system, etc.)
type S3Storage interface {
	PutObject(ctx context.Context, key string, reader io.Reader) (string, error)
	GetObject(ctx context.Context, key string) ([]byte, error)
	DeleteObject(ctx context.Context, key string) error
	ListObjects(ctx context.Context, prefix string) ([]string, error)
	HeadObject(ctx context.Context, key string) (*s3.HeadObjectOutput, error)
	Exists(ctx context.Context, key string) (bool, error)
}

// S3 provides an abstraction layer for Amazon S3 operations.
// It wraps the AWS SDK v2 S3 client and provides simplified methods
// for common file operations with structured logging.
type S3 struct {
	client     *s3.Client          // AWS S3 client for direct API calls
	uploader   *manager.Uploader   // Manager for multipart uploads and optimizations
	downloader *manager.Downloader // Manager for efficient downloads
	bucket     string              // S3 bucket name for all operations
	logger     *slog.Logger        // Structured logger for S3 operations
}

// NewS3 creates and initializes a new S3 client with the provided AWS configuration.
// Parameters:
//   - cfg: AWS SDK configuration (credentials, region, etc.)
//   - bucket: S3 bucket name to operate on
//
// Returns:
//   - *S3: Initialized S3 client ready for operations
func NewS3(cfg aws.Config, bucket string) *S3 {
	// Initialize a structured logger for S3 operations
	logger := slog.Default()

	client := s3.NewFromConfig(cfg)
	s3Instance := &S3{
		client:     client,
		uploader:   manager.NewUploader(client),
		downloader: manager.NewDownloader(client),
		bucket:     bucket,
		logger:     logger,
	}

	s3Instance.logger.Info("S3 client initialized",
		"component", "s3_client",
		"bucket", bucket,
		"region", cfg.Region,
		"has_uploader", s3Instance.uploader != nil,
		"has_downloader", s3Instance.downloader != nil,
	)

	return s3Instance
}

// PutObject uploads a file to S3 with the specified key.
// It uses the manager.Uploader for efficient multipart uploads of large files.
// Parameters:
//   - ctx: Context for cancellation and timeout
//   - key: S3 object key (path within the bucket)
//   - reader: io.Reader containing the file data to upload
//
// Returns:
//   - string: Public URL location of the uploaded object
//   - error: Any error that occurred during upload
func (s *S3) PutObject(ctx context.Context, key string, reader io.Reader) (string, error) {
	start := time.Now()

	s.logger.Info("starting S3 object upload",
		"operation", "put_object",
		"bucket", s.bucket,
		"key", key,
	)

	// Perform the upload with S3 manager for optimized performance
	result, err := s.uploader.Upload(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
		Body:   reader,
	})

	if err != nil {
		s.logger.Error("S3 object upload failed",
			"operation", "put_object",
			"bucket", s.bucket,
			"key", key,
			"error", err,
			"duration_ms", time.Since(start).Milliseconds(),
			"result", "failed",
		)
		return "", err
	}

	s.logger.Info("S3 object uploaded successfully",
		"operation", "put_object",
		"bucket", s.bucket,
		"key", key,
		"location", result.Location,
		"upload_id", result.UploadID,
		"duration_ms", time.Since(start).Milliseconds(),
		"result", "success",
	)

	return result.Location, nil
}

// GetObject downloads a file from S3 by its key.
// It returns the file contents as a byte slice.
// Parameters:
//   - ctx: Context for cancellation and timeout
//   - key: S3 object key to download
//
// Returns:
//   - []byte: File contents
//   - error: Any error that occurred during download
func (s *S3) GetObject(ctx context.Context, key string) ([]byte, error) {
	start := time.Now()

	s.logger.Info("starting S3 object download",
		"operation", "get_object",
		"bucket", s.bucket,
		"key", key,
	)

	// Retrieve object from S3
	result, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})

	if err != nil {
		s.logger.Error("S3 object download failed",
			"operation", "get_object",
			"bucket", s.bucket,
			"key", key,
			"error", err,
			"duration_ms", time.Since(start).Milliseconds(),
			"result", "failed",
		)
		return nil, err
	}

	// Ensure the response body is closed to prevent resource leaks
	defer func() {
		if err := result.Body.Close(); err != nil {
			s.logger.Warn("failed to close S3 response body",
				"operation", "get_object",
				"bucket", s.bucket,
				"key", key,
				"error", err,
			)
		}
	}()

	// Read the entire object body
	data, err := io.ReadAll(result.Body)
	if err != nil {
		s.logger.Error("failed to read S3 object body",
			"operation", "get_object",
			"bucket", s.bucket,
			"key", key,
			"error", err,
			"duration_ms", time.Since(start).Milliseconds(),
			"result", "failed",
		)
		return nil, err
	}

	s.logger.Info("S3 object downloaded successfully",
		"operation", "get_object",
		"bucket", s.bucket,
		"key", key,
		"content_length_bytes", len(data),
		"content_type", result.ContentType,
		"last_modified", result.LastModified,
		"duration_ms", time.Since(start).Milliseconds(),
		"result", "success",
	)

	return data, nil
}

// DeleteObject removes a file from S3 by its key.
// This operation is permanent and cannot be undone.
// Parameters:
//   - ctx: Context for cancellation and timeout
//   - key: S3 object key to delete
//
// Returns:
//   - error: Any error that occurred during deletion
func (s *S3) DeleteObject(ctx context.Context, key string) error {
	start := time.Now()

	s.logger.Info("starting S3 object deletion",
		"operation", "delete_object",
		"bucket", s.bucket,
		"key", key,
	)

	// Delete object from S3
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})

	if err != nil {
		s.logger.Error("S3 object deletion failed",
			"operation", "delete_object",
			"bucket", s.bucket,
			"key", key,
			"error", err,
			"duration_ms", time.Since(start).Milliseconds(),
			"result", "failed",
		)
		return err
	}

	s.logger.Info("S3 object deleted successfully",
		"operation", "delete_object",
		"bucket", s.bucket,
		"key", key,
		"duration_ms", time.Since(start).Milliseconds(),
		"result", "success",
	)

	return nil
}

// ListObjects lists all objects in the S3 bucket with an optional prefix filter.
// This is useful for browsing or enumerating files in a virtual directory structure.
// Parameters:
//   - ctx: Context for cancellation and timeout
//   - prefix: Optional prefix to filter objects (e.g., "students/2024/")
//
// Returns:
//   - []string: List of object keys matching the prefix
//   - error: Any error that occurred during listing
func (s *S3) ListObjects(ctx context.Context, prefix string) ([]string, error) {
	start := time.Now()

	s.logger.Info("listing S3 objects",
		"operation", "list_objects",
		"bucket", s.bucket,
		"prefix", prefix,
	)

	// List objects with optional prefix filter
	result, err := s.client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
		Bucket: aws.String(s.bucket),
		Prefix: aws.String(prefix),
	})

	if err != nil {
		s.logger.Error("S3 object listing failed",
			"operation", "list_objects",
			"bucket", s.bucket,
			"prefix", prefix,
			"error", err,
			"duration_ms", time.Since(start).Milliseconds(),
			"result", "failed",
		)
		return nil, err
	}

	var keys []string
	for _, obj := range result.Contents {
		keys = append(keys, *obj.Key)
	}

	s.logger.Info("S3 objects listed successfully",
		"operation", "list_objects",
		"bucket", s.bucket,
		"prefix", prefix,
		"object_count", len(keys),
		"truncated", result.IsTruncated,
		"key_count", result.KeyCount,
		"duration_ms", time.Since(start).Milliseconds(),
		"result", "success",
	)

	return keys, nil
}

// HeadObject retrieves metadata about an S3 object without downloading its contents.
// This is useful for checking object existence, size, or other metadata.
// Parameters:
//   - ctx: Context for cancellation and timeout
//   - key: S3 object key to inspect
//
// Returns:
//   - *s3.HeadObjectOutput: Object metadata including size, content type, etc.
//   - error: Any error that occurred (including object not found)
func (s *S3) HeadObject(ctx context.Context, key string) (*s3.HeadObjectOutput, error) {
	start := time.Now()

	s.logger.Debug("retrieving S3 object metadata",
		"operation", "head_object",
		"bucket", s.bucket,
		"key", key,
	)

	result, err := s.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})

	if err != nil {
		s.logger.Warn("failed to retrieve S3 object metadata",
			"operation", "head_object",
			"bucket", s.bucket,
			"key", key,
			"error", err,
			"duration_ms", time.Since(start).Milliseconds(),
			"result", "failed",
		)
		return nil, err
	}

	s.logger.Debug("S3 object metadata retrieved",
		"operation", "head_object",
		"bucket", s.bucket,
		"key", key,
		"content_length", result.ContentLength,
		"content_type", result.ContentType,
		"last_modified", result.LastModified,
		"duration_ms", time.Since(start).Milliseconds(),
		"result", "success",
	)

	return result, nil
}

// Exists checks if an object exists in S3 without downloading it.
// This is a convenience wrapper around HeadObject.
// Parameters:
//   - ctx: Context for cancellation and timeout
//   - key: S3 object key to check
//
// Returns:
//   - bool: True if object exists, false otherwise
//   - error: Any error other than "not found"
func (s *S3) Exists(ctx context.Context, key string) (bool, error) {
	start := time.Now()

	s.logger.Debug("checking S3 object existence",
		"operation", "exists",
		"bucket", s.bucket,
		"key", key,
	)

	_, err := s.HeadObject(ctx, key)
	if err != nil {
		// Check if error is "not found" vs other error
		if _, ok := err.(interface{ NotFound() bool }); ok {
			s.logger.Debug("S3 object not found",
				"operation", "exists",
				"bucket", s.bucket,
				"key", key,
				"duration_ms", time.Since(start).Milliseconds(),
				"result", "not_found",
			)
			return false, nil
		}

		s.logger.Warn("error checking S3 object existence",
			"operation", "exists",
			"bucket", s.bucket,
			"key", key,
			"error", err,
			"duration_ms", time.Since(start).Milliseconds(),
			"result", "error",
		)
		return false, err
	}

	s.logger.Debug("S3 object exists",
		"operation", "exists",
		"bucket", s.bucket,
		"key", key,
		"duration_ms", time.Since(start).Milliseconds(),
		"result", "exists",
	)

	return true, nil
}
