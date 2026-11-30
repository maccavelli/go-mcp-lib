package consumers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/maccavelli/go-mcp-lib/mcp"
	p "github.com/maccavelli/go-mcp-lib/protocol"
)

// The duckduckgo fixture mirrors mcp-server-duckduckgo's search and fetch
// tools: explicit input schemas (jsonschema.For plus enum, minimum, maximum,
// default and minLength mutations), a Title, read-only and open-world
// annotations, JSON text plus structuredContent results, and isError for
// handler and engine failures. Production serves it over stdio only.

type duckInput struct {
	Query        string `json:"query"`
	MaxResults   int    `json:"max_results,omitempty"`
	Format       string `json:"format,omitempty"`
	FetchContent bool   `json:"fetch_content,omitempty"`
}

type duckResult struct {
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description,omitempty"`
}

type duckMetadata struct {
	Query      string `json:"query"`
	TotalCount int    `json:"total_count"`
	SearchType string `json:"search_type"`
	Endpoint   string `json:"endpoint,omitempty"`
}

type duckResponse struct {
	Summary   string `json:"summary"`
	ResultsMD string `json:"results_md,omitempty"`
	Data      struct {
		Type     string        `json:"type"`
		Metadata *duckMetadata `json:"metadata"`
		Results  []duckResult  `json:"results"`
	} `json:"data"`
}

type duckFetchInput struct {
	URL string `json:"url"`
}

// duckSearchSchema is the schema duckduckgo's SearchInputSchema produces.
func duckSearchSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []any{"query"},
		"properties": map[string]any{
			"query":         map[string]any{"type": "string", "description": "The primary search query string to execute", "minLength": 1},
			"max_results":   map[string]any{"type": "integer", "description": "The maximum number of search results to return. Default is 5.", "minimum": 1, "maximum": 50, "default": 5},
			"format":        map[string]any{"type": "string", "description": "Output format: 'hybrid', 'json', or 'markdown'.", "enum": []any{"hybrid", "json", "markdown"}},
			"fetch_content": map[string]any{"type": "boolean", "description": "When true, fetches the full page content for each result URL."},
		},
	}
}

func duckFetchSchema() map[string]any {
	return map[string]any{
		"type":                 "object",
		"additionalProperties": false,
		"required":             []any{"url"},
		"properties": map[string]any{
			"url": map[string]any{"type": "string", "description": "The URL to fetch content from", "minLength": 1},
		},
	}
}

func openWorld() *p.ToolAnnotations {
	open := true
	return &p.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &open}
}

// duckSearch is the engine stand-in: deterministic results, and an engine
// failure for the query "fail".
func duckSearch(kind, query string, limit int) ([]duckResult, error) {
	if query == "fail" {
		return nil, fmt.Errorf("all %s search engines failed for %q", kind, query)
	}
	results := make([]duckResult, 0, limit)
	for index := range limit {
		results = append(results, duckResult{Title: fmt.Sprintf("%s result %d for %s", kind, index+1, query),
			URL: fmt.Sprintf("https://example.invalid/%s/%d", kind, index+1), Description: "snippet"})
	}
	return results, nil
}

