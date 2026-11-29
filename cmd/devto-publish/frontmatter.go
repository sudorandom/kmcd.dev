package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Frontmatter holds the Hugo YAML frontmatter fields relevant to dev.to publishing.
type Frontmatter struct {
	Title          string
	Description    string
	Slug           string
	Cover          string
	CanonicalURL   string
	Date           string
	Series         string
	Tags           []string
	DevtoTags      []string
	Draft          bool
	DevtoSkip      *bool
	DevtoID        int
	DevtoPublished *bool
}

// FrontmatterUpdates describes fields to update surgically in YAML frontmatter.
type FrontmatterUpdates struct {
	DevtoID        *int
	DevtoPublished *bool
	DevtoSkip      *bool
}

// SplitDocument splits a Hugo markdown file into raw frontmatter (between --- delimiters) and body.
func SplitDocument(raw string) (fmRaw string, body string, err error) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return "", "", fmt.Errorf("document does not start with YAML frontmatter delimiter '---'")
	}
	rest := normalized[4:]
	idx := strings.Index(rest, "\n---\n")
	if idx == -1 {
		if strings.HasSuffix(rest, "\n---") {
			return rest[:len(rest)-4], "", nil
		}
		return "", "", fmt.Errorf("closing YAML frontmatter delimiter '---' not found")
	}
	return rest[:idx], strings.TrimLeft(rest[idx+5:], "\n"), nil
}

// ParseFrontmatter parses Hugo YAML frontmatter without requiring third-party YAML packages.
func ParseFrontmatter(fmRaw string, postPath string) (Frontmatter, error) {
	var fm Frontmatter
	lines := strings.Split(fmRaw, "\n")

	var currentListKey string
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Handle multiline YAML list items ("  - value")
		if currentListKey != "" && strings.HasPrefix(line, "- ") {
			val := unquoteYAML(strings.TrimSpace(line[2:]))
			switch currentListKey {
			case "tags":
				fm.Tags = append(fm.Tags, val)
			case "devtoTags", "devto_tags":
				fm.DevtoTags = append(fm.DevtoTags, val)
			case "series":
				if fm.Series == "" {
					fm.Series = val
				}
			}
			continue
		}
		currentListKey = ""

		colonIdx := strings.Index(line, ":")
		if colonIdx == -1 {
			continue
		}
		key := strings.TrimSpace(line[:colonIdx])
		val := strings.TrimSpace(line[colonIdx+1:])

		if val == "" {
			// Potentially starts a multiline list
			if key == "tags" || key == "devtoTags" || key == "devto_tags" || key == "series" {
				currentListKey = key
			}
			continue
		}

		switch key {
		case "title":
			fm.Title = unquoteYAML(val)
		case "description":
			fm.Description = unquoteYAML(val)
		case "slug":
			fm.Slug = unquoteYAML(val)
		case "cover":
			fm.Cover = unquoteYAML(val)
		case "canonical_url":
			fm.CanonicalURL = unquoteYAML(val)
		case "date":
			fm.Date = unquoteYAML(val)
		case "series":
			if strings.HasPrefix(val, "[") {
				items := parseInlineList(val)
				if len(items) > 0 {
					fm.Series = items[0]
				}
			} else {
				fm.Series = unquoteYAML(val)
			}
		case "tags":
			fm.Tags = parseInlineList(val)
		case "devtoTags", "devto_tags":
			fm.DevtoTags = parseInlineList(val)
		case "draft":
			b := strings.EqualFold(unquoteYAML(val), "true")
			fm.Draft = b
		case "devtoSkip":
			b := strings.EqualFold(unquoteYAML(val), "true")
			fm.DevtoSkip = &b
		case "devtoPublished":
			b := strings.EqualFold(unquoteYAML(val), "true")
			fm.DevtoPublished = &b
		case "devtoId":
			if id, err := strconv.Atoi(unquoteYAML(val)); err == nil {
				fm.DevtoID = id
			}
		}
	}

	if fm.Slug == "" && postPath != "" {
		dir := filepath.Dir(postPath)
		fm.Slug = filepath.Base(dir)
	}
	if fm.Title == "" {
		return fm, fmt.Errorf("frontmatter missing required 'title'")
	}
	return fm, nil
}

