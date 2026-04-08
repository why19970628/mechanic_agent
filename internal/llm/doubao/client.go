package doubao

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

// Client 为豆包 Ark /api/v3/chat/completions 的最小可用封装（OpenAI 风格 JSON）。
// 支持 Function Calling：tools/tool_calls/tool role messages。
type Client struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

func NewClient(baseURL, apiKey string, timeout time.Duration) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		http: &http.Client{
			Timeout: timeout,
		},
	}
}

func (c *Client) ChatCompletion(ctx context.Context, req ChatCompletionRequest) (ChatCompletionResponse, error) {
	if c.apiKey == "" {
		return ChatCompletionResponse{}, fmt.Errorf("missing doubao api key")
	}
	if c.baseURL == "mock" {
		// mock 模式：用于本地/离线联调，模拟多轮 Function Calling（tool_calls -> tool -> tool_calls -> ... -> stop）。
		toolMsgs := 0
		for _, m := range req.Messages {
			if m.Role == "tool" {
				toolMsgs++
			}
		}
		slog.Default().InfoContext(ctx, "llm.chat.mock.request",
			slog.Int("messages", len(req.Messages)),
			slog.Int("tool_messages", toolMsgs),
			slog.Int("tools", len(req.Tools)),
		)
		return mockChatCompletion(ctx, req)
	}

	body, err := json.Marshal(req)
	if err != nil {
		return ChatCompletionResponse{}, err
	}

	url := c.baseURL + "/api/v3/chat/completions"
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return ChatCompletionResponse{}, err
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)

		resp, err := c.http.Do(httpReq)
		if err != nil {
			lastErr = err
			continue
		}

		b, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("doubao http %d: %s", resp.StatusCode, string(b))
			continue
		}

		var out ChatCompletionResponse
		if err := json.Unmarshal(b, &out); err != nil {
			return ChatCompletionResponse{}, fmt.Errorf("doubao decode: %w body=%s", err, string(b))
		}
		return out, nil
	}

	return ChatCompletionResponse{}, lastErr
}

