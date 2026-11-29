package main

import (
	"bufio"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func main() {
	defaultCacheDir := ".hugo_cache/devto"
	if hugoCache := strings.TrimSpace(os.Getenv("HUGO_CACHEDIR")); hugoCache != "" {
		defaultCacheDir = filepath.Join(hugoCache, "devto")
	}

	var (
		all           = flag.Bool("all", false, "Process all published posts under content/posts with devtoSkip: false")
		includeFuture = flag.Bool("include-future", false, "With -all, include posts dated in the future")
		push          = flag.Bool("push", false, "Push article to dev.to via Forem API (default: render assets / preview only)")
		live          = flag.Bool("live", false, "Publish immediately on dev.to (default: create as draft)")
		draft         = flag.Bool("draft", false, "Force published=false even if frontmatter has devtoPublished: true")
		skipRender    = flag.Bool("skip-render", false, "Skip Playwright PNG rendering")
		checkURLs     = flag.Bool("check-urls", true, "Verify all image URLs return HTTP 200 before calling dev.to API")
		printBody     = flag.Bool("print", false, "Print converted dev.to Markdown body to stdout")
		outFile       = flag.String("out", "", "Write converted dev.to Markdown body to a file")
		baseURL       = flag.String("base-url", "https://kmcd.dev", "Site base URL")
		assetDir      = flag.String("asset-dir", "live/devto", "Local directory for rendered PNG assets")
		cacheDir      = flag.String("cache-dir", defaultCacheDir, "Content-hash cache directory for rendered PNGs (empty to disable)")
		theme         = flag.String("theme", "dark", "Theme for rendered SVGs and charts (light or dark)")
		force         = flag.Bool("force", false, "Process even if devtoSkip: true or draft: true")
	)
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: devto-publish [flags] [<post-path>...]\n\n")
		fmt.Fprintf(os.Stderr, "Converts Hugo posts into dev.to-compatible Markdown, renders SVG diagrams\n")
		fmt.Fprintf(os.Stderr, "and Chart.js charts to PNG (cached in .hugo_cache/devto), and optionally\n")
		fmt.Fprintf(os.Stderr, "creates/updates dev.to drafts via the Forem API.\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	if !*all && flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}

	loadDotEnv(".env")

	var targets []string
	if *all {
		found, err := discoverPosts("content/posts", *includeFuture, time.Now().UTC())
		if err != nil {
			fmt.Fprintf(os.Stderr, "ERROR discovering posts: %v\n", err)
			os.Exit(1)
		}
		targets = append(targets, found...)
	}
	for _, arg := range flag.Args() {
		postPath, err := resolvePostPath(arg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
			os.Exit(1)
		}
		targets = append(targets, postPath)
	}
	targets = dedupeStrings(targets)

	renderer := &Renderer{
		Theme:    *theme,
		CacheDir: *cacheDir,
	}
	defer renderer.Close()

	var client *ForemClient
	if *push {
		client = newForemClient(os.Getenv("DEVTO_API_KEY"))
	}

	exitCode := 0
	for _, postPath := range targets {
		if err := processPost(postPath, processConfig{
			push:       *push,
			live:       *live,
			draft:      *draft,
			skipRender: *skipRender,
			checkURLs:  *checkURLs,
			printBody:  *printBody,
			outFile:    *outFile,
			baseURL:    strings.TrimRight(*baseURL, "/"),
			assetDir:   *assetDir,
			force:      *force,
			quiet:      *all && !*push && !*printBody,
			renderer:   renderer,
			client:     client,
		}); err != nil {
			fmt.Fprintf(os.Stderr, "ERROR (%s): %v\n", postPath, err)
			exitCode = 1
		}
	}
	if exitCode != 0 {
		os.Exit(exitCode)
	}
}

type processConfig struct {
	push       bool
	live       bool
	draft      bool
	skipRender bool
	checkURLs  bool
	printBody  bool
	outFile    string
	baseURL    string
	assetDir   string
	force      bool
	quiet      bool
	renderer   *Renderer
	client     *ForemClient
}

// loadDotEnv loads KEY=VALUE pairs from a local .env file without overriding existing env vars.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key := strings.TrimSpace(k)
		val := strings.TrimSpace(v)
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		if key != "" && os.Getenv(key) == "" {
			_ = os.Setenv(key, val)
		}
	}
}

