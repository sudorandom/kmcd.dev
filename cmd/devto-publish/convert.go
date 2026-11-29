package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// RenderTaskKind distinguishes SVG diagrams, cover images, Chart.js configs, and D2 diagrams.
type RenderTaskKind string

const (
	RenderSVG   RenderTaskKind = "svg"
	RenderCover RenderTaskKind = "cover"
	RenderChart RenderTaskKind = "chart"
	RenderD2    RenderTaskKind = "d2"
)

// RenderTask represents one visual asset to render to PNG for dev.to hosting.
type RenderTask struct {
	Kind       RenderTaskKind
	SourcePath string // For SVG / Cover
	RawContent string // For Chart JSON / D2 source
	ChartUnit  string
	ChartSort  string
	OutputPath string // Local file path (e.g. static/devto/<slug>/foo.png)
	PublicURL  string // Public URL (e.g. https://kmcd.dev/devto/<slug>/foo.png)
}

// ConvertOptions configures Hugo-to-dev.to Markdown conversion.
type ConvertOptions struct {
	PostDir      string // e.g. content/posts/2026/omnibuf
	Slug         string // e.g. omnibuf
	BaseURL      string // e.g. https://kmcd.dev
	GitURL       string // e.g. https://github.com/sudorandom/kmcd.dev
	AssetDir     string // e.g. live/devto
	AssetURLPath string // e.g. /devto
	Theme        string // e.g. dark or light (used for cache-busting version hash)
}

// ConvertResult holds the converted dev.to Markdown, collected render tasks, and warnings.
type ConvertResult struct {
	Body        string
	RenderTasks []RenderTask
	ImageURLs   []string
	Warnings    []string
}

// ConvertMarkdown transforms Hugo shortcodes and relative URLs into dev.to-compatible Markdown.
func ConvertMarkdown(body string, opts ConvertOptions) ConvertResult {
	baseURL := strings.TrimRight(opts.BaseURL, "/")
	if opts.GitURL == "" {
		opts.GitURL = "https://github.com/sudorandom/kmcd.dev"
	}
	if opts.AssetURLPath == "" {
		opts.AssetURLPath = "/devto"
	}
	opts.BaseURL = baseURL

	c := &converter{
		opts:     opts,
		usedName: make(map[string]int),
	}

	// Protect fenced code blocks from shortcode/link rewrites.
	protected, blocks := protectCodeFences(body)

	// Convert paired and self-closing shortcodes.
	out := c.convertShortcodes(protected)

	// Rewrite relative Markdown links and image paths.
	out = c.rewriteRelativeLinks(out)

	// Detect any leftover Hugo shortcodes outside code blocks.
	if leftoverRe.MatchString(out) {
		matches := leftoverRe.FindAllString(out, -1)
		for _, m := range matches {
			c.warnings = append(c.warnings, fmt.Sprintf("unconverted shortcode remaining: %s", strings.TrimSpace(m)))
		}
	}

	// Restore fenced code blocks.
	out = restoreCodeFences(out, blocks)

	// Clean up excessive blank lines.
	out = multiBlankRe.ReplaceAllString(strings.TrimSpace(out), "\n\n") + "\n"

	return ConvertResult{
		Body:        out,
		RenderTasks: c.tasks,
		ImageURLs:   dedupeStrings(c.imageURLs),
		Warnings:    c.warnings,
	}
}

type converter struct {
	opts      ConvertOptions
	tasks     []RenderTask
	imageURLs []string
	warnings  []string
	chartIdx  int
	d2Idx     int
	usedName  map[string]int
}

var (
	multiBlankRe = regexp.MustCompile(`\n{3,}`)
	leftoverRe   = regexp.MustCompile(`\{\{[<%][^}]*[>%]\}\}`)
	attrRe       = regexp.MustCompile(`([a-zA-Z0-9_-]+)\s*=\s*(?:"((?:[^"\\]|\\.)*)"|'([^']*)'|([^\s"'>]+))`)
	ariaLabelRe  = regexp.MustCompile(`aria-label="([^"]+)"`)
	slugCleanRe  = regexp.MustCompile(`[^a-z0-9]+`)
)

func parseAttrs(raw string) map[string]string {
	attrs := make(map[string]string)
	matches := attrRe.FindAllStringSubmatch(raw, -1)
	for _, m := range matches {
		key := m[1]
		val := m[2]
		if val == "" && m[3] != "" {
			val = m[3]
		}
		if val == "" && m[4] != "" {
			val = m[4]
		}
		val = strings.ReplaceAll(val, `\"`, `"`)
		attrs[key] = val
	}
	return attrs
}

