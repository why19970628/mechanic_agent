package tools

import (
	"context"
	"encoding/json"
)

type ExecMeta struct {
	TraceID  string
	MemberID string
}

type Result struct {
	ToolName string         `json:"tool_name"`
	OK       bool           `json:"ok"`
	Error    string         `json:"error,omitempty"`
	Data     any            `json:"data,omitempty"`
	Meta     map[string]any `json:"meta,omitempty"`
}

type Tool interface {
	Name() string
	Spec() ToolSpec
	Execute(ctx context.Context, args json.RawMessage, meta ExecMeta) (Result, error)
}
