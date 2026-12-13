package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	awsConfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/badugisoft/podsync-manager/internal/config"
)

var (
	validFeedIDRegex = regexp.MustCompile(`^[a-z0-9_]+$`)
	coverExtensions  = []string{"jpg", "png", "webp", "gif"}
)

type CoverUploadResult struct {
	URL         string `json:"url"`
	Key         string `json:"key"`
	StorageType string `json:"storageType"`
	Size        int64  `json:"size"`
	ContentType string `json:"contentType"`
}

func isLocalStorage(cfg *config.PodsyncConfig) bool {
	return cfg == nil || cfg.Storage == nil || cfg.Storage.Type == "" || cfg.Storage.Type == "local"
}

func resolveLocalDataDir(cfg *config.PodsyncConfig) string {
	if d := strings.TrimSpace(os.Getenv("PODSYNC_DATA_DIR")); d != "" {
		return d
	}
	if cfg != nil && cfg.Server != nil && strings.TrimSpace(cfg.Server.DataDir) != "" {
		return strings.TrimSpace(cfg.Server.DataDir)
	}
	return "/app/data"
}

func resolvePublicBaseURL(cfg *config.PodsyncConfig) string {
	baseURL := "http://localhost:8080"
	if cfg != nil && cfg.Server != nil && strings.TrimSpace(cfg.Server.Hostname) != "" {
		baseURL = strings.TrimSpace(cfg.Server.Hostname)
	}
	baseURL = strings.TrimRight(baseURL, "/")

	if cfg != nil && cfg.Server != nil {
		cleanPath := strings.Trim(strings.TrimSpace(cfg.Server.Path), "/")
		if cleanPath != "" && !strings.HasSuffix(baseURL, "/"+cleanPath) {
			baseURL = baseURL + "/" + cleanPath
		}
	}
	return baseURL
}

func resolveS3Key(cfg *config.PodsyncConfig, relKey string) string {
	cleanRel := strings.TrimLeft(relKey, "/")
	if cfg != nil && cfg.Storage != nil && cfg.Storage.S3 != nil {
		prefix := strings.Trim(strings.TrimSpace(cfg.Storage.S3.Prefix), "/")
		if prefix != "" {
			return prefix + "/" + cleanRel
		}
	}
	return cleanRel
}

func isAllowedCoverExt(ext string) bool {
	for _, allowed := range coverExtensions {
		if ext == allowed {
			return true
		}
	}
	return false
}

type StorageUsage struct {
	TotalBytes           int64   `json:"totalBytes"`
	TotalGigabytes       float64 `json:"totalGigabytes"`
	FileCount            int     `json:"fileCount"`
	PercentageOfFreeTier float64 `json:"percentageOfFreeTier"`
	StorageType          string  `json:"storageType"`
}

func getDirectorySize(dirPath string) (int64, int, error) {
	var totalBytes int64
	var fileCount int

	err := filepath.WalkDir(dirPath, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			info, err := d.Info()
			if err == nil {
				totalBytes += info.Size()
				fileCount++
			}
		}
		return nil
	})
	return totalBytes, fileCount, err
}

func CalculateStorageUsage(ctx context.Context) (*StorageUsage, error) {
	cfg, _, err := config.LoadConfig()
	if err != nil {
		return nil, err
	}

	// 1. Local storage mode
	if cfg.Storage != nil && cfg.Storage.Type == "local" {
		localDir := "/app/data"
		if cfg.Server != nil && cfg.Server.DataDir != "" {
			localDir = cfg.Server.DataDir
		}

		totalBytes, fileCount, _ := getDirectorySize(localDir)
		totalGB := math.Round(float64(totalBytes)/(1024*1024*1024)*100) / 100
		pct := math.Round(math.Min((totalGB/10.0)*100.0, 100.0)*10) / 10

		return &StorageUsage{
			TotalBytes:           totalBytes,
			TotalGigabytes:       totalGB,
			FileCount:            fileCount,
			PercentageOfFreeTier: pct,
			StorageType:          "local",
		}, nil
	}

	// 2. S3 mode
	s3Config := cfg.Storage.S3

	endpoint := os.Getenv("AWS_ENDPOINT")
	if endpoint == "" && s3Config != nil {
		endpoint = s3Config.EndpointURL
	}

	accessKeyID := os.Getenv("AWS_ACCESS_KEY_ID")
	if accessKeyID == "" {
		accessKeyID = os.Getenv("AWS_ACCESS_KEY")
	}

	secretAccessKey := os.Getenv("AWS_SECRET_ACCESS_KEY")
	if secretAccessKey == "" {
		secretAccessKey = os.Getenv("AWS_SECRET_KEY")
	}

	bucket := "podsync-data"
	if s3Config != nil && s3Config.Bucket != "" {
		bucket = s3Config.Bucket
	} else if b := os.Getenv("AWS_BUCKET"); b != "" {
		bucket = b
	}

	region := "auto"
	if s3Config != nil && s3Config.Region != "" {
		region = s3Config.Region
	} else if r := os.Getenv("AWS_REGION"); r != "" {
		region = r
	}

	if accessKeyID == "" || secretAccessKey == "" {
		return nil, errors.New("ERR_S3_CREDENTIALS_MISSING")
	}

	creds := credentials.NewStaticCredentialsProvider(accessKeyID, secretAccessKey, "")
	awsCfg, err := awsConfig.LoadDefaultConfig(ctx,
		awsConfig.WithRegion(region),
		awsConfig.WithCredentialsProvider(creds),
	)
	if err != nil {
		return nil, err
	}

	s3Client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if endpoint != "" {
			o.BaseEndpoint = &endpoint
		}
		if s3Config != nil && s3Config.ForcePathStyle != nil {
			o.UsePathStyle = *s3Config.ForcePathStyle
		}
	})

	var totalBytes int64
	var fileCount int
	var continuationToken *string

	for {
		input := &s3.ListObjectsV2Input{
			Bucket:            &bucket,
			ContinuationToken: continuationToken,
		}

		output, err := s3Client.ListObjectsV2(ctx, input)
		if err != nil {
			return nil, err
		}

		for _, item := range output.Contents {
			if item.Size != nil {
				totalBytes += *item.Size
			}
			fileCount++
		}

		if !*output.IsTruncated {
			break
		}
		continuationToken = output.NextContinuationToken
	}

	totalGB := math.Round(float64(totalBytes)/(1024*1024*1024)*100) / 100
	pct := math.Round(math.Min((totalGB/10.0)*100.0, 100.0)*10) / 10

	return &StorageUsage{
		TotalBytes:           totalBytes,
		TotalGigabytes:       totalGB,
		FileCount:            fileCount,
		PercentageOfFreeTier: pct,
		StorageType:          "s3",
	}, nil
}