func unquoteYAML(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		if s[0] == '"' {
			if unq, err := strconv.Unquote(s); err == nil {
				return unq
			}
		}
		return s[1 : len(s)-1]
	}
	// Strip trailing inline comment for unquoted scalars
	if idx := strings.Index(s, " #"); idx != -1 {
		s = strings.TrimSpace(s[:idx])
	}
	return s
}

func parseInlineList(s string) []string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "[") || !strings.HasSuffix(s, "]") {
		if v := unquoteYAML(s); v != "" {
			return []string{v}
		}
		return nil
	}
	inner := strings.TrimSpace(s[1 : len(s)-1])
	if inner == "" {
		return nil
	}

	var items []string
	var cur strings.Builder
	inQuote := byte(0)
	escaped := false
	for i := 0; i < len(inner); i++ {
		ch := inner[i]
		if escaped {
			cur.WriteByte(ch)
			escaped = false
			continue
		}
		if ch == '\\' && inQuote == '"' {
			cur.WriteByte(ch)
			escaped = true
			continue
		}
		if inQuote != 0 {
			cur.WriteByte(ch)
			if ch == inQuote {
				inQuote = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			inQuote = ch
			cur.WriteByte(ch)
			continue
		}
		if ch == ',' {
			if v := unquoteYAML(cur.String()); v != "" {
				items = append(items, v)
			}
			cur.Reset()
			continue
		}
		cur.WriteByte(ch)
	}
	if v := unquoteYAML(cur.String()); v != "" {
		items = append(items, v)
	}
	return items
}

var nonAlnumRe = regexp.MustCompile(`[^a-z0-9]+`)

// NormalizeDevtoTags produces up to 4 valid dev.to tags (lowercase alphanumeric, max 30 chars).
func NormalizeDevtoTags(fm Frontmatter) []string {
	source := fm.Tags
	if len(fm.DevtoTags) > 0 {
		source = fm.DevtoTags
	}

	aliases := map[string]string{
		"c++":        "cpp",
		"c#":         "csharp",
		"golang":     "go",
		"type-script": "typescript",
	}

	seen := make(map[string]bool)
	var out []string
	for _, raw := range source {
		t := strings.ToLower(strings.TrimSpace(raw))
		if mapped, ok := aliases[t]; ok {
			t = mapped
		}
		t = nonAlnumRe.ReplaceAllString(t, "")
		if len(t) > 30 {
			t = t[:30]
		}
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
		if len(out) == 4 {
			break
		}
	}
	return out
}

// UpdateFrontmatter surgically updates devtoId, devtoPublished, and devtoSkip in a document
// while preserving existing YAML formatting and comments.
func UpdateFrontmatter(raw string, updates FrontmatterUpdates) (string, error) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return "", fmt.Errorf("document does not start with YAML frontmatter delimiter '---'")
	}
	rest := normalized[4:]
	idx := strings.Index(rest, "\n---\n")
	hasTrailingBody := true
	if idx == -1 {
		if strings.HasSuffix(rest, "\n---") {
			idx = len(rest) - 4
			hasTrailingBody = false
		} else {
			return "", fmt.Errorf("closing YAML frontmatter delimiter '---' not found")
		}
	}

	fmRaw := rest[:idx]
	tail := rest[idx:]
	if !hasTrailingBody {
		tail = "\n---"
	}

	lines := strings.Split(fmRaw, "\n")

	setField := func(key, value string) {
		prefix := key + ":"
		for i, line := range lines {
			trimmed := strings.TrimLeft(line, " \t")
			if strings.HasPrefix(trimmed, prefix) {
				lines[i] = fmt.Sprintf("%s: %s", key, value)
				return
			}
		}
		// Insert before canonical_url if present, otherwise append
		insertAt := len(lines)
		for i, line := range lines {
			if strings.HasPrefix(strings.TrimLeft(line, " \t"), "canonical_url:") {
				insertAt = i
				break
			}
		}
		newLine := fmt.Sprintf("%s: %s", key, value)
		lines = append(lines[:insertAt], append([]string{newLine}, lines[insertAt:]...)...)
	}

	if updates.DevtoID != nil {
		setField("devtoId", strconv.Itoa(*updates.DevtoID))
	}
	if updates.DevtoPublished != nil {
		setField("devtoPublished", strconv.FormatBool(*updates.DevtoPublished))
	}
	if updates.DevtoSkip != nil {
		setField("devtoSkip", strconv.FormatBool(*updates.DevtoSkip))
	}

	return "---\n" + strings.Join(lines, "\n") + tail, nil
}
