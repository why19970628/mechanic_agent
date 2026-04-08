package builtin

import (
	"context"
	"encoding/json"
	"time"

	"gt.bcb.ops/qcds/mechanic_agent/internal/rag"
	"gt.bcb.ops/qcds/mechanic_agent/internal/tools"
)

// RAGTool 将某个工具名称映射为统一的 RAG 检索调用：
// - Function Calling schema：由 Spec() 暴露给豆包
// - 实际执行：调用 RAG 服务并返回结构化结果
type RAGTool struct {
	name        string
	description string
	parameters  map[string]any
	client      *rag.Client
}

func NewRAGTool(client *rag.Client, name, description string, parameters map[string]any) *RAGTool {
	return &RAGTool{
		name:        name,
		description: description,
		parameters:  parameters,
		client:      client,
	}
}

func (t *RAGTool) Name() string {
	return t.name
}

func (t *RAGTool) Spec() tools.ToolSpec {
	return tools.ToolSpec{
		Type: "function",
		Function: tools.FunctionSpec{
			Name:        t.name,
			Description: t.description,
			Parameters:  t.parameters,
		},
	}
}

func (t *RAGTool) Execute(ctx context.Context, args json.RawMessage, meta tools.ExecMeta) (tools.Result, error) {
	var m map[string]any
	if err := json.Unmarshal(args, &m); err != nil {
		return tools.Result{
			ToolName: t.name,
			OK:       false,
			Error:    "invalid arguments json: " + err.Error(),
		}, nil
	}

	resp, err := t.client.Search(ctx, rag.SearchRequest{
		ToolName:  t.name,
		Arguments: m,
		TraceID:   meta.TraceID,
		Metadata: map[string]string{
			"member_id": meta.MemberID,
		},
		TimeoutMS: int((30 * time.Second).Milliseconds()),
	})
	if err != nil {
		return tools.Result{
			ToolName: t.name,
			OK:       false,
			Error:    err.Error(),
		}, nil
	}

	return tools.Result{
		ToolName: t.name,
		OK:       true,
		Data:     resp,
	}, nil
}