func mockChatCompletion(ctx context.Context, req ChatCompletionRequest) (ChatCompletionResponse, error) {
	// mock 多轮 FC 的核心思路：
	// - 通过“已出现的 tool role 消息”推断当前处于第几轮；
	// - 不试图做真实推理，只返回一组可复现的 tool_calls 序列，验证 Agent 的多轮调度/并行执行/回传流程。
	available := make(map[string]struct{}, len(req.Tools))
	for _, t := range req.Tools {
		available[t.Function.Name] = struct{}{}
	}

	toolSeen := func(name string) bool {
		for _, m := range req.Messages {
			if m.Role != "tool" {
				continue
			}
			var tr struct {
				ToolName string `json:"tool_name"`
			}
			if err := json.Unmarshal([]byte(m.Content), &tr); err != nil {
				continue
			}
			if tr.ToolName == name {
				return true
			}
		}
		return false
	}

	seenOrder := make([]string, 0)
	for _, m := range req.Messages {
		if m.Role != "tool" {
			continue
		}
		var tr struct {
			ToolName string `json:"tool_name"`
		}
		if err := json.Unmarshal([]byte(m.Content), &tr); err != nil {
			continue
		}
		if tr.ToolName != "" {
			seenOrder = append(seenOrder, tr.ToolName)
		}
	}

	makeCalls := func(round int, names []string) []ToolCall {
		calls := make([]ToolCall, 0, len(names))
		for i, name := range names {
			if _, ok := available[name]; !ok {
				continue
			}
			args := mockArgsForToolName(name)
			argBytes, _ := json.Marshal(args)
			calls = append(calls, ToolCall{
				ID:   fmt.Sprintf("mock-r%d-call-%d", round, i+1),
				Type: "function",
				Function: ToolCallFn{
					Name:      name,
					Arguments: string(argBytes),
				},
			})
		}
		return calls
	}

	round := 1
	nextTools := []string(nil)

	switch {
	case len(seenOrder) == 0:
		// 第 1 轮：先做 VIN 解析 + 故障码检索，模拟“先识别车再定位问题”的常见路径。
		nextTools = []string{"vin_decode_search", "fault_code_search"}
	case toolSeen("fault_code_search") && !toolSeen("repair_case_search"):
		// 第 2 轮：拿到故障码后，再补充案例与传感器参数，模拟“经验 + 标准值”的二次确认。
		round = 2
		nextTools = []string{"repair_case_search", "sensor_spec_search"}
	case toolSeen("repair_case_search") && !toolSeen("parts_match_search"):
		// 第 3 轮：在定位方案后，给出配件适配建议，模拟“诊断 -> 备件”的闭环。
		round = 3
		nextTools = []string{"parts_match_search"}
	default:
		// 第 4 轮：不再发起工具调用，返回最终结论。
		round = 4
		nextTools = nil
	}

	if len(nextTools) > 0 {
		slog.Default().InfoContext(ctx, "llm.chat.mock.response",
			slog.Any("req", req),
			slog.Int("round", round),
			slog.Int("tool_calls", len(nextTools)),
			slog.Any("next_tools", nextTools),
			slog.Any("seen_tools", seenOrder),
		)
		return ChatCompletionResponse{
			ID: fmt.Sprintf("mock-%d", round),
			Choices: []Choice{
				{
					Index: 0,
					Message: Message{
						Role:      "assistant",
						ToolCalls: makeCalls(round, nextTools),
					},
					FinishReason: "tool_calls",
				},
			},
		}, nil
	}

	contentBytes, _ := json.Marshal(map[string]any{
		"diagnosis": map[string]any{
			"summary": "mock 模式：演示多轮 Function Calling（先 VIN/故障码 -> 再案例/传感器 -> 再配件适配 -> 最终结论）",
			"next_steps": []string{
				"将 DOUBAO_BASE_URL 从 mock 切换为真实豆包服务地址，以使用真实模型决策多轮调用",
				"将 RAG_BASE_URL 从 mock 切换为真实检索服务地址，以获得真实资料/案例/电路图等内容",
			},
		},
		"tools_used": seenOrder,
	})

	slog.Default().InfoContext(ctx, "llm.chat.mock.response",
		slog.Int("round", round),
		slog.Int("tool_calls", 0),
		slog.Int("content_len", len(contentBytes)),
		slog.Any("seen_tools", seenOrder),
	)
	return ChatCompletionResponse{
		ID: fmt.Sprintf("mock-%d", round),
		Choices: []Choice{
			{
				Index: 0,
				Message: Message{
					Role:    "assistant",
					Content: string(contentBytes),
				},
				FinishReason: "stop",
			},
		},
	}, nil
}

func mockArgsForToolName(name string) map[string]any {
	switch name {
	case "vin_decode_search":
		return map[string]any{"vin": "LFV2A2159D1234567"}
	case "fault_code_search":
		return map[string]any{"code": "P0300", "brand": "mock", "model": "mock", "year": 2020}
	case "repair_case_search":
		return map[string]any{"query": "冷车启动抖动", "fault_code": "P0300"}
	case "car_data_search":
		return map[string]any{"query": "扭矩 规格 参数"}
	case "circuit_diagram_search":
		return map[string]any{"query": "保险丝 继电器 位置"}
	case "maintenance_guide_search":
		return map[string]any{"query": "机油 规格 更换周期", "mileage_km": 60000}
	case "sensor_spec_search":
		return map[string]any{"sensor": "曲轴位置传感器"}
	case "common_problem_search":
		return map[string]any{"query": "通病 召回"}
	case "parts_match_search":
		return map[string]any{"part": "火花塞"}
	default:
		return map[string]any{"query": "mock"}
	}
}
