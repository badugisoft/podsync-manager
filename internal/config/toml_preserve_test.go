package config

import (
	"reflect"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

func TestMarshalPreservingOrder_CustomAndFeedOrder(t *testing.T) {
	existing := `# Global settings
[server]
port = 8080
hostname = "https://pod.example.com"

[storage]
type = "local"

[feeds]

[feeds.zeta]
url = "https://www.youtube.com/channel/UCzeta"
format = "audio"

[feeds.zeta.custom]
title = "Zeta Show"
author = "Zeta Host"
cover_art = "https://old.example.com/zeta.jpg"

[feeds.alpha]
url = "https://www.youtube.com/channel/UCalpha"
format = "video"
youtube_dl_args = [
  "--extractor-args",
  "youtube:player-client=android",
]
`

	var cfg PodsyncConfig
	if err := toml.Unmarshal([]byte(existing), &cfg); err != nil {
		t.Fatalf("unmarshal existing failed: %v", err)
	}

	// Update cover_art in zeta.custom without changing anything else
	cfg.Feeds["zeta"].Custom.CoverArt = "https://pod.example.com/_covers/zeta.jpg"

	got, err := MarshalPreservingOrder(existing, &cfg)
	if err != nil {
		t.Fatalf("MarshalPreservingOrder failed: %v", err)
	}

	// 1. Top-level comment and section order preserved ([server] before [storage] before [feeds], zeta before alpha)
	if !strings.Contains(got, "# Global settings") {
		t.Fatalf("expected leading comment preserved, got:\n%s", got)
	}
	if strings.Index(got, "[feeds.zeta]") > strings.Index(got, "[feeds.alpha]") {
		t.Fatalf("expected [feeds.zeta] to remain before [feeds.alpha], got:\n%s", got)
	}

	// 2. Custom keys order preserved (title before author before cover_art)
	titleIdx := strings.Index(got, `title = 'Zeta Show'`)
	if titleIdx == -1 {
		titleIdx = strings.Index(got, `title = "Zeta Show"`)
	}
	authorIdx := strings.Index(got, `author =`)
	coverIdx := strings.Index(got, `cover_art =`)
	if titleIdx == -1 || authorIdx == -1 || coverIdx == -1 {
		t.Fatalf("missing expected custom keys in output:\n%s", got)
	}
	if !(titleIdx < authorIdx && authorIdx < coverIdx) {
		t.Fatalf("expected title < author < cover_art order preserved, got:\n%s", got)
	}

	// 3. New cover_art value applied
	if !strings.Contains(got, "https://pod.example.com/_covers/zeta.jpg") {
		t.Fatalf("expected updated cover_art value in output:\n%s", got)
	}

	// 4. Untouched multiline youtube_dl_args preserved verbatim
	if !strings.Contains(got, "\"--extractor-args\",\n  \"youtube:player-client=android\",") {
		t.Fatalf("expected untouched multiline youtube_dl_args preserved, got:\n%s", got)
	}

	// 5. Semantic equivalence check
	var gotMap, wantMap map[string]any
	if err := toml.Unmarshal([]byte(got), &gotMap); err != nil {
		t.Fatalf("unmarshal got failed: %v", err)
	}
	freshBytes, _ := toml.Marshal(&cfg)
	_ = toml.Unmarshal(freshBytes, &wantMap)
	if !reflect.DeepEqual(gotMap, wantMap) {
		t.Fatalf("semantic mismatch:\ngot:  %#v\nwant: %#v", gotMap, wantMap)
	}
}

func TestMarshalPreservingOrder_NewSubtableAndDeletedFeed(t *testing.T) {
	existing := `[server]
hostname = "https://pod.example.com"

[feeds.first]
url = "https://www.youtube.com/channel/UC1"

[feeds.second]
url = "https://www.youtube.com/channel/UC2"
`

	var cfg PodsyncConfig
	if err := toml.Unmarshal([]byte(existing), &cfg); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	// Add custom subtable to first, delete second, add third
	cfg.Feeds["first"].Custom = &FeedCustom{
		Title:    "First Title",
		CoverArt: "https://pod.example.com/_covers/first.png",
	}
	delete(cfg.Feeds, "second")
	cfg.Feeds["third"] = &FeedConfig{
		URL: "https://www.youtube.com/channel/UC3",
	}

	got, err := MarshalPreservingOrder(existing, &cfg)
	if err != nil {
		t.Fatalf("MarshalPreservingOrder failed: %v", err)
	}

	if strings.Contains(got, "[feeds.second]") {
		t.Fatalf("expected deleted feed [feeds.second] to be removed:\n%s", got)
	}

	firstIdx := strings.Index(got, "[feeds.first]")
	customIdx := strings.Index(got, "[feeds.first.custom]")
	thirdIdx := strings.Index(got, "[feeds.third]")
	if !(firstIdx != -1 && customIdx != -1 && thirdIdx != -1 && firstIdx < customIdx && customIdx < thirdIdx) {
		t.Fatalf("expected [feeds.first] < [feeds.first.custom] < [feeds.third], got:\n%s", got)
	}
}

func TestMarshalFeedSnippetPreservingOrder(t *testing.T) {
	existing := `[server]
port = 8080

[feeds.my_show]
format = "audio"
url = "https://www.youtube.com/channel/UC1"

[feeds.my_show.custom]
title = "My Show"
cover_art = "https://example.com/old.jpg"
`
	feed := &FeedConfig{
		URL:    "https://www.youtube.com/channel/UC1",
		Format: "audio",
		Custom: &FeedCustom{
			Title:    "My Show",
			CoverArt: "https://example.com/new.jpg",
		},
	}

	got, err := MarshalFeedSnippetPreservingOrder(existing, "my_show", feed)
	if err != nil {
		t.Fatalf("MarshalFeedSnippetPreservingOrder failed: %v", err)
	}

	if strings.Index(got, "format =") > strings.Index(got, "url =") {
		t.Fatalf("expected format before url in feed snippet:\n%s", got)
	}
	if strings.Index(got, "title =") > strings.Index(got, "cover_art =") {
		t.Fatalf("expected title before cover_art in feed snippet:\n%s", got)
	}
}