// getS3ClientAndBucket returns initialized S3 client and target bucket name
func getS3ClientAndBucket(ctx context.Context) (*s3.Client, string, error) {
	cfg, _, err := config.LoadConfig()
	if err != nil {
		return nil, "", err
	}
	if isLocalStorage(cfg) {
		return nil, "", errors.New("not using S3 storage")
	}

	s3Config := cfg.Storage.S3
	endpoint := os.Getenv("AWS_ENDPOINT")
	if endpoint == "" && s3Config != nil {
		endpoint = s3Config.EndpointURL
	}

	accessKeyID := os.Getenv("AWS_ACCESS_KEY_ID")
	if accessKeyID == "" {
		accessKeyID = os.Getenv("AWS_ACCESS_KEY")
	}

	secretAccessKey := os.Getenv("AWS_SECRET_ACCESS_KEY")
	if secretAccessKey == "" {
		secretAccessKey = os.Getenv("AWS_SECRET_KEY")
	}

	bucket := "podsync-data"
	if s3Config != nil && s3Config.Bucket != "" {
		bucket = s3Config.Bucket
	} else if b := os.Getenv("AWS_BUCKET"); b != "" {
		bucket = b
	}

	region := "auto"
	if s3Config != nil && s3Config.Region != "" {
		region = s3Config.Region
	} else if r := os.Getenv("AWS_REGION"); r != "" {
		region = r
	}

	if accessKeyID == "" || secretAccessKey == "" {
		return nil, "", errors.New("ERR_S3_CREDENTIALS_MISSING")
	}

	creds := credentials.NewStaticCredentialsProvider(accessKeyID, secretAccessKey, "")
	awsCfg, err := awsConfig.LoadDefaultConfig(ctx,
		awsConfig.WithRegion(region),
		awsConfig.WithCredentialsProvider(creds),
	)
	if err != nil {
		return nil, "", err
	}

	s3Client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if endpoint != "" {
			o.BaseEndpoint = &endpoint
		}
		if s3Config != nil && s3Config.ForcePathStyle != nil {
			o.UsePathStyle = *s3Config.ForcePathStyle
		}
	})

	return s3Client, bucket, nil
}

// DeleteStorageFile deletes a single media file from storage (S3 or local disk).
func DeleteStorageFile(ctx context.Context, key string) error {
	cfg, _, err := config.LoadConfig()
	if err != nil {
		return err
	}

	if cfg.Storage != nil && cfg.Storage.Type == "local" {
		localDir := "/app/data"
		if cfg.Server != nil && cfg.Server.DataDir != "" {
			localDir = cfg.Server.DataDir
		}
		filePath := filepath.Join(localDir, key)
		_ = os.Remove(filePath)
		return nil
	}

	client, bucket, err := getS3ClientAndBucket(ctx)
	if err != nil {
		return err
	}

	_, err = client.DeleteObject(ctx, &s3.DeleteObjectInput{
		Bucket: &bucket,
		Key:    &key,
	})
	return err
}

