package httpapi

import "encoding/json"

// structToMap 把服务层返回的结构体按其 json tag 转为 map，
// 以便在不污染服务层类型的前提下附加传输层字段（如 idempotentReplay）。
func structToMap(v any) map[string]any {
	b, err := json.Marshal(v)
	if err != nil {
		return map[string]any{}
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		return map[string]any{}
	}
	return m
}
