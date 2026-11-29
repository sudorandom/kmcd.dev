package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const defaultForemAPI = "https://dev.to/api"

// ForemArticleRequest is the request payload for POST/PUT /api/articles.
type ForemArticleRequest struct {
	Article ForemArticlePayload `json:"article"`
}

// ForemArticlePayload matches Forem API v1 article fields.
type ForemArticlePayload struct {
	Title        string   `json:"title"`
	BodyMarkdown string   `json:"body_markdown"`
	Published    bool     `json:"published"`
	Description  string   `json:"description,omitempty"`
	CanonicalURL string   `json:"canonical_url,omitempty"`
	Tags         []string `json:"tags,omitempty"`
	MainImage    string   `json:"main_image,omitempty"`
	Series       string   `json:"series,omitempty"`
}

// ForemArticleResponse captures key fields returned by Forem API.
type ForemArticleResponse struct {
	ID        int    `json:"id"`
	Title     string `json:"title"`
	URL       string `json:"url"`
	Slug      string `json:"slug"`
	Published bool   `json:"published"`
}

// ForemClient talks to the dev.to Forem REST API.
type ForemClient struct {
	APIKey  string
	BaseURL string
	HTTP    *http.Client
}

func newForemClient(apiKey string) *ForemClient {
	return &ForemClient{
		APIKey:  apiKey,
		BaseURL: defaultForemAPI,
		HTTP:    &http.Client{Timeout: 30 * time.Second},
	}
}

// UpsertArticle creates a new article (id == 0) or updates an existing article (id > 0).
func (c *ForemClient) UpsertArticle(existingID int, payload ForemArticlePayload) (ForemArticleResponse, error) {
	if c.APIKey == "" {
		return ForemArticleResponse{}, fmt.Errorf("DEVTO_API_KEY is not set")
	}

	base := strings.TrimRight(c.BaseURL, "/")
	method := http.MethodPost
	endpoint := base + "/articles"
	if existingID > 0 {
		method = http.MethodPut
		endpoint = fmt.Sprintf("%s/articles/%d", base, existingID)
	}

	bodyBytes, err := json.Marshal(ForemArticleRequest{Article: payload})
	if err != nil {
		return ForemArticleResponse{}, fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequest(method, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return ForemArticleResponse{}, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("api-key", c.APIKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/vnd.forem.api-v1+json")
	req.Header.Set("User-Agent", "kmcd-dev-publisher")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return ForemArticleResponse{}, fmt.Errorf("%s %s: %w", method, endpoint, err)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return ForemArticleResponse{}, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ForemArticleResponse{}, fmt.Errorf("dev.to API %s %s returned %d: %s", method, endpoint, resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var out ForemArticleResponse
	if err := json.Unmarshal(respBytes, &out); err != nil {
		return ForemArticleResponse{}, fmt.Errorf("decode response: %w", err)
	}
	return out, nil
}

// CheckImageURLs verifies every referenced image URL is live (HTTP 200) before dev.to ingests it.
func CheckImageURLs(urls []string) []string {
	client := &http.Client{Timeout: 10 * time.Second}
	var broken []string
	for _, u := range dedupeStrings(urls) {
		resp, err := client.Head(u)
		if err == nil && resp.StatusCode == http.StatusMethodNotAllowed {
			_ = resp.Body.Close()
			resp, err = client.Get(u)
		}
		if err != nil {
			broken = append(broken, fmt.Sprintf("%s (error: %v)", u, err))
			continue
		}
		_ = resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			broken = append(broken, fmt.Sprintf("%s (HTTP %d)", u, resp.StatusCode))
		}
	}
	return broken
}
