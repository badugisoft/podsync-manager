package storage

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/badugisoft/podsync-manager/internal/config"
)

func TestResolvePublicBaseURL(t *testing.T) {
	tests := []struct {
		name string
		cfg  *config.PodsyncConfig
		want string
	}{
		{
			name: "nil config defaults to localhost:8080",
			cfg:  nil,
			want: "http://localhost:8080",
		},
		{
			name: "trims trailing slash",
			cfg: &config.PodsyncConfig{
				Server: &config.ServerConfig{
					Hostname: "https://pod.example.com/",
				},
			},
			want: "https://pod.example.com",
		},
		{
			name: "appends server path",
			cfg: &config.PodsyncConfig{
				Server: &config.ServerConfig{
					Hostname: "https://pod.example.com/",
					Path:     "/podcasts/",
				},
			},
			want: "https://pod.example.com/podcasts",
		},
		{
			name: "avoids duplicate path suffix",
			cfg: &config.PodsyncConfig{
				Server: &config.ServerConfig{
					Hostname: "https://pod.example.com/podcasts",
					Path:     "podcasts",
				},
			},
			want: "https://pod.example.com/podcasts",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := resolvePublicBaseURL(tc.cfg)
			if got != tc.want {
				t.Fatalf("resolvePublicBaseURL() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestResolveS3Key(t *testing.T) {
	tests := []struct {
		name   string
		prefix string
		relKey string
		want   string
	}{
		{
			name:   "empty prefix",
			prefix: "",
			relKey: "_covers/my_feed.jpg",
			want:   "_covers/my_feed.jpg",
		},
		{
			name:   "trimmed prefix",
			prefix: "/podcasts/",
			relKey: "/_covers/my_feed.jpg",
			want:   "podcasts/_covers/my_feed.jpg",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := &config.PodsyncConfig{
				Storage: &config.StorageConfig{
					Type: "s3",
					S3: &config.S3StorageConfig{
						Prefix: tc.prefix,
					},
				},
			}
			got := resolveS3Key(cfg, tc.relKey)
			if got != tc.want {
				t.Fatalf("resolveS3Key() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestUploadAndDeleteCoverImageLocal(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.toml")
	dataDir := filepath.Join(tmpDir, "data")

	configContent := `[server]
hostname = "https://pod.example.com/"
data_dir = "` + dataDir + `"

[storage]
type = "local"
`
	if err := os.WriteFile(cfgPath, []byte(configContent), 0644); err != nil {
		t.Fatalf("failed to write temp config: %v", err)
	}

	t.Setenv("PODSYNC_CONFIG_PATH", cfgPath)
	t.Setenv("PODSYNC_DATA_DIR", dataDir)

	ctx := context.Background()

	// Invalid feed IDs should be rejected
	if _, err := UploadCoverImage(ctx, "../evil", []byte("pngdata"), "image/png", "png"); err == nil {
		t.Fatal("expected error for path-traversal feed ID")
	}
	if _, err := UploadCoverImage(ctx, "Invalid-ID", []byte("pngdata"), "image/png", "png"); err == nil {
		t.Fatal("expected error for invalid feed ID characters")
	}

	// Upload PNG cover
	pngRes, err := UploadCoverImage(ctx, "tech_talk", []byte("fake-png-bytes"), "image/png", "png")
	if err != nil {
		t.Fatalf("UploadCoverImage(png) failed: %v", err)
	}
	if pngRes.URL != "https://pod.example.com/_covers/tech_talk.png" {
		t.Fatalf("unexpected URL: %q", pngRes.URL)
	}
	if pngRes.Key != "_covers/tech_talk.png" {
		t.Fatalf("unexpected Key: %q", pngRes.Key)
	}
	if pngRes.StorageType != "local" {
		t.Fatalf("unexpected StorageType: %q", pngRes.StorageType)
	}
	pngPath := filepath.Join(dataDir, "_covers", "tech_talk.png")
	if _, err := os.Stat(pngPath); err != nil {
		t.Fatalf("expected png file at %s: %v", pngPath, err)
	}

	// Replace with JPG cover -> old PNG should be cleaned up
	jpgRes, err := UploadCoverImage(ctx, "tech_talk", []byte("fake-jpg-bytes"), "image/jpeg", "jpg")
	if err != nil {
		t.Fatalf("UploadCoverImage(jpg) failed: %v", err)
	}
	if jpgRes.URL != "https://pod.example.com/_covers/tech_talk.jpg" {
		t.Fatalf("unexpected URL: %q", jpgRes.URL)
	}
	if _, err := os.Stat(pngPath); !os.IsNotExist(err) {
		t.Fatalf("expected old png file to be removed, stat err=%v", err)
	}
	jpgPath := filepath.Join(dataDir, "_covers", "tech_talk.jpg")
	if got, err := os.ReadFile(jpgPath); err != nil || string(got) != "fake-jpg-bytes" {
		t.Fatalf("expected jpg file content, err=%v", err)
	}

	// Delete cover image
	if err := DeleteCoverImage(ctx, "tech_talk"); err != nil {
		t.Fatalf("DeleteCoverImage failed: %v", err)
	}
	if _, err := os.Stat(jpgPath); !os.IsNotExist(err) {
		t.Fatalf("expected jpg file to be deleted, stat err=%v", err)
	}
}
