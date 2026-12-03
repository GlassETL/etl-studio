package api

import (
	"encoding/json"
	"fmt"
	"strings"
)

type engineDefPeek struct {
	Nodes []struct {
		ID     string          `json:"id"`
		Type   string          `json:"type"`
		Config json.RawMessage `json:"config"`
	} `json:"nodes"`
}

func emptyConfigIssues(nodeType string, cfg map[string]any) []string {
	var issues []string
	missing := func(ok bool, label string) {
		if !ok {
			issues = append(issues, fmt.Sprintf("请完善「%s」，空配置不能发布", label))
		}
	}
	switch nodeType {
	case "transform.filter":
		missing(hasCondition(cfg["condition"]), "过滤条件")
	case "transform.join":
		jt, _ := cfg["join_type"].(string)
		missing(strings.TrimSpace(jt) != "", "合并方式")
		keys, _ := cfg["keys"].([]any)
		ok := len(keys) > 0
		for _, k := range keys {
			m, _ := k.(map[string]any)
			left, _ := m["left"].(string)
			right, _ := m["right"].(string)
			if strings.TrimSpace(left) == "" || strings.TrimSpace(right) == "" {
				ok = false
			}
		}
		missing(ok, "连接键")
	case "transform.aggregate":
		aggs, _ := cfg["aggregations"].([]any)
		ok := len(aggs) > 0
		for _, a := range aggs {
			m, _ := a.(map[string]any)
			fn, _ := m["function"].(string)
			alias, _ := m["alias"].(string)
			if strings.TrimSpace(fn) == "" || strings.TrimSpace(alias) == "" {
				ok = false
			}
		}
		missing(ok, "汇总指标")
	case "transform.allocation":
		id, _ := cfg["source_id_field"].(string)
		amt, _ := cfg["amount_field"].(string)
		method, _ := cfg["method"].(string)
		targets, _ := cfg["target_keys"].([]any)
		missing(strings.TrimSpace(id) != "", "费用编号字段")
		missing(strings.TrimSpace(amt) != "", "金额字段")
		missing(len(targets) > 0, "目标键字段")
		missing(strings.TrimSpace(method) != "", "分摊方式")
		missing(cfg["precision"] != nil, "精度")
	case "transform.expression":
		exprs, _ := cfg["expressions"].([]any)
		missing(len(exprs) > 0, "计算列")
	}
	return issues
}

func hasCondition(cond any) bool {
	m, ok := cond.(map[string]any)
	if !ok || m == nil {
		return false
	}
	if field, _ := m["field"].(string); strings.TrimSpace(field) != "" {
		if op, _ := m["operator"].(string); strings.TrimSpace(op) != "" {
			return true
		}
	}
	if ands, ok := m["and"].([]any); ok && len(ands) > 0 {
		for _, c := range ands {
			if !hasCondition(c) {
				return false
			}
		}
		return true
	}
	if ors, ok := m["or"].([]any); ok && len(ors) > 0 {
		for _, c := range ors {
			if !hasCondition(c) {
				return false
			}
		}
		return true
	}
	if not, ok := m["not"]; ok {
		return hasCondition(not)
	}
	return false
}

func definitionEmptyConfigMessage(definition json.RawMessage) string {
	var def engineDefPeek
	if err := json.Unmarshal(definition, &def); err != nil {
		return ""
	}
	var parts []string
	for _, n := range def.Nodes {
		cfg := map[string]any{}
		if len(n.Config) > 0 {
			_ = json.Unmarshal(n.Config, &cfg)
		}
		for _, msg := range emptyConfigIssues(n.Type, cfg) {
			id := n.ID
			if id == "" {
				id = n.Type
			}
			parts = append(parts, id+"："+msg)
		}
	}
	return strings.Join(parts, "；")
}
