package builtin

import (
	"gt.bcb.ops/qcds/mechanic_agent/internal/rag"
	"gt.bcb.ops/qcds/mechanic_agent/internal/tools"
)

// RegisterAll 注册本服务内置的 9 个汽修专业工具。
// 工具仅声明 Function Calling 的 schema 与名称；实际是否调用由大模型决定。
func RegisterAll(reg *tools.Registry, ragClient *rag.Client) {
	reg.Add(NewRAGTool(ragClient, "vin_decode_search", "VIN 码解析：识别车型、年款、配置、发动机型号等。", objectSchema(
		map[string]any{
			"vin": map[string]any{"type": "string", "description": "17 位 VIN 码"},
		},
		[]string{"vin"},
	)))

	reg.Add(NewRAGTool(ragClient, "fault_code_search", "故障码检索：查询 OBD/DTC 故障含义、原因、排查方案。", objectSchema(
		map[string]any{
			"code":  map[string]any{"type": "string", "description": "故障码，例如 P0300"},
			"brand": map[string]any{"type": "string", "description": "品牌（可选）"},
			"model": map[string]any{"type": "string", "description": "车型（可选）"},
			"year":  map[string]any{"type": "integer", "description": "年款（可选）"},
		},
		[]string{"code"},
	)))

	reg.Add(NewRAGTool(ragClient, "repair_case_search", "维修案例检索：同款车型同故障真实案例与处理过程。", objectSchema(
		map[string]any{
			"query":      map[string]any{"type": "string", "description": "检索关键词/故障现象描述"},
			"fault_code": map[string]any{"type": "string", "description": "故障码（可选）"},
			"brand":      map[string]any{"type": "string", "description": "品牌（可选）"},
			"model":      map[string]any{"type": "string", "description": "车型（可选）"},
			"year":       map[string]any{"type": "integer", "description": "年款（可选）"},
		},
		[]string{"query"},
	)))

	reg.Add(NewRAGTool(ragClient, "car_data_search", "车型技术资料检索：扭矩、针脚、手册、规格参数等。", objectSchema(
		map[string]any{
			"query": map[string]any{"type": "string", "description": "检索内容，例如 ECU 针脚/扭矩值/手册章节"},
			"brand": map[string]any{"type": "string", "description": "品牌（可选）"},
			"model": map[string]any{"type": "string", "description": "车型（可选）"},
			"year":  map[string]any{"type": "integer", "description": "年款（可选）"},
		},
		[]string{"query"},
	)))

	reg.Add(NewRAGTool(ragClient, "circuit_diagram_search", "汽车电路图检索：线束定义、继电器、保险丝位置等。", objectSchema(
		map[string]any{
			"query": map[string]any{"type": "string", "description": "检索内容，例如 某传感器线路/保险丝盒位置"},
			"brand": map[string]any{"type": "string", "description": "品牌（可选）"},
			"model": map[string]any{"type": "string", "description": "车型（可选）"},
			"year":  map[string]any{"type": "integer", "description": "年款（可选）"},
		},
		[]string{"query"},
	)))

	reg.Add(NewRAGTool(ragClient, "maintenance_guide_search", "保养指南检索：周期、用油标准、更换流程。", objectSchema(
		map[string]any{
			"query":      map[string]any{"type": "string", "description": "检索内容，例如 机油规格/保养周期/更换步骤（可选）"},
			"brand":      map[string]any{"type": "string", "description": "品牌（可选）"},
			"model":      map[string]any{"type": "string", "description": "车型（可选）"},
			"year":       map[string]any{"type": "integer", "description": "年款（可选）"},
			"mileage_km": map[string]any{"type": "integer", "description": "里程（公里，可选）"},
		},
		nil,
	)))

	reg.Add(NewRAGTool(ragClient, "sensor_spec_search", "传感器参数检索：电压/电阻/标准值/检测方法。", objectSchema(
		map[string]any{
			"sensor": map[string]any{"type": "string", "description": "传感器名称，例如 曲轴位置传感器"},
			"brand":  map[string]any{"type": "string", "description": "品牌（可选）"},
			"model":  map[string]any{"type": "string", "description": "车型（可选）"},
			"year":   map[string]any{"type": "integer", "description": "年款（可选）"},
		},
		[]string{"sensor"},
	)))

	reg.Add(NewRAGTool(ragClient, "common_problem_search", "车型通病/厂家召回检索。", objectSchema(
		map[string]any{
			"query": map[string]any{"type": "string", "description": "检索关键词/现象（可选）"},
			"brand": map[string]any{"type": "string", "description": "品牌（可选）"},
			"model": map[string]any{"type": "string", "description": "车型（可选）"},
			"year":  map[string]any{"type": "integer", "description": "年款（可选）"},
		},
		nil,
	)))

	reg.Add(NewRAGTool(ragClient, "parts_match_search", "配件适配检索：OE 号、替换型号、适配车型。", objectSchema(
		map[string]any{
			"part":   map[string]any{"type": "string", "description": "配件名称/部位，例如 火花塞/氧传感器"},
			"brand":  map[string]any{"type": "string", "description": "品牌（可选）"},
			"model":  map[string]any{"type": "string", "description": "车型（可选）"},
			"year":   map[string]any{"type": "integer", "description": "年款（可选）"},
			"engine": map[string]any{"type": "string", "description": "发动机型号（可选）"},
		},
		[]string{"part"},
	)))
}

func objectSchema(properties map[string]any, required []string) map[string]any {
	s := map[string]any{
		"type":       "object",
		"properties": properties,
	}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}