func addDuckSearch(server *mcp.Server, kind, title string) error {
	return mcp.AddTool(server, &mcp.ToolRegistration{Name: "search_" + kind, Title: title,
		Description: "[DIRECTIVE] " + kind + " search; max_results is 1-50 (default 5).",
		InputSchema: duckSearchSchema(), Annotations: openWorld()},
		func(_ context.Context, _ *mcp.ToolRequest, input duckInput) (*p.CallToolResult, any, error) {
			input.Query = strings.TrimSpace(input.Query)
			if input.Query == "" {
				return mcp.ErrorResult("query must not be empty"), nil, nil
			}
			if input.MaxResults <= 0 {
				input.MaxResults = 5
			}
			if input.Format == "" {
				input.Format = "json"
			}
			results, err := duckSearch(kind, input.Query, input.MaxResults)
			if err != nil {
				return mcp.ErrorResult(err.Error()), nil, nil
			}
			var response duckResponse
			response.Summary = fmt.Sprintf("Found %d %s results for '%s'", len(results), kind, input.Query)
			response.Data.Type = kind
			response.Data.Metadata = &duckMetadata{Query: input.Query, TotalCount: len(results), SearchType: kind}
			if kind == "news" {
				response.Data.Metadata.Endpoint = "DuckDuckGo"
			}
			response.Data.Results = results
			switch input.Format {
			case "markdown":
				return mcp.TextResult("# " + response.Summary), nil, nil
			case "hybrid":
				// The library adds the serialized JSON text block itself.
				response.ResultsMD = "# " + response.Summary
				return nil, response, nil
			}
			result, err := mcp.JSONResult(response)
			return result, nil, err
		})
}

func newDuckServer() (*mcp.Server, error) {
	server, err := mcp.NewServer(&mcp.ServerOptions{Implementation: &p.Implementation{Name: "duckduckgo", Version: "1"}})
	if err != nil {
		return nil, err
	}
	if err := addDuckSearch(server, "web", "Search web"); err != nil {
		return nil, err
	}
	if err := addDuckSearch(server, "news", "Search news"); err != nil {
		return nil, err
	}
	err = mcp.AddTool(server, &mcp.ToolRegistration{Name: "fetch_url", Title: "Fetch URL",
		Description: "[DIRECTIVE] Fetches readable text from an http or https URL.",
		InputSchema: duckFetchSchema(), Annotations: openWorld()},
		func(_ context.Context, _ *mcp.ToolRequest, input duckFetchInput) (*p.CallToolResult, any, error) {
			parsed, err := url.Parse(strings.TrimSpace(input.URL))
			if err != nil {
				return mcp.ErrorResult("invalid url: " + err.Error()), nil, nil
			}
			if parsed.Scheme != "http" && parsed.Scheme != "https" {
				return mcp.ErrorResult(fmt.Sprintf("url scheme %q is not supported; use http or https", parsed.Scheme)), nil, nil
			}
			if parsed.Host == "" {
				return mcp.ErrorResult("url has no host"), nil, nil
			}
			return mcp.TextResult(fmt.Sprintf("# Example\n\nSource: %s\n\nbody", parsed)), nil, nil
		})
	return server, err
}

