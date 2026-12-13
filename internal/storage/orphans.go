package storage

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/badugisoft/podsync-manager/internal/config"
)

type OrphanCategory string

const (
	OrphanCategoryCover OrphanCategory = "cover"
	OrphanCategoryMedia OrphanCategory = "media"
)

type OrphanReason string

const (
	OrphanReasonFeedNotFound      OrphanReason = "feed_not_found"
	OrphanReasonCoverUnreferenced OrphanReason = "cover_unreferenced"
	OrphanReasonNotInFeedXML      OrphanReason = "not_in_feed_xml"
	OrphanReasonGuidMismatch      OrphanReason = "guid_enclosure_mismatch"
)

type OrphanFile struct {
	Key          string         `json:"key"`
	RelKey       string         `json:"relKey"`
	Category     OrphanCategory `json:"category"`
	FeedID       string         `json:"feedId"`
	FileName     string         `json:"fileName"`
	Size         int64          `json:"size"`
	LastModified time.Time      `json:"lastModified"`
	Reason       OrphanReason   `json:"reason"`
	Protected    bool           `json:"protected"`
	PreviewURL   string         `json:"previewUrl,omitempty"`
}

type SkippedFeed struct {
	FeedID string `json:"feedId"`
	Reason string `json:"reason"`
}

type OrphanScanSummary struct {
	TotalScannedFiles int   `json:"totalScannedFiles"`
	DeletableCount    int   `json:"deletableCount"`
	DeletableBytes    int64 `json:"deletableBytes"`
	ProtectedCount    int   `json:"protectedCount"`
	ProtectedBytes    int64 `json:"protectedBytes"`
	GuidMismatchCount int   `json:"guidMismatchCount"`
	CoverCount        int   `json:"coverCount"`
	MediaCount        int   `json:"mediaCount"`
}

type OrphanScanResult struct {
	StorageType  string            `json:"storageType"`
	ScannedAt    time.Time         `json:"scannedAt"`
	GraceMinutes int               `json:"graceMinutes"`
	Summary      OrphanScanSummary `json:"summary"`
	Items        []OrphanFile      `json:"items"`
	SkippedFeeds []SkippedFeed     `json:"skippedFeeds"`
}

type OrphanDeleteResult struct {
	DeletedKeys  []string `json:"deletedKeys"`
	FailedKeys   []string `json:"failedKeys"`
	DeletedCount int      `json:"deletedCount"`
}

type storageObject struct {
	Key          string
	RelKey       string
	Size         int64
	LastModified time.Time
}

type minimalRSS struct {
	Channel struct {
		Items []struct {
			GUID      string `xml:"guid"`
			Enclosure struct {
				URL string `xml:"url,attr"`
			} `xml:"enclosure"`
		} `xml:"item"`
	} `xml:"channel"`
}

type feedXMLRefs struct {
	enclosures map[string]bool
	guids      map[string]bool
}

// shouldIgnoreStoragePath skips hidden/metadata files and incomplete download temp files.
func shouldIgnoreStoragePath(relKey string) bool {
	if relKey == "" {
		return true
	}
	parts := strings.Split(relKey, "/")
	for _, part := range parts {
		if part == "" || strings.HasPrefix(part, ".") {
			return true
		}
	}
	lowerName := strings.ToLower(parts[len(parts)-1])
	return strings.HasSuffix(lowerName, ".tmp") ||
		strings.HasSuffix(lowerName, ".part") ||
		strings.HasSuffix(lowerName, ".ytdl")
}

func resolveS3Prefix(cfg *config.PodsyncConfig) string {
	if cfg != nil && cfg.Storage != nil && cfg.Storage.S3 != nil {
		trimmed := strings.Trim(strings.TrimSpace(cfg.Storage.S3.Prefix), "/")
		if trimmed != "" {
			return trimmed + "/"
		}
	}
	return ""
}

