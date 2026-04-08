package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"golang.org/x/sync/errgroup"

	"gt.bcb.ops/qcds/mechanic_agent/internal/llm/doubao"
	"gt.bcb.ops/qcds/mechanic_agent/internal/member"
	"gt.bcb.ops/qcds/mechanic_agent/internal/tools"
)

type LLM interface {
	ChatCompletion(ctx context.Context, req doubao.ChatCompletionRequest) (doubao.ChatCompletionResponse, error)
}

// Agent 负责执行一次完整的“问题 -> 工具调用 -> 汇总推理”的闭环：
// 1) 校验并预扣会员次数
// 2) 调用豆包 Function Calling 让模型自主决定需要调用哪些工具（不做工具名硬编码分支判断）
// 3) 并行执行模型选择的工具，将结果以 tool role 回传给模型
// 4) 输出最终诊断方案；失败则回滚次数
type Agent struct {
	llm         LLM
	model       string
	member      *member.Service
	toolReg     *tools.Registry
	logger      *slog.Logger
	maxRounds   int
	temperature float64
}

type Input struct {
	TraceID  string
	MemberID string
	Query    string
	Vehicle  VehicleInfo
}

type VehicleInfo struct {
	VIN   string `json:"vin,omitempty"`
	Brand string `json:"brand,omitempty"`
	Model string `json:"model,omitempty"`
	Year  int    `json:"year,omitempty"`
}

type Output struct {
	TraceID        string               `json:"trace_id"`
	MemberID       string               `json:"member_id"`
	RemainingQuota int64                `json:"remaining_quota"`
	Answer         string               `json:"answer"`
	ToolExecutions []ToolExecutionTrace `json:"tool_executions,omitempty"`
	Model          string               `json:"model"`
}

type ToolExecutionTrace struct {
	ToolName string `json:"tool_name"`
	OK       bool   `json:"ok"`
	Error    string `json:"error,omitempty"`
	// Data 为工具返回的结构化结果（用于调试/可观测性；最终面向用户的内容由大模型整合后输出到 Answer）。
	Data any `json:"data,omitempty"`
}

// New 构造 Agent；工具列表由 Registry 提供，可按需扩展注册。
func New(llm LLM, model string, memberSvc *member.Service, toolReg *tools.Registry, logger *slog.Logger) *Agent {
	return &Agent{
		llm:         llm,
		model:       model,
		member:      memberSvc,
		toolReg:     toolReg,
		logger:      logger,
		maxRounds:   8,
		temperature: 0.2,
	}
}