// protectCodeFences replaces ```...``` and ~~~...~~~ blocks with inert placeholders.
func protectCodeFences(input string) (string, []string) {
	lines := strings.Split(input, "\n")
	var out []string
	var blocks []string

	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	var curBlock []string

	for _, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		if !inFence {
			if len(trimmed) >= 3 && (trimmed[0] == '`' || trimmed[0] == '~') {
				ch := trimmed[0]
				n := 0
				for n < len(trimmed) && trimmed[n] == ch {
					n++
				}
				if n >= 3 {
					inFence = true
					fenceChar = ch
					fenceLen = n
					curBlock = []string{line}
					continue
				}
			}
			out = append(out, line)
		} else {
			curBlock = append(curBlock, line)
			if len(trimmed) >= fenceLen && trimmed[0] == fenceChar {
				n := 0
				for n < len(trimmed) && trimmed[n] == fenceChar {
					n++
				}
				if n >= fenceLen && strings.TrimSpace(trimmed[n:]) == "" {
					placeholder := fmt.Sprintf("@@DEVTO_CODE_BLOCK_%d@@", len(blocks))
					blocks = append(blocks, strings.Join(curBlock, "\n"))
					out = append(out, placeholder)
					inFence = false
					curBlock = nil
				}
			}
		}
	}
	if inFence && len(curBlock) > 0 {
		out = append(out, curBlock...)
	}
	return strings.Join(out, "\n"), blocks
}

func restoreCodeFences(input string, blocks []string) string {
	out := input
	for i, blk := range blocks {
		placeholder := fmt.Sprintf("@@DEVTO_CODE_BLOCK_%d@@", i)
		out = strings.Replace(out, placeholder, blk, 1)
	}
	return out
}

func (c *converter) uniqueFilename(base, ext string) string {
	key := base + ext
	n := c.usedName[key]
	c.usedName[key] = n + 1
	if n == 0 {
		return key
	}
	return fmt.Sprintf("%s-%d%s", base, n+1, ext)
}

func (c *converter) assetPaths(filename, versionHash string) (localPath, publicURL string) {
	localPath = filepath.Join(c.opts.AssetDir, c.opts.Slug, filename)
	publicURL = fmt.Sprintf("%s%s/%s/%s", c.opts.BaseURL, c.opts.AssetURLPath, c.opts.Slug, filename)
	if versionHash != "" {
		publicURL += "?v=" + versionHash
	}
	return localPath, publicURL
}

func shortContentHash(theme string, parts ...[]byte) string {
	h := sha256.New()
	if theme != "" {
		h.Write([]byte(theme))
		h.Write([]byte("|"))
	}
	var total int
	for _, p := range parts {
		total += len(p)
		h.Write(p)
		h.Write([]byte("|"))
	}
	if total == 0 {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))[:8]
}