// discoverPosts finds all non-draft posts with devtoSkip: false under root.
func discoverPosts(root string, includeFuture bool, now time.Time) ([]string, error) {
	var paths []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "node_modules" || strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() != "index.md" {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		fmRaw, _, err := SplitDocument(string(raw))
		if err != nil {
			return nil
		}
		fm, err := ParseFrontmatter(fmRaw, path)
		if err != nil {
			return nil
		}
		if fm.Draft {
			return nil
		}
		// Require explicit devtoSkip: false
		if fm.DevtoSkip == nil || *fm.DevtoSkip {
			return nil
		}
		if !includeFuture && fm.Date != "" {
			if pubDate, ok := parsePostDate(fm.Date); ok && pubDate.After(now) {
				return nil
			}
		}
		paths = append(paths, path)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	return paths, nil
}

func parsePostDate(s string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, strings.TrimSpace(s)); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func resolvePostPath(arg string) (string, error) {
	info, err := os.Stat(arg)
	if err != nil {
		return "", err
	}
	if info.IsDir() {
		idx := filepath.Join(arg, "index.md")
		if _, err := os.Stat(idx); err != nil {
			return "", fmt.Errorf("%s is a directory without index.md", arg)
		}
		return idx, nil
	}
	return arg, nil
}

func processPost(postPath string, cfg processConfig) error {
	rawBytes, err := os.ReadFile(postPath)
	if err != nil {
		return fmt.Errorf("read post: %w", err)
	}
	raw := string(rawBytes)

	fmRaw, body, err := SplitDocument(raw)
	if err != nil {
		return err
	}
	fm, err := ParseFrontmatter(fmRaw, postPath)
	if err != nil {
		return err
	}

	if !cfg.force {
		if fm.Draft {
			return fmt.Errorf("post has draft: true (pass -force to override)")
		}
		if fm.DevtoSkip != nil && *fm.DevtoSkip {
			return fmt.Errorf("post has devtoSkip: true (set devtoSkip: false or pass -force)")
		}
	}

	postDir := filepath.Dir(postPath)
	res := ConvertMarkdown(body, ConvertOptions{
		PostDir:      postDir,
		Slug:         fm.Slug,
		BaseURL:      cfg.baseURL,
		AssetDir:     cfg.assetDir,
		AssetURLPath: "/devto",
		Theme:        cfg.renderer.Theme,
	})

	// Handle cover image (render cover.svg -> 1000x420 PNG, or link raster cover directly).
	var mainImage string
	if fm.Cover != "" {
		lowerCover := strings.ToLower(fm.Cover)
		if strings.HasPrefix(lowerCover, "http://") || strings.HasPrefix(lowerCover, "https://") {
			mainImage = fm.Cover
		} else if strings.HasSuffix(lowerCover, ".svg") {
			coverSrc := filepath.Join(postDir, fm.Cover)
			coverBytes, _ := os.ReadFile(coverSrc)
			coverName := "cover.png"
			if v := shortContentHash(cfg.renderer.Theme, coverBytes); v != "" {
				coverName = "cover-" + v + ".png"
			}
			outPath := filepath.Join(cfg.assetDir, fm.Slug, coverName)
			publicURL := fmt.Sprintf("%s/devto/%s/%s", cfg.baseURL, fm.Slug, coverName)
			res.RenderTasks = append([]RenderTask{{
				Kind:       RenderCover,
				SourcePath: coverSrc,
				OutputPath: outPath,
				PublicURL:  publicURL,
			}}, res.RenderTasks...)
			mainImage = publicURL
		} else {
			mainImage = fmt.Sprintf("%s/posts/%s/%s", cfg.baseURL, fm.Slug, strings.TrimPrefix(fm.Cover, "./"))
		}
		res.ImageURLs = append([]string{mainImage}, res.ImageURLs...)
	}

	// Render PNG assets unless skipped.
	if !cfg.skipRender && len(res.RenderTasks) > 0 {
		fmt.Printf("Rendering %d visual asset(s) for %s...\n", len(res.RenderTasks), fm.Slug)
		if err := cfg.renderer.RenderAll(res.RenderTasks); err != nil {
			return err
		}
		for _, t := range res.RenderTasks {
			fmt.Printf("  [png] %s -> %s\n", t.OutputPath, t.PublicURL)
		}
	}

	canonicalURL := fm.CanonicalURL
	if canonicalURL == "" {
		canonicalURL = fmt.Sprintf("%s/posts/%s/", cfg.baseURL, fm.Slug)
	}
	tags := NormalizeDevtoTags(fm)

	published := false
	if cfg.live {
		published = true
	} else if !cfg.draft && fm.DevtoPublished != nil && *fm.DevtoPublished {
		published = true
	}

	if !cfg.quiet {
		fmt.Printf("\nPost:      %s (%s)\n", fm.Title, postPath)
		fmt.Printf("Canonical: %s\n", canonicalURL)
		fmt.Printf("Tags:      %s\n", strings.Join(tags, ", "))
		if mainImage != "" {
			fmt.Printf("Cover:     %s\n", mainImage)
		}
		fmt.Printf("Dev.to ID: %d (target state: %s)\n", fm.DevtoID, stateLabel(published))
		for _, w := range res.Warnings {
			fmt.Printf("WARNING:   %s\n", w)
		}
	}

	if cfg.outFile != "" {
		if err := os.WriteFile(cfg.outFile, []byte(res.Body), 0o644); err != nil {
			return fmt.Errorf("write %s: %w", cfg.outFile, err)
		}
		fmt.Printf("Wrote preview Markdown to %s\n", cfg.outFile)
	}
	if cfg.printBody {
		fmt.Printf("\n--- BEGIN DEV.TO MARKDOWN ---\n%s--- END DEV.TO MARKDOWN ---\n", res.Body)
	}

	if !cfg.push {
		if !cfg.quiet {
			fmt.Printf("\nDry prep complete. Assets are built into %s/%s/ during `just build` (no PNGs checked into git).\n", cfg.assetDir, fm.Slug)
		}
		return nil
	}

	if cfg.checkURLs && len(res.ImageURLs) > 0 {
		if broken := CheckImageURLs(res.ImageURLs); len(broken) > 0 {
			return fmt.Errorf("aborting push: %d image URL(s) are not yet live on %s:\n  - %s\nDeploy the site first so %s/%s/ is live (or pass -check-urls=false to override)",
				len(broken), cfg.baseURL, strings.Join(broken, "\n  - "), cfg.assetDir, fm.Slug)
		}
	}

	payload := ForemArticlePayload{
		Title:        fm.Title,
		BodyMarkdown: res.Body,
		Published:    published,
		Description:  fm.Description,
		CanonicalURL: canonicalURL,
		Tags:         tags,
		MainImage:    mainImage,
		Series:       fm.Series,
	}

	resp, err := cfg.client.UpsertArticle(fm.DevtoID, payload)
	if err != nil {
		return err
	}

	skipFalse := false
	updatedDoc, err := UpdateFrontmatter(raw, FrontmatterUpdates{
		DevtoID:        &resp.ID,
		DevtoPublished: &resp.Published,
		DevtoSkip:      &skipFalse,
	})
	if err != nil {
		return fmt.Errorf("update frontmatter: %w", err)
	}
	if err := os.WriteFile(postPath, []byte(updatedDoc), 0o644); err != nil {
		return fmt.Errorf("write updated post: %w", err)
	}

	fmt.Printf("\nPushed to dev.to: id=%d published=%v url=%s\n", resp.ID, resp.Published, resp.URL)
	fmt.Printf("Updated frontmatter in %s\n", postPath)
	return nil
}

func stateLabel(published bool) string {
	if published {
		return "published"
	}
	return "draft"
}
