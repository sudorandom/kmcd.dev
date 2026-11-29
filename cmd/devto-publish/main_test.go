package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseFrontmatterAndNormalizeTags(t *testing.T) {
	doc := `---
title: "OmniBuf"
date: "2026-11-24T10:00:00Z"
tags: ["protobuf", "omnibuf", "grpc", "connectrpc", "performance", "golang", "serialization"]
description: "What happens if you keep .proto schemas?"
cover: "cover.svg"
slug: "omnibuf"
devtoSkip: true
canonical_url: https://kmcd.dev/posts/omnibuf/
---

Body text here.
`
	fmRaw, body, err := SplitDocument(doc)
	if err != nil {
		t.Fatalf("SplitDocument: %v", err)
	}
	if strings.TrimSpace(body) != "Body text here." {
		t.Fatalf("unexpected body: %q", body)
	}
	fm, err := ParseFrontmatter(fmRaw, "content/posts/2026/omnibuf/index.md")
	if err != nil {
		t.Fatalf("ParseFrontmatter: %v", err)
	}
	if fm.Title != "OmniBuf" || fm.Slug != "omnibuf" || fm.Cover != "cover.svg" {
		t.Fatalf("unexpected frontmatter: %+v", fm)
	}
	if fm.DevtoSkip == nil || !*fm.DevtoSkip {
		t.Fatalf("expected devtoSkip=true, got %v", fm.DevtoSkip)
	}

	tags := NormalizeDevtoTags(fm)
	want := []string{"protobuf", "omnibuf", "grpc", "connectrpc"}
	if strings.Join(tags, ",") != strings.Join(want, ",") {
		t.Fatalf("NormalizeDevtoTags = %v, want %v", tags, want)
	}

	fm.DevtoTags = []string{"Protobuf", "GoLang", "wire-format", "c++", "extra"}
	tags = NormalizeDevtoTags(fm)
	wantOverride := []string{"protobuf", "go", "wireformat", "cpp"}
	if strings.Join(tags, ",") != strings.Join(wantOverride, ",") {
		t.Fatalf("NormalizeDevtoTags override = %v, want %v", tags, wantOverride)
	}
}

func TestUpdateFrontmatterSurgical(t *testing.T) {
	doc := `---
title: "OmniBuf"
tags: ["protobuf", "omnibuf"]
devtoSkip: true
canonical_url: https://kmcd.dev/posts/omnibuf/
---

Hello world.
`
	id := 24680
	pub := false
	skip := false
	updated, err := UpdateFrontmatter(doc, FrontmatterUpdates{
		DevtoID:        &id,
		DevtoPublished: &pub,
		DevtoSkip:      &skip,
	})
	if err != nil {
		t.Fatalf("UpdateFrontmatter: %v", err)
	}

	for _, want := range []string{
		`title: "OmniBuf"`,
		`tags: ["protobuf", "omnibuf"]`,
		`devtoSkip: false`,
		`devtoId: 24680`,
		`devtoPublished: false`,
		`canonical_url: https://kmcd.dev/posts/omnibuf/`,
		`Hello world.`,
	} {
		if !strings.Contains(updated, want) {
			t.Errorf("updated doc missing %q:\n%s", want, updated)
		}
	}

	// Updating again should replace existing lines, not duplicate them.
	pubTrue := true
	updated2, err := UpdateFrontmatter(updated, FrontmatterUpdates{
		DevtoID:        &id,
		DevtoPublished: &pubTrue,
	})
	if err != nil {
		t.Fatalf("second UpdateFrontmatter: %v", err)
	}
	if strings.Count(updated2, "devtoId:") != 1 {
		t.Errorf("expected exactly 1 devtoId line:\n%s", updated2)
	}
	if strings.Count(updated2, "devtoPublished:") != 1 || !strings.Contains(updated2, "devtoPublished: true") {
		t.Errorf("expected updated devtoPublished: true:\n%s", updated2)
	}
}

