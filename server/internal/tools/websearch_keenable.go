package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const (
	keenableSearchBaseURL  = "https://api.keenable.ai"
	keenableSearchAppTitle = "ZimaOS-Blue"
	keenableSnippetMaxLen  = 1000
)

// searchKeenable queries Keenable's REST search API. Without a provider-specific
// API key it uses the free keyless endpoint (/v1/search/public), which Keenable
// asks clients to label with the application name. Only the Keenable-specific
// key and base URL apply, so selecting Keenable never forwards a key or
// self-hosted URL configured for another provider.
func (w *WebSearchTool) searchKeenable(ctx context.Context, query string, maxResults int, _ string) (*WebSearchResponse, error) {
	setting := w.providerSetting("keenable")
	base := strings.TrimRight(strings.TrimSpace(setting.BaseURL), "/")
	if base == "" {
		base = keenableSearchBaseURL
	}
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("invalid Keenable base_url")
	}
	apiKey := strings.TrimSpace(setting.APIKey)
	path := "/v1/search/public"
	if apiKey != "" {
		path = "/v1/search"
	}
	if maxResults <= 0 {
		maxResults = 10
	}
	if maxResults > 50 {
		maxResults = 50
	}
	body := map[string]interface{}{
		"query":              query,
		"max_results":        maxResults,
		"disable_cards":      true, // results are stored and shown; short-lived card URLs would go stale
		"snippet_max_length": keenableSnippetMaxLen,
	}
	if w.config.SafeSearch {
		body["moderation"] = "moderate"
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request body: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if apiKey != "" {
		req.Header.Set("X-API-Key", apiKey)
	} else {
		req.Header.Set("X-Keenable-Title", keenableSearchAppTitle)
	}
	resp, err := w.httpClient.Do(req)
	if err != nil {
		return nil, wrapWebSearchTransportError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, newWebSearchHTTPStatusError(resp.StatusCode, readWebSearchErrorBody(resp.Body))
	}
	var decoded struct {
		Results *[]struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Snippet string `json:"snippet"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil || decoded.Results == nil {
		return nil, errors.New("invalid Keenable search response")
	}
	results := make([]WebSearchResult, 0, len(*decoded.Results))
	for _, r := range *decoded.Results {
		ru, err := url.Parse(r.URL)
		if err != nil || ru.Host == "" || ru.User != nil || (ru.Scheme != "https" && ru.Scheme != "http") {
			continue
		}
		results = append(results, WebSearchResult{Title: r.Title, URL: r.URL, Description: strings.TrimSpace(r.Snippet), Source: "keenable"})
		if len(results) >= maxResults {
			break
		}
	}
	return &WebSearchResponse{Query: query, Results: results, TotalCount: len(results), Provider: "keenable"}, nil
}
