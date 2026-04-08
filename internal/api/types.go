package api

import "gt.bcb.ops/qcds/mechanic_agent/internal/agent"

// DiagnoseRequest 为 /v1/agent/diagnose 入参。
type DiagnoseRequest struct {
	MemberID string            `json:"member_id" binding:"required"`
	Query    string            `json:"query" binding:"required"`
	Vehicle  agent.VehicleInfo `json:"vehicle,omitempty"`
}

// DiagnoseResponse 为 /v1/agent/diagnose 出参。
type DiagnoseResponse struct {
	TraceID        string                     `json:"trace_id"`
	MemberID       string                     `json:"member_id"`
	RemainingQuota int64                      `json:"remaining_quota"`
	Answer         string                     `json:"answer"`
	ToolExecutions []agent.ToolExecutionTrace `json:"tool_executions,omitempty"`
	Model          string                     `json:"model"`
}

// ErrorResponse 为统一错误返回结构。
type ErrorResponse struct {
	TraceID string `json:"trace_id"`
	Code    string `json:"code"`
	Message string `json:"message"`
}