func TestConvertMarkdownOmnibufFeatures(t *testing.T) {
	tmp := t.TempDir()
	svgContent := `<svg viewBox="0 0 800 400" aria-label="Skip diagram alt text"></svg>`
	if err := os.WriteFile(filepath.Join(tmp, "skip.svg"), []byte(svgContent), 0o644); err != nil {
		t.Fatal(err)
	}

	body := `Read my [series](/series/grpc-from-scratch/) and [post](/posts/foo/).

{{< diagram >}}
{{< figure src="overview.svg" alt="Overview alt" caption="Overview caption." loading="lazy" >}}
{{< /diagram >}}

{{< diagram caption="Skip caption." >}}
{{< image src="skip.svg" class="center" inline="true" >}}
{{< /diagram >}}

` + "```markdown\n{{< figure src=\"ignored.svg\" >}}\n[stay](/relative)\n```" + `

{{< tabs >}}
  {{< tab name="Decode" >}}
{{< chart sort="desc" unit="x" >}}
{
  "type": "bar",
  "options": { "plugins": { "title": { "display": true, "text": "Decode Speedup" } } }
}
{{< /chart >}}
  {{< /tab >}}
{{< /tabs >}}

{{< bigtext >}}[omnibuf.com](https://omnibuf.com){{< /bigtext >}}

{{< github-repo repo="omnibuf" description="Fast binary wire format." >}}
`

	res := ConvertMarkdown(body, ConvertOptions{
		PostDir:  tmp,
		Slug:     "omnibuf",
		BaseURL:  "https://kmcd.dev",
		AssetDir: "static/devto",
	})

	if len(res.Warnings) > 0 {
		t.Errorf("unexpected warnings: %v", res.Warnings)
	}
	if len(res.RenderTasks) != 3 {
		t.Fatalf("expected 3 render tasks (2 SVGs + 1 chart), got %d: %+v", len(res.RenderTasks), res.RenderTasks)
	}

	checks := []string{
		`[series](https://kmcd.dev/series/grpc-from-scratch/)`,
		`[post](https://kmcd.dev/posts/foo/)`,
		`![Overview alt](https://kmcd.dev/devto/omnibuf/overview.png)`,
		`*Overview caption.*`,
		`![Skip diagram alt text](https://kmcd.dev/devto/omnibuf/skip.png?v=`,
		`*Skip caption.*`,
		`{{< figure src="ignored.svg" >}}`,
		`[stay](/relative)`,
		`### Decode`,
		`![Decode Speedup](https://kmcd.dev/devto/omnibuf/chart-1-decode-speedup.png?v=`,
		`### [omnibuf.com](https://omnibuf.com)`,
		`> **[github.com/omnibuf](https://github.com/omnibuf)**: Fast binary wire format.`,
	}
	for _, want := range checks {
		if !strings.Contains(res.Body, want) {
			t.Errorf("converted markdown missing %q:\n%s", want, res.Body)
		}
	}
}

func TestConvertActualOmnibufPostHasZeroWarnings(t *testing.T) {
	postPath := filepath.Join("..", "..", "content", "posts", "2026", "omnibuf", "index.md")
	raw, err := os.ReadFile(postPath)
	if err != nil {
		t.Skipf("omnibuf post not found at %s: %v", postPath, err)
	}
	fmRaw, body, err := SplitDocument(string(raw))
	if err != nil {
		t.Fatalf("SplitDocument: %v", err)
	}
	fm, err := ParseFrontmatter(fmRaw, postPath)
	if err != nil {
		t.Fatalf("ParseFrontmatter: %v", err)
	}
	res := ConvertMarkdown(body, ConvertOptions{
		PostDir:  filepath.Dir(postPath),
		Slug:     fm.Slug,
		BaseURL:  "https://kmcd.dev",
		AssetDir: "static/devto",
	})
	if len(res.Warnings) > 0 {
		t.Fatalf("omnibuf post produced warnings: %v", res.Warnings)
	}
	if len(res.RenderTasks) != 4 {
		t.Fatalf("expected 4 body render tasks (overview.svg, skip-fields.svg, 2 charts), got %d", len(res.RenderTasks))
	}
}

