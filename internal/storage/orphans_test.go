package storage

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeTestFile(t *testing.T, path, content string, modTime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("mkdir failed for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("write failed for %s: %v", path, err)
	}
	if !modTime.IsZero() {
		if err := os.Chtimes(path, modTime, modTime); err != nil {
			t.Fatalf("chtimes failed for %s: %v", path, err)
		}
	}
}

func findOrphanByRelKey(items []OrphanFile, relKey string) *OrphanFile {
	for i := range items {
		if items[i].RelKey == relKey {
			return &items[i]
		}
	}
	return nil
}

func TestScanAndDeleteOrphanFilesLocal(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.toml")
	dataDir := filepath.Join(tmpDir, "data")

	configContent := `[server]
hostname = "https://pod.example.com/"
data_dir = "` + dataDir + `"

[storage]
type = "local"

[feeds.feed_a]
url = "https://www.youtube.com/channel/UC_A"

[feeds.feed_a.custom]
cover_art = "https://pod.example.com/_covers/feed_a.jpg?t=12345"

[feeds.feed_b]
url = "https://www.youtube.com/channel/UC_B"

[feeds.feed_b.custom]
cover_art = "https://cdn.example.com/external_cover.png"

[feeds.feed_no_xml]
url = "https://www.youtube.com/channel/UC_C"
`
	if err := os.WriteFile(cfgPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("failed to write config: %v", err)
	}

	t.Setenv("PODSYNC_CONFIG_PATH", cfgPath)
	t.Setenv("PODSYNC_DATA_DIR", dataDir)

	now := time.Now().UTC()
	oldTime := now.Add(-3 * time.Hour)
	recentTime := now.Add(-5 * time.Minute)

	// 1. Connected cover for feed_a (with query param in config) -> NOT orphan
	writeTestFile(t, filepath.Join(dataDir, "_covers", "feed_a.jpg"), "cover-a", oldTime)

	// 2. Cover for deleted feed -> orphan (feed_not_found, deletable)
	writeTestFile(t, filepath.Join(dataDir, "_covers", "deleted_feed.png"), "cover-del", oldTime)

	// 3. Unreferenced cover for existing feed_b -> orphan (cover_unreferenced, deletable)
	writeTestFile(t, filepath.Join(dataDir, "_covers", "feed_b.webp"), "cover-b-old", oldTime)

	// 4. Recently uploaded cover for feed_c (not yet saved in config) -> orphan (feed_not_found, protected)
	writeTestFile(t, filepath.Join(dataDir, "_covers", "feed_c.png"), "cover-c-new", recentTime)

	// 5. feed_a.xml and media files
	feedAXML := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>Feed A</title>
    <item>
      <guid>ep1</guid>
      <title>Ep 1</title>
      <enclosure url="https://pod.example.com/feed_a/ep1.mp3" length="1024" type="audio/mpeg" />
    </item>
    <item>
      <guid>_guid_only</guid>
      <title>Guid Only</title>
      <enclosure url="https://pod.example.com/feed_a/guid_only.mp3" length="2048" type="audio/mpeg" />
    </item>
  </channel>
</rss>`
	writeTestFile(t, filepath.Join(dataDir, "feed_a.xml"), feedAXML, oldTime)
	writeTestFile(t, filepath.Join(dataDir, "feed_a", "ep1.mp3"), "ep1-audio", oldTime)
	writeTestFile(t, filepath.Join(dataDir, "feed_a", "_guid_only.mp3"), "guid-only-audio", oldTime)
	writeTestFile(t, filepath.Join(dataDir, "feed_a", "old_orphan.mp3"), "old-orphan", oldTime)
	writeTestFile(t, filepath.Join(dataDir, "feed_a", "just_uploaded.mp3"), "new-orphan", recentTime)

	// 6. Deleted feed media + XML -> orphan (feed_not_found)
	writeTestFile(t, filepath.Join(dataDir, "deleted_feed.xml"), "<rss/>", oldTime)
	writeTestFile(t, filepath.Join(dataDir, "deleted_feed", "ep99.mp3"), "deleted-ep", oldTime)

	// 7. Existing feed with missing XML -> skipped safely, media NOT flagged
	writeTestFile(t, filepath.Join(dataDir, "feed_no_xml", "ep_safe.mp3"), "safe-ep", oldTime)

	// 8. Hidden/temp files -> ignored completely
	writeTestFile(t, filepath.Join(dataDir, ".DS_Store"), "ds", oldTime)
	writeTestFile(t, filepath.Join(dataDir, "feed_a", "downloading.mp3.part"), "part", oldTime)
	writeTestFile(t, filepath.Join(dataDir, "_covers", "tmp.jpg.tmp"), "tmp", oldTime)

	ctx := context.Background()
	res, err := ScanOrphanFiles(ctx, 60)
	if err != nil {
		t.Fatalf("ScanOrphanFiles failed: %v", err)
	}

	if res.StorageType != "local" {
		t.Fatalf("StorageType = %q, want local", res.StorageType)
	}

	// Connected cover and referenced episode must not be in Items
	if findOrphanByRelKey(res.Items, "_covers/feed_a.jpg") != nil {
		t.Fatal("connected cover _covers/feed_a.jpg should not be flagged")
	}
	if findOrphanByRelKey(res.Items, "feed_a/ep1.mp3") != nil {
		t.Fatal("referenced episode feed_a/ep1.mp3 should not be flagged")
	}
	if findOrphanByRelKey(res.Items, "feed_no_xml/ep_safe.mp3") != nil {
		t.Fatal("feed_no_xml/ep_safe.mp3 should be skipped when XML is unavailable")
	}

	// Skipped feeds check
	if len(res.SkippedFeeds) != 1 || res.SkippedFeeds[0].FeedID != "feed_no_xml" {
		t.Fatalf("unexpected SkippedFeeds: %+v", res.SkippedFeeds)
	}

	// Verify expected orphan reasons & protection flags
	if got := findOrphanByRelKey(res.Items, "_covers/deleted_feed.png"); got == nil || got.Reason != OrphanReasonFeedNotFound || got.Protected {
		t.Fatalf("unexpected item for _covers/deleted_feed.png: %+v", got)
	}
	if got := findOrphanByRelKey(res.Items, "_covers/feed_b.webp"); got == nil || got.Reason != OrphanReasonCoverUnreferenced || got.Protected {
		t.Fatalf("unexpected item for _covers/feed_b.webp: %+v", got)
	}
	if got := findOrphanByRelKey(res.Items, "_covers/feed_c.png"); got == nil || got.Reason != OrphanReasonFeedNotFound || !got.Protected {
		t.Fatalf("unexpected item for _covers/feed_c.png: %+v", got)
	}
	if got := findOrphanByRelKey(res.Items, "feed_a/_guid_only.mp3"); got == nil || got.Reason != OrphanReasonGuidMismatch || got.Protected {
		t.Fatalf("unexpected item for feed_a/_guid_only.mp3: %+v", got)
	}
	if got := findOrphanByRelKey(res.Items, "feed_a/old_orphan.mp3"); got == nil || got.Reason != OrphanReasonNotInFeedXML || got.Protected {
		t.Fatalf("unexpected item for feed_a/old_orphan.mp3: %+v", got)
	}
	if got := findOrphanByRelKey(res.Items, "feed_a/just_uploaded.mp3"); got == nil || got.Reason != OrphanReasonNotInFeedXML || !got.Protected {
		t.Fatalf("unexpected item for feed_a/just_uploaded.mp3: %+v", got)
	}
	if got := findOrphanByRelKey(res.Items, "deleted_feed.xml"); got == nil || got.Reason != OrphanReasonFeedNotFound || got.Protected {
		t.Fatalf("unexpected item for deleted_feed.xml: %+v", got)
	}
	if got := findOrphanByRelKey(res.Items, "deleted_feed/ep99.mp3"); got == nil || got.Reason != OrphanReasonFeedNotFound || got.Protected {
		t.Fatalf("unexpected item for deleted_feed/ep99.mp3: %+v", got)
	}

	if res.Summary.DeletableCount != 6 {
		t.Fatalf("DeletableCount = %d, want 6", res.Summary.DeletableCount)
	}
	if res.Summary.GuidMismatchCount != 1 {
		t.Fatalf("GuidMismatchCount = %d, want 1", res.Summary.GuidMismatchCount)
	}
	if res.Summary.ProtectedCount != 2 {
		t.Fatalf("ProtectedCount = %d, want 2", res.Summary.ProtectedCount)
	}

	// Test DeleteOrphanFiles including invalid key rejection
	delRes, err := DeleteOrphanFiles(ctx, []string{
		"_covers/deleted_feed.png",
		"deleted_feed/ep99.mp3",
		"deleted_feed.xml",
		"../escape.txt",
		"/etc/passwd",
		"Invalid-Feed/file.mp3",
	})
	if err != nil {
		t.Fatalf("DeleteOrphanFiles failed: %v", err)
	}
	if delRes.DeletedCount != 3 {
		t.Fatalf("DeletedCount = %d, want 3 (deleted=%v, failed=%v)", delRes.DeletedCount, delRes.DeletedKeys, delRes.FailedKeys)
	}
	if len(delRes.FailedKeys) != 3 {
		t.Fatalf("FailedKeys len = %d, want 3 (%v)", len(delRes.FailedKeys), delRes.FailedKeys)
	}

	// Verify deleted files are actually gone and empty feed dir was cleaned up
	if _, err := os.Stat(filepath.Join(dataDir, "deleted_feed")); !os.IsNotExist(err) {
		t.Fatalf("expected empty deleted_feed directory to be removed, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dataDir, "feed_a", "ep1.mp3")); err != nil {
		t.Fatalf("connected episode should still exist: %v", err)
	}
}
