# mechanic_agent（智能汽修技师 Agent）

基于豆包 API Function Calling 的汽修技师 Agent 服务：由大模型自主决定调用哪些工具，服务端负责工具注册、并行执行、回传工具结果、输出最终诊断方案；同时内置会员次数（quota）体系与 Gin HTTP 接口，可直接部署对外服务。

## 功能特性

- 多轮 Function Calling：支持模型多轮发起 tool_calls，服务端循环执行工具并回传 tool role 消息，直到模型输出最终答案
- 多工具并行执行：同一轮 tool_calls 内并行调用工具（errgroup），提升延迟表现
- 会员次数体系：请求前预扣次数，失败自动回滚；次数耗尽直接拦截
- 9 个汽修专业工具：VIN 解析、故障码、维修案例、车型资料、电路图、保养指南、传感器参数、通病召回、配件适配
- mock 联调模式：LLM/RAG 均可切换为 mock，不依赖外部服务即可演示多轮 FC 链路
- 结构化日志 + TraceID：默认 JSON 日志，支持通过 X-Trace-Id 串联一次请求的全链路

## 目录结构

```
cmd/server/                 # 服务入口
internal/api/               # Gin 路由与 HTTP handler
internal/agent/             # Agent 主流程（多轮FC、并行工具、quota）
internal/llm/doubao/        # 豆包 API 客户端（支持 mock）
internal/rag/               # RAG 检索客户端（支持 mock）
internal/tools/             # 工具接口、注册表、schema
internal/tools/builtin/     # 内置 9 个汽修工具（RAGTool）
internal/member/            # 会员 quota Store/Service
internal/logging/           # slog logger 构造
internal/trace/             # trace id 注入/生成
```

## 快速开始

### 1) 本地启动（mock 模式：演示多轮 FC）

mock 模式用于离线联调：LLM 会按固定策略模拟 3 轮 tool_calls + 1 轮最终 stop；RAG 直接返回一条 mock 结果，确保链路可跑通。

```bash
cd /Users/wanghuayang/code/bcb/code/qcds/mechanic_agent

export DOUBAO_API_KEY=mock
export DOUBAO_BASE_URL=mock
export RAG_BASE_URL=mock
export LOG_JSON=false

go run ./cmd/server
```

服务默认监听 `:8080`。

### 2) 本地启动（真实豆包 + 真实 RAG）

```bash
cd /Users/wanghuayang/code/bcb/code/qcds/mechanic_agent

export DOUBAO_API_KEY="***"
export DOUBAO_BASE_URL="https://ark.cn-beijing.volces.com"
export DOUBAO_MODEL="doubao-seed-1-8-251228"
export RAG_BASE_URL="http://<your-rag-host>"

go run ./cmd/server
```

## 配置（环境变量）

配置加载实现见：[config.go](file:///Users/wanghuayang/code/bcb/code/qcds/mechanic_agent/internal/config/config.go)

### 必填

- `DOUBAO_API_KEY`：豆包 API Key（mock 模式也要求非空，可设为 `mock`）

### 可选（常用）

- `SERVER_ADDR`：监听地址，默认 `:8080`
- `LOG_LEVEL`：日志级别，默认 `info`
- `LOG_JSON`：是否 JSON 日志，默认 `true`
- `DOUBAO_BASE_URL`：豆包地址，默认 `https://ark.cn-beijing.volces.com`，设为 `mock` 启用 mock LLM
- `DOUBAO_MODEL`：模型名，默认 `doubao-seed-1-8-251228`
- `RAG_BASE_URL`：RAG 检索服务地址，设为 `mock` 启用 mock RAG；为空时工具会返回 `ok=false` 的错误结果（链路仍可跑通）
- `MEMBER_DEFAULT_QUOTA`：新会员默认次数，默认 `20`
- `*_TIMEOUT_S`：见 `internal/config/config.go`（HTTP 与下游调用超时）

## HTTP API

路由定义见：[server.go](file:///Users/wanghuayang/code/bcb/code/qcds/mechanic_agent/internal/api/server.go)

### GET /healthz

```bash
curl -s http://127.0.0.1:8080/healthz
```

### POST /v1/agent/diagnose

请求结构见：[types.go](file:///Users/wanghuayang/code/bcb/code/qcds/mechanic_agent/internal/api/types.go)

```bash
curl -s http://127.0.0.1:8080/v1/agent/diagnose \
  -H 'Content-Type: application/json' \
  -H 'X-Trace-Id: demo-trace-001' \
  -d '{
    "member_id": "u_10001",
    "query": "发动机故障灯亮，P0300，冷车启动抖动，怎么排查？",
    "vehicle": {
      "vin": "LFV2A2159D1234567",
      "brand": "VW",
      "model": "Sagitar",
      "year": 2020
    }
  }'
```

返回示例（字段会随模型输出变化）：

- `trace_id`：链路追踪 ID
- `remaining_quota`：本次消耗 1 次后的剩余次数
- `answer`：大模型整合后的最终诊断方案（字符串，通常为 JSON 文本或结构化段落）
- `tool_executions`：本次执行过的工具列表与结果摘要（便于调试）

错误返回：

- `402 Payment Required` + `code=quota_exhausted`：次数耗尽
- `400 Bad Request` + `code=params_error`：参数不合法

## 内置工具（9 个）

工具注册见：[catalog.go](file:///Users/wanghuayang/code/bcb/code/qcds/mechanic_agent/internal/tools/builtin/catalog.go)

1. `vin_decode_search`：VIN 码解析
2. `fault_code_search`：故障码检索
3. `repair_case_search`：维修案例检索
4. `car_data_search`：车型技术资料检索
5. `circuit_diagram_search`：电路图检索
6. `maintenance_guide_search`：保养指南检索
7. `sensor_spec_search`：传感器参数检索
8. `common_problem_search`：通病/召回检索
9. `parts_match_search`：配件适配检索

## 可观测性（关键日志）

建议用 `X-Trace-Id` 串联一次请求的日志。关键事件名（部分）：

- HTTP：`http.request`、`http.diagnose.start`、`http.diagnose.ok`
- Agent：`agent.run.start`、`llm.round.start`、`llm.round.response`、`tool.round.start`、`tool.executed`、`agent.run.done`
- Mock：`llm.chat.mock.request`、`llm.chat.mock.response`、`rag.search.mock`

对应实现位置：

- Handler：[handler.go](file:///Users/wanghuayang/code/bcb/code/qcds/mechanic_agent/internal/api/handler.go)
- Agent：[agent.go](file:///Users/wanghuayang/code/bcb/code/qcds/mechanic_agent/internal/agent/agent.go)
- Mock LLM：[client.go](file:///Users/wanghuayang/code/bcb/code/qcds/mechanic_agent/internal/llm/doubao/client.go)
- Mock RAG：[client.go](file:///Users/wanghuayang/code/bcb/code/qcds/mechanic_agent/internal/rag/client.go)

## 开发与测试

```bash
cd /Users/wanghuayang/code/bcb/code/qcds/mechanic_agent
go test ./...
go vet ./...
```