func (c *converter) convertShortcodes(input string) string {
	out := input

	// 1. Paired container shortcodes first (outer-to-inner or inner-to-outer where needed).
	// Handle tabs/tab first so charts inside tabs are still converted right after.
	out = replacePairedShortcode(out, "tabs", func(attrs map[string]string, inner string) string {
		var sections []string
		replacePairedShortcode(inner, "tab", func(tAttrs map[string]string, tInner string) string {
			name := strings.TrimSpace(tAttrs["name"])
			body := strings.TrimSpace(c.convertShortcodes(tInner))
			if name != "" {
				sections = append(sections, fmt.Sprintf("### %s\n\n%s", name, body))
			} else if body != "" {
				sections = append(sections, body)
			}
			return ""
		})
		return "\n" + strings.Join(sections, "\n\n") + "\n"
	})

	// Handle diagram containers (may wrap figure or image shortcodes).
	out = replacePairedShortcode(out, "diagram", func(attrs map[string]string, inner string) string {
		caption := strings.TrimSpace(attrs["caption"])
		converted := strings.TrimSpace(c.convertShortcodes(inner))
		if caption != "" && !strings.Contains(converted, caption) {
			return fmt.Sprintf("\n%s\n\n*%s*\n", converted, caption)
		}
		return "\n" + converted + "\n"
	})

	// Handle chart shortcodes.
	out = replacePairedShortcode(out, "chart", func(attrs map[string]string, inner string) string {
		return c.handleChart(attrs, inner)
	})

	// Handle d2 shortcodes.
	out = replacePairedShortcode(out, "d2", func(attrs map[string]string, inner string) string {
		return c.handleD2(attrs, inner)
	})

	// Handle bigtext shortcodes.
	out = replacePairedShortcode(out, "bigtext", func(attrs map[string]string, inner string) string {
		text := strings.TrimSpace(inner)
		return fmt.Sprintf("\n### %s\n", text)
	})

	// Handle callout boxes.
	out = replacePairedShortcode(out, "tip-box", func(attrs map[string]string, inner string) string {
		return formatBlockquote("**Tip:** ", inner)
	})
	out = replacePairedShortcode(out, "warning-box", func(attrs map[string]string, inner string) string {
		return formatBlockquote("**Warning:** ", inner)
	})
	out = replacePairedShortcode(out, "disclaimer", func(attrs map[string]string, inner string) string {
		return formatBlockquote("", inner)
	})
	out = replacePairedShortcode(out, "aside", func(attrs map[string]string, inner string) string {
		return formatBlockquote("", inner)
	})

	// Handle details / details-md.
	for _, tag := range []string{"details-md", "details"} {
		out = replacePairedShortcode(out, tag, func(attrs map[string]string, inner string) string {
			summary := strings.TrimSpace(attrs["summary"])
			if summary == "" {
				summary = "Details"
			}
			body := strings.TrimSpace(c.convertShortcodes(inner))
			return fmt.Sprintf("\n<details>\n<summary>%s</summary>\n\n%s\n\n</details>\n", summary, body)
		})
	}

	// Handle unsafe/markdown passthroughs.
	for _, tag := range []string{"unsafe", "markdown"} {
		out = replacePairedShortcode(out, tag, func(attrs map[string]string, inner string) string {
			return strings.TrimSpace(inner)
		})
	}

	// Handle self-closing shortcodes.
	out = replaceSelfClosingShortcode(out, "figure", func(attrs map[string]string) string {
		return c.handleImageLike(attrs)
	})
	out = replaceSelfClosingShortcode(out, "image", func(attrs map[string]string) string {
		return c.handleImageLike(attrs)
	})
	out = replaceSelfClosingShortcode(out, "github-repo", func(attrs map[string]string) string {
		repo := strings.TrimSpace(attrs["repo"])
		desc := strings.TrimSpace(attrs["description"])
		if repo == "" {
			return ""
		}
		url := "https://github.com/" + strings.TrimPrefix(repo, "/")
		if desc != "" {
			return fmt.Sprintf("\n> **[github.com/%s](%s)**: %s\n", repo, url, desc)
		}
		return fmt.Sprintf("\n> **[github.com/%s](%s)**\n", repo, url)
	})
	out = replaceSelfClosingShortcode(out, "github-link", func(attrs map[string]string) string {
		file := strings.TrimSpace(attrs["file"])
		name := strings.TrimSpace(attrs["name"])
		if name == "" {
			name = filepath.Base(file)
		}
		relDir := strings.TrimPrefix(filepath.ToSlash(c.opts.PostDir), "content/")
		url := fmt.Sprintf("%s/blob/main/content/%s/%s", strings.TrimRight(c.opts.GitURL, "/"), strings.Trim(relDir, "/"), strings.TrimPrefix(file, "/"))
		return fmt.Sprintf("[%s](%s)", name, url)
	})

	return out
}

func (c *converter) handleImageLike(attrs map[string]string) string {
	src := strings.TrimSpace(attrs["src"])
	if src == "" {
		return ""
	}
	alt := strings.TrimSpace(attrs["alt"])
	caption := strings.TrimSpace(attrs["caption"])
	attr := strings.TrimSpace(attrs["attr"])
	attrLink := strings.TrimSpace(attrs["attrlink"])

	var imgURL string
	lowerSrc := strings.ToLower(src)

	switch {
	case strings.HasPrefix(lowerSrc, "http://") || strings.HasPrefix(lowerSrc, "https://"):
		imgURL = src
	case strings.HasSuffix(lowerSrc, ".svg"):
		svgPath := filepath.Join(c.opts.PostDir, src)
		svgBytes, _ := os.ReadFile(svgPath)
		if alt == "" {
			alt = readSVGAriaLabelBytes(svgBytes)
		}
		base := strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
		filename := c.uniqueFilename(base, ".png")
		localPath, publicURL := c.assetPaths(filename, shortContentHash(c.opts.Theme, svgBytes))
		c.tasks = append(c.tasks, RenderTask{
			Kind:       RenderSVG,
			SourcePath: svgPath,
			OutputPath: localPath,
			PublicURL:  publicURL,
		})
		imgURL = publicURL
	case strings.HasPrefix(src, "/"):
		imgURL = c.opts.BaseURL + src
	default:
		imgURL = fmt.Sprintf("%s/posts/%s/%s", c.opts.BaseURL, c.opts.Slug, strings.TrimPrefix(src, "./"))
	}

	c.imageURLs = append(c.imageURLs, imgURL)

	if alt == "" {
		alt = stripMarkdownInline(caption)
	}
	if alt == "" {
		alt = strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))
	}

	var b strings.Builder
	fmt.Fprintf(&b, "![%s](%s)", escapeAltText(alt), imgURL)

	// Render caption and optional attribution below the image.
	var capParts []string
	if caption != "" {
		capParts = append(capParts, caption)
	}
	if attr != "" {
		if attrLink != "" {
			capParts = append(capParts, fmt.Sprintf("[%s](%s)", attr, attrLink))
		} else {
			capParts = append(capParts, attr)
		}
	}
	if len(capParts) > 0 {
		fmt.Fprintf(&b, "\n\n*%s*", strings.Join(capParts, " "))
	}
	return b.String()
}

