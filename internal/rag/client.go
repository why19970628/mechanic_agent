package rag

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	baseURL string
	http    *http.Client
}

type SearchRequest struct {
	ToolName    string            `json:"tool_name"`
	Arguments   map[string]any    `json:"arguments"`
	TraceID     string            `json:"trace_id,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	TimeoutMS   int               `json:"timeout_ms,omitempty"`
	Extra       map[string]any    `json:"extra,omitempty"`
	Constraints map[string]any    `json:"constraints,omitempty"`
}

type SearchResponse struct {
	Results []Result `json:"results"`
}

type Result struct {
	Title   string         `json:"title"`
	Snippet string         `json:"snippet"`
	Source  string         `json:"source"`
	URL     string         `json:"url,omitempty"`
	Score   float64        `json:"score,omitempty"`
	Data    map[string]any `json:"data,omitempty"`
}

func NewClient(baseURL string, timeout time.Duration) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		http: &http.Client{
			Timeout: timeout,
		},
	}
}

func (c *Client) Enabled() bool {
	return c.baseURL != ""
}

func (c *Client) Search(ctx context.Context, req SearchRequest) (SearchResponse, error) {
	if c.baseURL == "mock" {
		// mock 模式：不依赖外部检索服务，直接回一条可观测的结果，保证工具链路可跑通。
		argBytes, _ := json.Marshal(req.Arguments)
		slog.Default().InfoContext(ctx, "rag.search.mock",
			slog.String("trace_id", req.TraceID),
			slog.String("tool_name", req.ToolName),
			slog.Int("args_len", len(argBytes)),
		)
		return SearchResponse{
			Results: []Result{
				{
					Title:   req.ToolName + "（mock）",
					Snippet: "mock search result, arguments=" + string(argBytes),
					Source:  "mock",
					Score:   1,
					Data: map[string]any{
						"tool_name": req.ToolName,
						"trace_id":  req.TraceID,
						"metadata":  req.Metadata,
					},
				},
			},
		}, nil
	}
	if c.baseURL == "" {
		return SearchResponse{}, fmt.Errorf("rag disabled: missing RAG_BASE_URL")
	}

	body, err := json.Marshal(req)
	if err != nil {
		return SearchResponse{}, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/rag/search", bytes.NewReader(body))
	if err != nil {
		return SearchResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return SearchResponse{}, err
	}
	defer resp.Body.Close()

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return SearchResponse{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return SearchResponse{}, fmt.Errorf("rag http %d: %s", resp.StatusCode, string(b))
	}

	var out SearchResponse
	if err := json.Unmarshal(b, &out); err != nil {
		return SearchResponse{}, fmt.Errorf("rag decode: %w body=%s", err, string(b))
	}
	return out, nil
}