// Run 执行一次对话（非流式）：允许多轮 tool_calls，直到模型给出最终 answer 或达到轮数上限。
func (a *Agent) Run(ctx context.Context, in Input) (Output, error) {
	// agent.run.start：一次对话请求的入口日志，便于串联 trace_id 下的所有多轮 LLM/工具执行日志。
	a.logger.InfoContext(ctx, "agent.run.start",
		slog.String("trace_id", in.TraceID),
		slog.String("member_id", in.MemberID),
		slog.String("model", a.model),
		slog.Int("query_len", len(in.Query)),
		slog.String("vin", in.Vehicle.VIN),
		slog.String("brand", in.Vehicle.Brand),
		slog.String("vehicle_model", in.Vehicle.Model),
		slog.Int("year", in.Vehicle.Year),
	)

	// 1) 基础参数校验：缺少 member_id / query 直接失败，不消耗次数
	if in.MemberID == "" {
		return Output{}, fmt.Errorf("missing member_id")
	}
	if in.Query == "" {
		return Output{}, fmt.Errorf("missing query")
	}

	// 2) 确保会员记录存在：首次访问会写入默认 quota（由 Service/Store 决定具体落库方式）
	if _, err := a.member.Ensure(ctx, in.MemberID); err != nil {
		return Output{}, err
	}

	// 3) 预扣一次查询次数：后续任意环节失败会通过 defer 回滚（避免“失败也扣次数”）
	rec, err := a.member.Consume(ctx, in.MemberID, 1)
	if err != nil {
		a.logger.ErrorContext(ctx, "member.consume.failed",
			slog.String("trace_id", in.TraceID),
			slog.String("member_id", in.MemberID),
			slog.String("err", err.Error()),
		)
		return Output{}, err
	}
	a.logger.InfoContext(ctx, "member.consume.ok",
		slog.String("trace_id", in.TraceID),
		slog.String("member_id", in.MemberID),
		slog.Int64("remaining_quota", rec.Quota),
	)
	reserved := true
	defer func() {
		// reserved=true 代表本次尚未成功产出最终答案，需要回滚预扣的次数
		if reserved {
			_, _ = a.member.Refund(ctx, in.MemberID, 1)
			// member.refund：仅在失败/超轮次/中途报错时出现，用于确认额度已回滚。
			a.logger.InfoContext(ctx, "member.refund",
				slog.String("trace_id", in.TraceID),
				slog.String("member_id", in.MemberID),
				slog.Int64("remaining_quota", rec.Quota+1),
			)
		}
	}()

	// 4) 将本服务已注册的工具（Registry）转换为豆包 Function Calling 所需的 tools 声明
	toolsSpecs := a.toolReg.Specs()
	toolSpecsAsAny := make([]map[string]any, 0, len(toolsSpecs))
	for _, s := range toolsSpecs {
		b, mErr := json.Marshal(s)
		if mErr != nil {
			continue
		}
		var m map[string]any
		if uErr := json.Unmarshal(b, &m); uErr != nil {
			continue
		}
		toolSpecsAsAny = append(toolSpecsAsAny, m)
	}
	llmTools, err := doubao.ToolsFromSpecs(toolSpecsAsAny)
	if err != nil {
		return Output{}, err
	}

	// 5) 初始化对话 messages：
	// - system：定义汽修技师的工作原则与输出格式
	// - user：用户问题 + 可选车辆信息（VIN/品牌/车型/年款）
	msgs := []doubao.Message{
		{Role: "system", Content: SystemPrompt},
		{Role: "user", Content: formatUserInput(in)},
	}

	var toolTrace []ToolExecutionTrace

	// 6) 多轮执行：每轮调用一次大模型
	// - 若模型返回 tool_calls：并行执行工具，将 tool 结果追加回 messages，再进入下一轮
	// - 若模型不再要求 tool_calls：认为输出已完成，返回最终答案
	for round := 0; round < a.maxRounds; round++ {
		// llm.round.start：记录本轮开始时的消息数，便于观察多轮 tool_calls 的上下文增长情况。
		a.logger.InfoContext(ctx, "llm.round.start",
			slog.String("trace_id", in.TraceID),
			slog.String("member_id", in.MemberID),
			slog.Int("round", round+1),
			slog.Int("messages", len(msgs)),
		)

		temp := a.temperature
		resp, err := a.llm.ChatCompletion(ctx, doubao.ChatCompletionRequest{
			Model:       a.model,
			Messages:    msgs,
			Tools:       llmTools,
			ToolChoice:  "auto",
			Temperature: &temp,
		})
		if err != nil {
			return Output{}, err
		}
		if len(resp.Choices) == 0 {
			return Output{}, fmt.Errorf("empty llm response")
		}

		// 7) 取第一条 choice（生产场景可扩展为 N-best 或 rerank，这里保持最小可用实现）
		choice := resp.Choices[0]
		assistant := choice.Message
		// llm.round.response：记录 finish_reason、tool_calls 数量、content 长度（content 可能为空，取决于模型是否在本轮仅返回 tool_calls）。
		a.logger.InfoContext(ctx, "llm.round.response",
			slog.String("trace_id", in.TraceID),
			slog.String("member_id", in.MemberID),
			slog.Int("round", round+1),
			slog.String("finish_reason", choice.FinishReason),
			slog.Int("tool_calls", len(assistant.ToolCalls)),
			slog.Int("content_len", len(assistant.Content)),
		)
		msgs = append(msgs, assistant)

		// 8) 没有 tool_calls：模型已给出最终自然语言答案；标记 reserved=false 以免回滚次数
		if len(assistant.ToolCalls) == 0 {
			reserved = false
			a.logger.InfoContext(ctx, "agent.run.done",
				slog.String("trace_id", in.TraceID),
				slog.String("member_id", in.MemberID),
				slog.Int("rounds", round+1),
				slog.Int64("remaining_quota", rec.Quota),
				slog.Int("tools_executed", len(toolTrace)),
			)
			return Output{
				TraceID:        in.TraceID,
				MemberID:       in.MemberID,
				RemainingQuota: rec.Quota,
				Answer:         assistant.Content,
				ToolExecutions: toolTrace,
				Model:          a.model,
			}, nil
		}

		// 9) 有 tool_calls：执行工具并把结果以 role=tool 回传给模型
		toolMsgs, roundTrace, err := a.executeToolCalls(ctx, in, assistant.ToolCalls)
		if err != nil {
			a.logger.ErrorContext(ctx, "tool.execute.failed",
				slog.String("trace_id", in.TraceID),
				slog.String("member_id", in.MemberID),
				slog.Int("round", round+1),
				slog.String("err", err.Error()),
			)
			return Output{}, err
		}
		toolTrace = append(toolTrace, roundTrace...)
		msgs = append(msgs, toolMsgs...)
	}

	// 10) 达到轮数上限仍未产出最终答案：按失败处理，defer 会回滚次数
	a.logger.ErrorContext(ctx, "agent.run.exceeded_rounds",
		slog.String("trace_id", in.TraceID),
		slog.String("member_id", in.MemberID),
		slog.Int("max_rounds", a.maxRounds),
	)
	return Output{}, fmt.Errorf("exceeded max tool rounds")
}