func (c *converter) handleChart(attrs map[string]string, inner string) string {
	c.chartIdx++
	rawJSON := strings.TrimSpace(inner)
	title := extractChartTitle(rawJSON)

	base := fmt.Sprintf("chart-%d", c.chartIdx)
	if title != "" {
		slug := truncateSlug(slugify(title), 40)
		if slug != "" {
			base = fmt.Sprintf("chart-%d-%s", c.chartIdx, slug)
		}
	}
	sortAttr := attrs["sort"]
	if sortAttr == "" {
		sortAttr = "true"
	}

	filename := c.uniqueFilename(base, ".png")
	ver := shortContentHash(c.opts.Theme, []byte(rawJSON), []byte(attrs["unit"]), []byte(sortAttr))
	localPath, publicURL := c.assetPaths(filename, ver)

	c.tasks = append(c.tasks, RenderTask{
		Kind:       RenderChart,
		RawContent: rawJSON,
		ChartUnit:  attrs["unit"],
		ChartSort:  sortAttr,
		OutputPath: localPath,
		PublicURL:  publicURL,
	})
	c.imageURLs = append(c.imageURLs, publicURL)

	alt := title
	if alt == "" {
		alt = fmt.Sprintf("Chart %d", c.chartIdx)
	}
	return fmt.Sprintf("![%s](%s)", escapeAltText(alt), publicURL)
}

func (c *converter) handleD2(attrs map[string]string, inner string) string {
	c.d2Idx++
	rawD2 := strings.TrimSpace(inner)
	filename := c.uniqueFilename(fmt.Sprintf("diagram-%d", c.d2Idx), ".png")
	localPath, publicURL := c.assetPaths(filename, shortContentHash(c.opts.Theme, []byte(rawD2)))

	c.tasks = append(c.tasks, RenderTask{
		Kind:       RenderD2,
		RawContent: rawD2,
		OutputPath: localPath,
		PublicURL:  publicURL,
	})
	c.imageURLs = append(c.imageURLs, publicURL)

	alt := strings.TrimSpace(attrs["alt"])
	if alt == "" {
		alt = fmt.Sprintf("Diagram %d", c.d2Idx)
	}
	return fmt.Sprintf("![%s](%s)", escapeAltText(alt), publicURL)
}

var (
	mdLinkRe = regexp.MustCompile(`(!?)\[([^\]]*)\]\(([^)\s]+)([^)]*)\)`)
)

func (c *converter) rewriteRelativeLinks(input string) string {
	return mdLinkRe.ReplaceAllStringFunc(input, func(match string) string {
		parts := mdLinkRe.FindStringSubmatch(match)
		if len(parts) != 5 {
			return match
		}
		bang, text, target, rest := parts[1], parts[2], parts[3], parts[4]
		lower := strings.ToLower(target)

		if strings.HasPrefix(lower, "http://") ||
			strings.HasPrefix(lower, "https://") ||
			strings.HasPrefix(lower, "mailto:") ||
			strings.HasPrefix(target, "#") {
			if bang == "!" {
				c.imageURLs = append(c.imageURLs, target)
			}
			return match
		}

		var resolved string
		if strings.HasPrefix(target, "/") {
			resolved = c.opts.BaseURL + target
		} else {
			resolved = fmt.Sprintf("%s/posts/%s/%s", c.opts.BaseURL, c.opts.Slug, strings.TrimPrefix(target, "./"))
		}
		if bang == "!" {
			c.imageURLs = append(c.imageURLs, resolved)
		}
		return fmt.Sprintf("%s[%s](%s%s)", bang, text, resolved, rest)
	})
}

