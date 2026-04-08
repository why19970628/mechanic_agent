package api

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"gt.bcb.ops/qcds/mechanic_agent/internal/agent"
	"gt.bcb.ops/qcds/mechanic_agent/internal/member"
	"gt.bcb.ops/qcds/mechanic_agent/internal/trace"
)

type Handler struct {
	agent  *agent.Agent
	logger *slog.Logger
}

func NewHandler(a *agent.Agent, logger *slog.Logger) *Handler {
	return &Handler{
		agent:  a,
		logger: logger,
	}
}

// Diagnose 为对外接口：接收用户问题 + 会员信息，执行 Agent，并返回标准化诊断结果。
func (h *Handler) Diagnose(c *gin.Context) {
	traceID := trace.IDFrom(c.Request.Context())

	var req DiagnoseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			TraceID: traceID,
			Code:    "params_error",
			Message: err.Error(),
		})
		return
	}

	// http.diagnose.start：HTTP 请求入口日志，便于从网关/应用层定位到对应 trace_id 的 agent 执行链路。
	h.logger.Info("http.diagnose.start",
		slog.String("trace_id", traceID),
		slog.String("member_id", req.MemberID),
		slog.Int("query_len", len(req.Query)),
		slog.String("vin", req.Vehicle.VIN),
		slog.String("brand", req.Vehicle.Brand),
		slog.String("vehicle_model", req.Vehicle.Model),
		slog.Int("year", req.Vehicle.Year),
	)

	out, err := h.agent.Run(c.Request.Context(), agent.Input{
		TraceID:  traceID,
		MemberID: req.MemberID,
		Query:    req.Query,
		Vehicle:  req.Vehicle,
	})
	if err != nil {
		status := http.StatusInternalServerError
		code := "internal_error"

		if errors.Is(err, member.ErrQuotaExhausted) {
			status = http.StatusPaymentRequired
			code = "quota_exhausted"
		}

		h.logger.Error("agent.run.failed",
			slog.String("trace_id", traceID),
			slog.String("member_id", req.MemberID),
			slog.String("err", err.Error()),
		)

		c.JSON(status, ErrorResponse{
			TraceID: traceID,
			Code:    code,
			Message: err.Error(),
		})
		return
	}

	// http.diagnose.ok：成功返回时记录剩余额度、工具执行次数等关键信息。
	h.logger.Info("http.diagnose.ok",
		slog.String("trace_id", traceID),
		slog.String("member_id", req.MemberID),
		slog.Int64("remaining_quota", out.RemainingQuota),
		slog.Int("tools_executed", len(out.ToolExecutions)),
		slog.String("model", out.Model),
	)

	c.JSON(http.StatusOK, DiagnoseResponse{
		TraceID:        out.TraceID,
		MemberID:       out.MemberID,
		RemainingQuota: out.RemainingQuota,
		Answer:         out.Answer,
		ToolExecutions: out.ToolExecutions,
		Model:          out.Model,
	})
}