// executeToolCalls 并行执行当前轮模型返回的全部工具调用，并将每个工具结果转为 tool role message 回传给模型。
func (a *Agent) executeToolCalls(ctx context.Context, in Input, calls []doubao.ToolCall) ([]doubao.Message, []ToolExecutionTrace, error) {
	type execRes struct {
		idx   int
		msg   doubao.Message
		trace ToolExecutionTrace
	}

	results := make([]execRes, len(calls))
	toolNames := make([]string, 0, len(calls))
	for _, c := range calls {
		toolNames = append(toolNames, c.Function.Name)
	}
	// tool.round.start：记录本轮将要执行的工具列表，mock 多轮 FC 时可直观看到每轮新增的工具。
	a.logger.InfoContext(ctx, "tool.round.start",
		slog.String("trace_id", in.TraceID),
		slog.String("member_id", in.MemberID),
		slog.Int("tool_calls", len(calls)),
		slog.Any("tools", toolNames),
	)

	g, gctx := errgroup.WithContext(ctx)
	for i := range calls {
		i := i
		g.Go(func() error {
			call := calls[i]
			t, ok := a.toolReg.Get(call.Function.Name)
			if !ok {
				return fmt.Errorf("unknown tool: %s", call.Function.Name)
			}

			toolRes, err := t.Execute(gctx, json.RawMessage(call.Function.Arguments), tools.ExecMeta{
				TraceID:  in.TraceID,
				MemberID: in.MemberID,
			})
			if err != nil {
				return err
			}

			contentBytes, err := json.Marshal(toolRes)
			if err != nil {
				return err
			}

			results[i] = execRes{
				idx: i,
				msg: doubao.Message{
					Role:       "tool",
					ToolCallID: call.ID,
					Content:    string(contentBytes),
				},
				trace: ToolExecutionTrace{
					ToolName: toolRes.ToolName,
					OK:       toolRes.OK,
					Error:    toolRes.Error,
					Data:     toolRes.Data,
				},
			}

			a.logger.InfoContext(ctx, "tool.executed",
				slog.String("trace_id", in.TraceID),
				slog.String("member_id", in.MemberID),
				slog.String("tool", toolRes.ToolName),
				slog.Bool("ok", toolRes.OK),
			)

			return nil
		})
	}

	if err := g.Wait(); err != nil {
		a.logger.ErrorContext(ctx, "tool.round.failed",
			slog.String("trace_id", in.TraceID),
			slog.String("member_id", in.MemberID),
			slog.String("err", err.Error()),
		)
		return nil, nil, err
	}

	toolMsgs := make([]doubao.Message, 0, len(results))
	trace := make([]ToolExecutionTrace, 0, len(results))
	for _, r := range results {
		toolMsgs = append(toolMsgs, r.msg)
		trace = append(trace, r.trace)
	}

	return toolMsgs, trace, nil
}

func formatUserInput(in Input) string {
	b, _ := json.Marshal(in.Vehicle)
	return fmt.Sprintf("会员ID: %s\n问题: %s\n车辆信息(JSON，可为空): %s\n", in.MemberID, in.Query, string(b))
}