// replacePairedShortcode replaces {{< name attrs >}}...{{< /name >}} (and {{% ... %}} variants).
func replacePairedShortcode(input, name string, fn func(attrs map[string]string, inner string) string) string {
	openPattern := regexp.MustCompile(`\{\{[<%]\s*` + regexp.QuoteMeta(name) + `(\s+[^}]*?)?\s*[>%]\}\}`)
	closePattern := regexp.MustCompile(`\{\{[<%]\s*/\s*` + regexp.QuoteMeta(name) + `\s*[>%]\}\}`)

	var out bytes.Buffer
	pos := 0
	for {
		openLoc := openPattern.FindStringSubmatchIndex(input[pos:])
		if openLoc == nil {
			out.WriteString(input[pos:])
			break
		}
		absOpenStart := pos + openLoc[0]
		absOpenEnd := pos + openLoc[1]
		attrStr := ""
		if openLoc[2] != -1 && openLoc[3] != -1 {
			attrStr = input[pos+openLoc[2] : pos+openLoc[3]]
		}

		// Find matching close tag accounting for nested same-name tags.
		depth := 1
		scan := absOpenEnd
		closeStart, closeEnd := -1, -1
		for depth > 0 {
			nextOpen := openPattern.FindStringIndex(input[scan:])
			nextClose := closePattern.FindStringIndex(input[scan:])
			if nextClose == nil {
				break
			}
			if nextOpen != nil && nextOpen[0] < nextClose[0] {
				depth++
				scan += nextOpen[1]
			} else {
				depth--
				if depth == 0 {
					closeStart = scan + nextClose[0]
					closeEnd = scan + nextClose[1]
				}
				scan += nextClose[1]
			}
		}

		if closeStart == -1 {
			// Unclosed tag, emit verbatim and move past open tag.
			out.WriteString(input[pos:absOpenEnd])
			pos = absOpenEnd
			continue
		}

		out.WriteString(input[pos:absOpenStart])
		inner := input[absOpenEnd:closeStart]
		out.WriteString(fn(parseAttrs(attrStr), inner))
		pos = closeEnd
	}
	return out.String()
}

func replaceSelfClosingShortcode(input, name string, fn func(attrs map[string]string) string) string {
	pattern := regexp.MustCompile(`\{\{[<%]\s*` + regexp.QuoteMeta(name) + `(\s+[^}]*?)?\s*/?[>%]\}\}`)
	return pattern.ReplaceAllStringFunc(input, func(match string) string {
		sub := pattern.FindStringSubmatch(match)
		attrStr := ""
		if len(sub) > 1 {
			attrStr = sub[1]
		}
		return fn(parseAttrs(attrStr))
	})
}

func formatBlockquote(prefix, inner string) string {
	lines := strings.Split(strings.TrimSpace(inner), "\n")
	var out []string
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if i == 0 && prefix != "" {
			out = append(out, "> "+prefix+trimmed)
		} else if trimmed == "" {
			out = append(out, ">")
		} else {
			out = append(out, "> "+trimmed)
		}
	}
	return "\n" + strings.Join(out, "\n") + "\n"
}

func readSVGAriaLabelBytes(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	if m := ariaLabelRe.FindSubmatch(data); len(m) > 1 {
		return string(m[1])
	}
	return ""
}

func extractChartTitle(rawJSON string) string {
	var cfg struct {
		Options struct {
			Plugins struct {
				Title struct {
					Text any `json:"text"`
				} `json:"title"`
			} `json:"plugins"`
		} `json:"options"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &cfg); err != nil {
		return ""
	}
	switch v := cfg.Options.Plugins.Title.Text.(type) {
	case string:
		return strings.TrimSpace(v)
	case []any:
		var parts []string
		for _, p := range v {
			if s, ok := p.(string); ok {
				parts = append(parts, s)
			}
		}
		return strings.TrimSpace(strings.Join(parts, " "))
	}
	return ""
}

func slugify(s string) string {
	s = strings.ToLower(s)
	s = slugCleanRe.ReplaceAllString(s, "-")
	return strings.Trim(s, "-")
}

func truncateSlug(slug string, maxLen int) string {
	if len(slug) <= maxLen {
		return slug
	}
	cut := slug[:maxLen]
	if idx := strings.LastIndex(cut, "-"); idx > 0 {
		cut = cut[:idx]
	}
	return strings.TrimRight(cut, "-")
}

func escapeAltText(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "[", "(")
	s = strings.ReplaceAll(s, "]", ")")
	return strings.TrimSpace(s)
}

func stripMarkdownInline(s string) string {
	s = strings.ReplaceAll(s, "`", "")
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "*", "")
	return strings.TrimSpace(s)
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	var out []string
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