func listStorageObjects(ctx context.Context, cfg *config.PodsyncConfig) ([]storageObject, string, *s3.Client, string, error) {
	if isLocalStorage(cfg) {
		localDir := resolveLocalDataDir(cfg)
		var objs []storageObject

		if _, err := os.Stat(localDir); os.IsNotExist(err) {
			return objs, "local", nil, "", nil
		}

		err := filepath.WalkDir(localDir, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if d.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(localDir, p)
			if err != nil {
				return nil
			}
			relKey := filepath.ToSlash(rel)
			if shouldIgnoreStoragePath(relKey) {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			objs = append(objs, storageObject{
				Key:          relKey,
				RelKey:       relKey,
				Size:         info.Size(),
				LastModified: info.ModTime().UTC(),
			})
			return nil
		})
		return objs, "local", nil, "", err
	}

	client, bucket, err := getS3ClientAndBucket(ctx)
	if err != nil {
		return nil, "s3", nil, "", err
	}

	prefix := resolveS3Prefix(cfg)
	var objs []storageObject
	var continuationToken *string

	for {
		input := &s3.ListObjectsV2Input{
			Bucket:            &bucket,
			ContinuationToken: continuationToken,
		}
		if prefix != "" {
			input.Prefix = &prefix
		}

		out, err := client.ListObjectsV2(ctx, input)
		if err != nil {
			return nil, "s3", nil, "", err
		}

		for _, item := range out.Contents {
			if item.Key == nil {
				continue
			}
			fullKey := *item.Key
			relKey := fullKey
			if prefix != "" {
				if !strings.HasPrefix(fullKey, prefix) {
					continue
				}
				relKey = strings.TrimPrefix(fullKey, prefix)
			}
			relKey = strings.TrimLeft(relKey, "/")
			if shouldIgnoreStoragePath(relKey) {
				continue
			}

			var size int64
			if item.Size != nil {
				size = *item.Size
			}
			var lm time.Time
			if item.LastModified != nil {
				lm = item.LastModified.UTC()
			}

			objs = append(objs, storageObject{
				Key:          fullKey,
				RelKey:       relKey,
				Size:         size,
				LastModified: lm,
			})
		}

		if out.IsTruncated == nil || !*out.IsTruncated {
			break
		}
		continuationToken = out.NextContinuationToken
	}

	return objs, "s3", client, bucket, nil
}

func extractReferencedCovers(cfg *config.PodsyncConfig) map[string]bool {
	refs := make(map[string]bool)
	if cfg == nil || cfg.Feeds == nil {
		return refs
	}

	for _, feedCfg := range cfg.Feeds {
		if feedCfg == nil || feedCfg.Custom == nil {
			continue
		}
		raw := strings.TrimSpace(feedCfg.Custom.CoverArt)
		if raw == "" {
			continue
		}

		p := raw
		if u, err := url.Parse(raw); err == nil && u.Path != "" {
			p = u.Path
		} else {
			if idx := strings.IndexAny(p, "?#"); idx != -1 {
				p = p[:idx]
			}
		}
		if unescaped, err := url.PathUnescape(p); err == nil {
			p = unescaped
		}

		var coverName string
		if idx := strings.Index(p, "/_covers/"); idx != -1 {
			coverName = p[idx+len("/_covers/"):]
		} else if strings.HasPrefix(p, "_covers/") {
			coverName = strings.TrimPrefix(p, "_covers/")
		}

		coverName = strings.TrimSpace(coverName)
		if coverName != "" && !strings.Contains(coverName, "/") {
			refs[strings.ToLower(coverName)] = true
		}
	}

	return refs
}

