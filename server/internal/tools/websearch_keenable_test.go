package tools

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

type keenableSeen struct {
	path, title, key, auth string
	body                   map[string]interface{}
}

func keenableTool(t *testing.T, cfg WebSearchConfig, status int, reply string, seen *keenableSeen) *WebSearchTool {
	t.Helper()
	server := newTCP4Server(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen.path = r.URL.Path
		seen.title = r.Header.Get("X-Keenable-Title")
		seen.key = r.Header.Get("X-API-Key")
		seen.auth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&seen.body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(server.Close)
	u, _ := url.Parse(server.URL)
	cfg.Timeout = 5 * time.Second
	cfg.CacheTTL = -1
	tool := NewWebSearchTool(cfg)
	tool.httpClient = &http.Client{Transport: rewriteHostTransport{host: u.Host, scheme: u.Scheme}}
	return tool
}

const keenableReply = `{"query":"q","mode":"pro","results":[
 {"title":"One","url":"https://example.com/1","snippet":" First snippet ","description":""},
 {"title":"Bad","url":"javascript:alert(1)","snippet":"x"},
 {"title":"Two","url":"https://example.com/2","snippet":"Second snippet"}]}`

func TestWebSearchTool_KeenableKeyless(t *testing.T) {
	var seen keenableSeen
	tool := keenableTool(t, WebSearchConfig{Provider: "keenable", MaxResults: 5, APIKey: "generic-key-for-another-provider"}, 200, keenableReply, &seen)
	resp, err := tool.searchKeenable(context.Background(), "test query", 5, "")
	if err != nil {
		t.Fatal(err)
	}
	if seen.path != "/v1/search/public" || seen.title != "ZimaOS-Blue" || seen.key != "" || seen.auth != "" {
		t.Fatalf("keyless request must use the public endpoint with the app title and no credentials: %+v", seen)
	}
	if seen.body["query"] != "test query" || seen.body["disable_cards"] != true || seen.body["max_results"] != float64(5) {
		t.Fatalf("unexpected body: %v", seen.body)
	}
	if _, ok := seen.body["moderation"]; ok {
		t.Fatalf("moderation must not be set when safe search is off: %v", seen.body)
	}
	if resp.Provider != "keenable" || resp.TotalCount != 2 || len(resp.Results) != 2 {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if resp.Results[0].Title != "One" || resp.Results[0].Description != "First snippet" || resp.Results[0].Source != "keenable" {
		t.Fatalf("unexpected first result: %+v", resp.Results[0])
	}
	if resp.Results[1].URL != "https://example.com/2" {
		t.Fatalf("non-http URL should be dropped: %+v", resp.Results)
	}
}

func TestWebSearchTool_KeenableKeyedAndSafeSearch(t *testing.T) {
	var seen keenableSeen
	tool := keenableTool(t, WebSearchConfig{
		Provider: "keenable", SafeSearch: true, APIKey: "generic-key",
		ProviderSettings: map[string]WebSearchProviderSetting{"keenable": {APIKey: " kn-key "}},
	}, 200, keenableReply, &seen)
	if _, err := tool.searchKeenable(context.Background(), "q", 100, ""); err != nil {
		t.Fatal(err)
	}
	if seen.path != "/v1/search" || seen.key != "kn-key" || seen.title != "" {
		t.Fatalf("keyed request must use /v1/search with only the Keenable key: %+v", seen)
	}
	if seen.body["moderation"] != "moderate" || seen.body["max_results"] != float64(50) {
		t.Fatalf("safe search should map to moderation and max_results is capped at 50: %v", seen.body)
	}
}

func TestWebSearchTool_KeenableThroughExecute(t *testing.T) {
	var seen keenableSeen
	tool := keenableTool(t, WebSearchConfig{Provider: "keenable", Providers: []string{"keenable"}, MaxResults: 5}, 200, keenableReply, &seen)
	out, err := tool.Execute(context.Background(), map[string]interface{}{"query": "test", "format": "json"})
	if err != nil {
		t.Fatal(err)
	}
	var resp WebSearchResponse
	if err := json.Unmarshal([]byte(out.(string)), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Provider != "keenable" || len(resp.Results) != 2 {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestWebSearchTool_KeenableErrors(t *testing.T) {
	var seen keenableSeen
	tool := keenableTool(t, WebSearchConfig{Provider: "keenable"}, 429, `{"error":"rate limited"}`, &seen)
	if _, err := tool.searchKeenable(context.Background(), "q", 5, ""); err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("expected a 429 error, got %v", err)
	}
	tool = keenableTool(t, WebSearchConfig{Provider: "keenable"}, 200, `{"nope":true}`, &seen)
	if _, err := tool.searchKeenable(context.Background(), "q", 5, ""); err == nil {
		t.Fatal("expected an error for a response without results")
	}
	bad := NewWebSearchTool(WebSearchConfig{ProviderSettings: map[string]WebSearchProviderSetting{"keenable": {BaseURL: "ftp://example.com"}}})
	if _, err := bad.searchKeenable(context.Background(), "q", 5, ""); err == nil {
		t.Fatal("expected an error for an invalid base_url")
	}
}

func TestWebSearchTool_KeenableOptIn(t *testing.T) {
	if strings.Contains(strings.Join(defaultWebSearchProviders, ","), "keenable") {
		t.Fatal("keenable must not be a default provider")
	}
	disabled := false
	var seen keenableSeen
	tool := keenableTool(t, WebSearchConfig{Provider: "keenable", ProviderSettings: map[string]WebSearchProviderSetting{"keenable": {Enabled: &disabled}}}, 200, keenableReply, &seen)
	if _, err := tool.Execute(context.Background(), map[string]interface{}{"query": "q"}); err == nil {
		t.Fatal("a disabled provider must fail")
	}
	if seen.path != "" {
		t.Fatalf("a disabled provider made a request: %+v", seen)
	}
}