func TestForemClientUpsert(t *testing.T) {
	var gotMethod, gotPath, gotKey string
	var gotReq ForemArticleRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotKey = r.Header.Get("api-key")
		if err := json.NewDecoder(r.Body).Decode(&gotReq); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(ForemArticleResponse{
			ID:        999,
			Title:     gotReq.Article.Title,
			URL:       "https://dev.to/sudorandom/omnibuf-abc",
			Published: gotReq.Article.Published,
		})
	}))
	defer srv.Close()

	client := newForemClient("test-secret")
	client.BaseURL = srv.URL

	resp, err := client.UpsertArticle(0, ForemArticlePayload{
		Title:        "OmniBuf",
		BodyMarkdown: "Hello",
		Published:    false,
		Tags:         []string{"protobuf", "omnibuf"},
	})
	if err != nil {
		t.Fatalf("POST UpsertArticle: %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/articles" || gotKey != "test-secret" {
		t.Fatalf("unexpected POST call: %s %s key=%q", gotMethod, gotPath, gotKey)
	}
	if resp.ID != 999 || resp.Published {
		t.Fatalf("unexpected response: %+v", resp)
	}

	_, err = client.UpsertArticle(999, ForemArticlePayload{
		Title:        "OmniBuf",
		BodyMarkdown: "Updated",
		Published:    false,
	})
	if err != nil {
		t.Fatalf("PUT UpsertArticle: %v", err)
	}
	if gotMethod != http.MethodPut || gotPath != "/articles/999" {
		t.Fatalf("unexpected PUT call: %s %s", gotMethod, gotPath)
	}
}

func TestLoadDotEnvAndDiscoverPostsAndCacheHit(t *testing.T) {
	tmp := t.TempDir()

	// 1. Test .env loading without overriding existing env vars
	envFile := filepath.Join(tmp, ".env")
	if err := os.WriteFile(envFile, []byte("# comment\nDEVTO_TEST_A=hello\nDEVTO_TEST_B=\"quoted\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DEVTO_TEST_A", "")
	t.Setenv("DEVTO_TEST_B", "already-set")
	loadDotEnv(envFile)
	if got := os.Getenv("DEVTO_TEST_A"); got != "hello" {
		t.Fatalf("DEVTO_TEST_A = %q, want hello", got)
	}
	if got := os.Getenv("DEVTO_TEST_B"); got != "already-set" {
		t.Fatalf("DEVTO_TEST_B was overwritten: %q", got)
	}

	// 2. Test discoverPosts filtering (devtoSkip, draft, future date)
	writePost := func(rel, content string) {
		p := filepath.Join(tmp, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writePost("posts/2026/live-post/index.md", "---\ntitle: Live\ndate: 2026-01-01\ndevtoSkip: false\n---\nHi\n")
	writePost("posts/2026/skipped-post/index.md", "---\ntitle: Skip\ndate: 2026-01-01\ndevtoSkip: true\n---\nHi\n")
	writePost("posts/2026/draft-post/index.md", "---\ntitle: Draft\ndate: 2026-01-01\ndraft: true\ndevtoSkip: false\n---\nHi\n")
	writePost("posts/2026/future-post/index.md", "---\ntitle: Future\ndate: 2099-01-01\ndevtoSkip: false\n---\nHi\n")

	now := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)
	found, err := discoverPosts(filepath.Join(tmp, "posts"), false, now)
	if err != nil {
		t.Fatalf("discoverPosts: %v", err)
	}
	if len(found) != 1 || !strings.HasSuffix(found[0], "live-post/index.md") {
		t.Fatalf("discoverPosts(includeFuture=false) = %v, want only live-post", found)
	}

	foundFuture, err := discoverPosts(filepath.Join(tmp, "posts"), true, now)
	if err != nil {
		t.Fatalf("discoverPosts future: %v", err)
	}
	if len(foundFuture) != 2 {
		t.Fatalf("discoverPosts(includeFuture=true) = %v, want 2 posts", foundFuture)
	}

	// 3. Test Renderer cache hit copies cached PNG without starting Playwright
	svgPath := filepath.Join(tmp, "sample.svg")
	if err := os.WriteFile(svgPath, []byte(`<svg viewBox="0 0 100 100"></svg>`), 0o644); err != nil {
		t.Fatal(err)
	}
	cacheDir := filepath.Join(tmp, "cache")
	outPath := filepath.Join(tmp, "out", "sample.png")
	r := &Renderer{Theme: "light", CacheDir: cacheDir}
	task := RenderTask{Kind: RenderSVG, SourcePath: svgPath, OutputPath: outPath}
	key, err := r.cacheKey(task)
	if err != nil {
		t.Fatalf("cacheKey: %v", err)
	}
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	fakePNG := []byte("fake-png-bytes")
	if err := os.WriteFile(filepath.Join(cacheDir, key+".png"), fakePNG, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.RenderAll([]RenderTask{task}); err != nil {
		t.Fatalf("RenderAll cache hit: %v", err)
	}
	if r.browser != nil {
		t.Fatalf("expected browser to remain nil on cache hit")
	}
	gotBytes, err := os.ReadFile(outPath)
	if err != nil || string(gotBytes) != string(fakePNG) {
		t.Fatalf("cached output mismatch: %q (%v)", string(gotBytes), err)
	}
}