func readFeedXMLBytes(ctx context.Context, cfg *config.PodsyncConfig, s3Client *s3.Client, bucket, feedID string) ([]byte, error) {
	relXML := feedID + ".xml"

	if isLocalStorage(cfg) {
		xmlPath := filepath.Join(resolveLocalDataDir(cfg), relXML)
		if data, err := os.ReadFile(xmlPath); err == nil {
			return data, nil
		}
	} else if s3Client != nil {
		s3Key := resolveS3Key(cfg, relXML)
		out, err := s3Client.GetObject(ctx, &s3.GetObjectInput{
			Bucket: &bucket,
			Key:    &s3Key,
		})
		if err == nil {
			defer out.Body.Close()
			if data, readErr := io.ReadAll(io.LimitReader(out.Body, 20<<20)); readErr == nil {
				return data, nil
			}
		}
	}

	// Fallback to HTTP fetch from configured public URL
	xmlURL := fmt.Sprintf("%s/%s.xml", resolvePublicBaseURL(cfg), feedID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, xmlURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "PodsyncManager/0.2.0")

	httpClient := &http.Client{Timeout: 10 * time.Second}
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("unexpected status code: %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, 20<<20))
}

func loadFeedReferencedMedia(ctx context.Context, cfg *config.PodsyncConfig, s3Client *s3.Client, bucket, feedID string) (*feedXMLRefs, error) {
	data, err := readFeedXMLBytes(ctx, cfg, s3Client, bucket, feedID)
	if err != nil {
		return nil, err
	}

	var rss minimalRSS
	if err := xml.Unmarshal(data, &rss); err != nil {
		return nil, err
	}

	refs := &feedXMLRefs{
		enclosures: make(map[string]bool),
		guids:      make(map[string]bool),
	}
	for _, item := range rss.Channel.Items {
		if g := strings.TrimSpace(item.GUID); g != "" {
			refs.guids[g] = true
		}
		rawURL := strings.TrimSpace(item.Enclosure.URL)
		if rawURL == "" {
			continue
		}
		p := rawURL
		if u, err := url.Parse(rawURL); err == nil && u.Path != "" {
			p = u.Path
		} else if idx := strings.IndexAny(p, "?#"); idx != -1 {
			p = p[:idx]
		}
		base := path.Base(p)
		if base != "" && base != "." && base != "/" {
			refs.enclosures[base] = true
			if unescaped, err := url.PathUnescape(base); err == nil && unescaped != "" {
				refs.enclosures[unescaped] = true
			}
		}
	}
	return refs, nil
}

// ScanOrphanFiles scans local or S3 storage for orphaned cover images and podcast media files.
func ScanOrphanFiles(ctx context.Context, graceMinutes int) (*OrphanScanResult, error) {
	if graceMinutes < 0 {
		graceMinutes = 0
	}
	if graceMinutes > 10080 {
		graceMinutes = 10080
	}

	cfg, _, err := config.LoadConfig()
	if err != nil {
		return nil, err
	}

	objs, storageType, s3Client, bucket, err := listStorageObjects(ctx, cfg)
	if err != nil {
		return nil, err
	}

	referencedCovers := extractReferencedCovers(cfg)
	publicBaseURL := resolvePublicBaseURL(cfg)

	// Identify existing feeds that have media files in storage so we only parse their XMLs.
	feedsNeedingXML := make(map[string]bool)
	for _, obj := range objs {
		parts := strings.Split(obj.RelKey, "/")
		if len(parts) == 2 && parts[0] != "_covers" && validFeedIDRegex.MatchString(parts[0]) {
			if cfg.Feeds != nil && cfg.Feeds[parts[0]] != nil {
				feedsNeedingXML[parts[0]] = true
			}
		}
	}

	feedReferencedFiles := make(map[string]*feedXMLRefs)
	skippedFeedSet := make(map[string]bool)
	skippedFeeds := []SkippedFeed{}

	for feedID := range feedsNeedingXML {
		refs, err := loadFeedReferencedMedia(ctx, cfg, s3Client, bucket, feedID)
		if err != nil {
			skippedFeedSet[feedID] = true
			skippedFeeds = append(skippedFeeds, SkippedFeed{
				FeedID: feedID,
				Reason: "feed_xml_unavailable",
			})
			continue
		}
		feedReferencedFiles[feedID] = refs
	}

	now := time.Now().UTC()
	graceDuration := time.Duration(graceMinutes) * time.Minute

	items := []OrphanFile{}
	summary := OrphanScanSummary{
		TotalScannedFiles: len(objs),
	}

	for _, obj := range objs {
		parts := strings.Split(obj.RelKey, "/")
		var (
			isOrphan   bool
			category   OrphanCategory
			feedID     string
			fileName   string
			reason     OrphanReason
			previewURL string
		)

		switch {
		case len(parts) == 2 && parts[0] == "_covers":
			fileName = parts[1]
			feedID = strings.ToLower(strings.TrimSuffix(fileName, path.Ext(fileName)))
			if referencedCovers[strings.ToLower(fileName)] {
				continue
			}
			isOrphan = true
			category = OrphanCategoryCover
			if cfg.Feeds == nil || cfg.Feeds[feedID] == nil {
				reason = OrphanReasonFeedNotFound
			} else {
				reason = OrphanReasonCoverUnreferenced
			}
			previewURL = fmt.Sprintf("%s/%s", publicBaseURL, obj.RelKey)

		case len(parts) == 1 && strings.HasSuffix(strings.ToLower(parts[0]), ".xml"):
			fileName = parts[0]
			stem := strings.TrimSuffix(parts[0], path.Ext(parts[0]))
			if validFeedIDRegex.MatchString(stem) && (cfg.Feeds == nil || cfg.Feeds[stem] == nil) {
				isOrphan = true
				category = OrphanCategoryMedia
				feedID = stem
				reason = OrphanReasonFeedNotFound
			}

		case len(parts) == 2 && parts[0] != "_covers" && validFeedIDRegex.MatchString(parts[0]):
			feedID = parts[0]
			fileName = parts[1]
			if cfg.Feeds == nil || cfg.Feeds[feedID] == nil {
				isOrphan = true
				category = OrphanCategoryMedia
				reason = OrphanReasonFeedNotFound
			} else if !skippedFeedSet[feedID] {
				refs := feedReferencedFiles[feedID]
				if refs == nil || !refs.enclosures[fileName] {
					isOrphan = true
					category = OrphanCategoryMedia
					stem := strings.TrimSuffix(fileName, path.Ext(fileName))
					if refs != nil && refs.guids[stem] {
						reason = OrphanReasonGuidMismatch
					} else {
						reason = OrphanReasonNotInFeedXML
					}
				}
			}
		}

		if !isOrphan {
			continue
		}

		protected := graceDuration > 0 && !obj.LastModified.IsZero() && now.Sub(obj.LastModified) < graceDuration

		items = append(items, OrphanFile{
			Key:          obj.Key,
			RelKey:       obj.RelKey,
			Category:     category,
			FeedID:       feedID,
			FileName:     fileName,
			Size:         obj.Size,
			LastModified: obj.LastModified,
			Reason:       reason,
			Protected:    protected,
			PreviewURL:   previewURL,
		})

		if protected {
			summary.ProtectedCount++
			summary.ProtectedBytes += obj.Size
		} else {
			summary.DeletableCount++
			summary.DeletableBytes += obj.Size
		}
		if reason == OrphanReasonGuidMismatch {
			summary.GuidMismatchCount++
		}
		if category == OrphanCategoryCover {
			summary.CoverCount++
		} else {
			summary.MediaCount++
		}
	}

	sort.Slice(items, func(i, j int) bool {
		rank := func(it OrphanFile) int {
			if it.Protected {
				return 2
			}
			if it.Reason == OrphanReasonGuidMismatch {
				return 1
			}
			return 0
		}
		if ri, rj := rank(items[i]), rank(items[j]); ri != rj {
			return ri < rj
		}
		if items[i].Category != items[j].Category {
			return items[i].Category < items[j].Category
		}
		if items[i].FeedID != items[j].FeedID {
			return items[i].FeedID < items[j].FeedID
		}
		return items[i].LastModified.After(items[j].LastModified)
	})

	sort.Slice(skippedFeeds, func(i, j int) bool {
		return skippedFeeds[i].FeedID < skippedFeeds[j].FeedID
	})

	return &OrphanScanResult{
		StorageType:  storageType,
		ScannedAt:    now,
		GraceMinutes: graceMinutes,
		Summary:      summary,
		Items:        items,
		SkippedFeeds: skippedFeeds,
	}, nil
}

func validateOrphanRelKey(relKey string) error {
	if relKey == "" || strings.HasPrefix(relKey, "/") || strings.Contains(relKey, "\\") || strings.Contains(relKey, "..") {
		return errors.New("invalid key path")
	}
	if shouldIgnoreStoragePath(relKey) {
		return errors.New("protected or temporary file cannot be deleted")
	}

	parts := strings.Split(relKey, "/")
	switch len(parts) {
	case 1:
		if !strings.HasSuffix(strings.ToLower(parts[0]), ".xml") {
			return errors.New("invalid root file key")
		}
		stem := strings.TrimSuffix(parts[0], path.Ext(parts[0]))
		if !validFeedIDRegex.MatchString(stem) {
			return errors.New("invalid feed xml key")
		}
		return nil
	case 2:
		if parts[1] == "" {
			return errors.New("empty filename")
		}
		if parts[0] == "_covers" {
			return nil
		}
		if !validFeedIDRegex.MatchString(parts[0]) {
			return errors.New("invalid feed directory key")
		}
		return nil
	default:
		return errors.New("unsupported key depth")
	}
}

// DeleteOrphanFiles safely validates and deletes the specified orphan keys from local disk or S3.
func DeleteOrphanFiles(ctx context.Context, keys []string) (*OrphanDeleteResult, error) {
	cfg, _, err := config.LoadConfig()
	if err != nil {
		return nil, err
	}

	res := &OrphanDeleteResult{
		DeletedKeys: []string{},
		FailedKeys:  []string{},
	}

	seen := make(map[string]bool)
	uniqueKeys := make([]string, 0, len(keys))
	for _, k := range keys {
		trimmed := strings.TrimSpace(k)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		uniqueKeys = append(uniqueKeys, trimmed)
	}

	if isLocalStorage(cfg) {
		localDir := resolveLocalDataDir(cfg)
		for _, k := range uniqueKeys {
			if err := validateOrphanRelKey(k); err != nil {
				res.FailedKeys = append(res.FailedKeys, k)
				continue
			}

			targetPath := filepath.Join(localDir, filepath.FromSlash(k))
			relCheck, err := filepath.Rel(localDir, targetPath)
			if err != nil || strings.HasPrefix(relCheck, "..") {
				res.FailedKeys = append(res.FailedKeys, k)
				continue
			}

			if err := os.Remove(targetPath); err != nil && !os.IsNotExist(err) {
				res.FailedKeys = append(res.FailedKeys, k)
				continue
			}

			// Remove empty feed subdirectory if applicable (never remove _covers or root)
			parts := strings.Split(k, "/")
			if len(parts) == 2 && parts[0] != "_covers" {
				_ = os.Remove(filepath.Dir(targetPath))
			}

			res.DeletedKeys = append(res.DeletedKeys, k)
		}
		res.DeletedCount = len(res.DeletedKeys)
		return res, nil
	}

	client, bucket, err := getS3ClientAndBucket(ctx)
	if err != nil {
		return nil, err
	}

	prefix := resolveS3Prefix(cfg)
	for _, k := range uniqueKeys {
		relKey := k
		if prefix != "" && strings.HasPrefix(k, prefix) {
			relKey = strings.TrimPrefix(k, prefix)
		}
		if err := validateOrphanRelKey(relKey); err != nil {
			res.FailedKeys = append(res.FailedKeys, k)
			continue
		}

		s3Key := resolveS3Key(cfg, relKey)
		_, err := client.DeleteObject(ctx, &s3.DeleteObjectInput{
			Bucket: &bucket,
			Key:    &s3Key,
		})
		if err != nil {
			res.FailedKeys = append(res.FailedKeys, k)
			continue
		}
		res.DeletedKeys = append(res.DeletedKeys, k)
	}

	res.DeletedCount = len(res.DeletedKeys)
	return res, nil
}