func TestConsumerDuckDuckGo(t *testing.T) {
	for _, kind := range transports {
		t.Run(kind, func(t *testing.T) {
			ctx := deadline(t)
			session := open(t, kind, "duckduckgo", nil)

			t.Run("listing", func(t *testing.T) {
				listed := tools(t, ctx, session)
				for name, want := range map[string]struct {
					title  string
					schema map[string]any
				}{"search_web": {"Search web", duckSearchSchema()}, "search_news": {"Search news", duckSearchSchema()}, "fetch_url": {"Fetch URL", duckFetchSchema()}} {
					tool, ok := listed[name]
					if !ok {
						t.Errorf("FAIL %s not listed: %v", name, listed)
						continue
					}
					if tool.Title != want.title || tool.Description == "" {
						t.Errorf("FAIL %s title %q description %q", name, tool.Title, tool.Description)
					}
					if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint || tool.Annotations.OpenWorldHint == nil || !*tool.Annotations.OpenWorldHint {
						t.Errorf("FAIL %s annotations %+v, want readOnly and openWorld", name, tool.Annotations)
					}
					expected, err := json.Marshal(want.schema)
					if err != nil {
						t.Fatal(err)
					}
					if got := wire(t, tool.InputSchema); !sameJSON(t, got, expected) {
						t.Errorf("FAIL %s inputSchema not as registered:\n got %s\nwant %s", name, got, expected)
					}
				}
				if len(listed) != 3 {
					t.Errorf("FAIL tools %v, want three", listed)
				}
			})

			t.Run("search", func(t *testing.T) {
				for _, format := range []string{"json", "hybrid"} {
					result := call(t, ctx, session, "search_web", map[string]any{"query": "golang", "max_results": 3, "format": format})
					if isError(result) {
						t.Fatalf("FAIL %s search failed: %s", format, texts(result))
					}
					raw := structured(t, result)
					if text := texts(result); !sameJSON(t, []byte(text), raw) {
						t.Errorf("FAIL %s text block is not the structured JSON:\n text %s\n json %s", format, text, raw)
					}
					var response duckResponse
					if err := json.Unmarshal(raw, &response); err != nil || len(response.Data.Results) != 3 || response.Data.Type != "web" {
						t.Errorf("FAIL %s structured response %s: %v", format, raw, err)
					}
					if (format == "hybrid") != (response.ResultsMD != "") {
						t.Errorf("FAIL %s results_md %q", format, response.ResultsMD)
					}
				}
				news := call(t, ctx, session, "search_news", map[string]any{"query": "mcp"})
				var response duckResponse
				if err := json.Unmarshal(structured(t, news), &response); err != nil || len(response.Data.Results) != 5 || response.Data.Metadata == nil || response.Data.Metadata.Endpoint != "DuckDuckGo" {
					t.Errorf("FAIL news default search %s: %v", wire(t, news), err)
				}
				markdown := call(t, ctx, session, "search_web", map[string]any{"query": "golang", "format": "markdown"})
				if isError(markdown) || !strings.HasPrefix(texts(markdown), "# Found 5 web results") || markdown.StructuredContent.IsPresent() {
					t.Errorf("FAIL markdown result %s", wire(t, markdown))
				}
			})

			t.Run("constraints", func(t *testing.T) {
				for _, check := range []struct {
					arguments map[string]any
					keyword   string
				}{
					{map[string]any{"query": "x", "max_results": 0}, "minimum"},
					{map[string]any{"query": "x", "max_results": 51}, "maximum"},
					{map[string]any{"query": "x", "format": "xml"}, "enum"},
					{map[string]any{"query": ""}, "minLength"},
					{map[string]any{"query": "x", "region": "us"}, "additionalProperties"},
					{map[string]any{"max_results": 2}, "required"},
					{map[string]any{"query": 7}, "type"},
				} {
					result := call(t, ctx, session, "search_web", check.arguments)
					if !isError(result) || !strings.Contains(texts(result), check.keyword) {
						t.Errorf("FAIL %v: want isError naming %s, got %s", check.arguments, check.keyword, wire(t, result))
					}
					if result.StructuredContent.IsPresent() {
						t.Errorf("FAIL %v: rejected input carries structuredContent", check.arguments)
					}
				}
				// Whitespace passes minLength; the handler's own check answers.
				blank := call(t, ctx, session, "search_web", map[string]any{"query": "   "})
				if !isError(blank) || !strings.Contains(texts(blank), "query must not be empty") {
					t.Errorf("FAIL blank query: %s", wire(t, blank))
				}
			})

			t.Run("engine-error", func(t *testing.T) {
				result := call(t, ctx, session, "search_news", map[string]any{"query": "fail"})
				if !isError(result) || !strings.Contains(texts(result), "search engines failed") || result.StructuredContent.IsPresent() {
					t.Errorf("FAIL engine failure: %s", wire(t, result))
				}
			})

			t.Run("fetch", func(t *testing.T) {
				result := call(t, ctx, session, "fetch_url", map[string]any{"url": "https://example.invalid/page"})
				if isError(result) || texts(result) != "# Example\n\nSource: https://example.invalid/page\n\nbody" {
					t.Errorf("FAIL fetch: %s", wire(t, result))
				}
				rejected := call(t, ctx, session, "fetch_url", map[string]any{"url": "ftp://example.invalid/file"})
				if !isError(rejected) || !strings.Contains(texts(rejected), `url scheme "ftp" is not supported`) {
					t.Errorf("FAIL ftp fetch: %s", wire(t, rejected))
				}
			})
		})
	}
}