// DeleteFeedStorageFiles deletes all media files under {feedId}/ from storage.
func DeleteFeedStorageFiles(ctx context.Context, feedID string) error {
	cfg, _, err := config.LoadConfig()
	if err != nil {
		return err
	}

	prefix := feedID + "/"

	if cfg.Storage != nil && cfg.Storage.Type == "local" {
		localDir := "/app/data"
		if cfg.Server != nil && cfg.Server.DataDir != "" {
			localDir = cfg.Server.DataDir
		}
		feedDir := filepath.Join(localDir, feedID)
		_ = os.RemoveAll(feedDir)
		return nil
	}

	client, bucket, err := getS3ClientAndBucket(ctx)
	if err != nil {
		return err
	}

	var continuationToken *string
	for {
		listOut, err := client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{
			Bucket:            &bucket,
			Prefix:            &prefix,
			ContinuationToken: continuationToken,
		})
		if err != nil {
			return err
		}

		for _, item := range listOut.Contents {
			if item.Key != nil {
				_, _ = client.DeleteObject(ctx, &s3.DeleteObjectInput{
					Bucket: &bucket,
					Key:    item.Key,
				})
			}
		}

		if !*listOut.IsTruncated {
			break
		}
		continuationToken = listOut.NextContinuationToken
	}

	return nil
}

// UploadCoverImage saves a feed cover image under _covers/{feedId}.{ext} in local disk or S3.
func UploadCoverImage(ctx context.Context, feedID string, data []byte, contentType string, ext string) (*CoverUploadResult, error) {
	feedID = strings.ToLower(strings.TrimSpace(feedID))
	if !validFeedIDRegex.MatchString(feedID) {
		return nil, errors.New("invalid feed ID")
	}
	ext = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), "."))
	if !isAllowedCoverExt(ext) {
		return nil, errors.New("unsupported cover image extension")
	}
	if len(data) == 0 {
		return nil, errors.New("empty cover image data")
	}

	cfg, _, err := config.LoadConfig()
	if err != nil {
		return nil, err
	}

	relKey := fmt.Sprintf("_covers/%s.%s", feedID, ext)
	publicURL := fmt.Sprintf("%s/%s", resolvePublicBaseURL(cfg), relKey)

	if isLocalStorage(cfg) {
		coversDir := filepath.Join(resolveLocalDataDir(cfg), "_covers")
		if err := os.MkdirAll(coversDir, 0755); err != nil {
			return nil, err
		}

		for _, otherExt := range coverExtensions {
			if otherExt != ext {
				_ = os.Remove(filepath.Join(coversDir, fmt.Sprintf("%s.%s", feedID, otherExt)))
			}
		}

		targetPath := filepath.Join(coversDir, fmt.Sprintf("%s.%s", feedID, ext))
		tmpPath := targetPath + ".tmp"
		if err := os.WriteFile(tmpPath, data, 0644); err != nil {
			if err := os.WriteFile(targetPath, data, 0644); err != nil {
				return nil, err
			}
		} else if err := os.Rename(tmpPath, targetPath); err != nil {
			_ = os.Remove(tmpPath)
			if err := os.WriteFile(targetPath, data, 0644); err != nil {
				return nil, err
			}
		}

		return &CoverUploadResult{
			URL:         publicURL,
			Key:         relKey,
			StorageType: "local",
			Size:        int64(len(data)),
			ContentType: contentType,
		}, nil
	}

	client, bucket, err := getS3ClientAndBucket(ctx)
	if err != nil {
		return nil, err
	}

	for _, otherExt := range coverExtensions {
		if otherExt != ext {
			oldKey := resolveS3Key(cfg, fmt.Sprintf("_covers/%s.%s", feedID, otherExt))
			_, _ = client.DeleteObject(ctx, &s3.DeleteObjectInput{
				Bucket: &bucket,
				Key:    &oldKey,
			})
		}
	}

	s3Key := resolveS3Key(cfg, relKey)
	cacheControl := "public, max-age=3600"
	_, err = client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:       &bucket,
		Key:          &s3Key,
		Body:         bytes.NewReader(data),
		ContentType:  &contentType,
		CacheControl: &cacheControl,
	})
	if err != nil {
		return nil, err
	}

	return &CoverUploadResult{
		URL:         publicURL,
		Key:         s3Key,
		StorageType: "s3",
		Size:        int64(len(data)),
		ContentType: contentType,
	}, nil
}

// DeleteCoverImage removes all _covers/{feedId}.{ext} files from local disk or S3.
func DeleteCoverImage(ctx context.Context, feedID string) error {
	feedID = strings.ToLower(strings.TrimSpace(feedID))
	if !validFeedIDRegex.MatchString(feedID) {
		return errors.New("invalid feed ID")
	}

	cfg, _, err := config.LoadConfig()
	if err != nil {
		return err
	}

	if isLocalStorage(cfg) {
		coversDir := filepath.Join(resolveLocalDataDir(cfg), "_covers")
		for _, ext := range coverExtensions {
			_ = os.Remove(filepath.Join(coversDir, fmt.Sprintf("%s.%s", feedID, ext)))
		}
		return nil
	}

	client, bucket, err := getS3ClientAndBucket(ctx)
	if err != nil {
		return err
	}

	for _, ext := range coverExtensions {
		s3Key := resolveS3Key(cfg, fmt.Sprintf("_covers/%s.%s", feedID, ext))
		_, _ = client.DeleteObject(ctx, &s3.DeleteObjectInput{
			Bucket: &bucket,
			Key:    &s3Key,
		})
	}
	return nil
}
