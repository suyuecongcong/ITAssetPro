package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"ITAssetPro/config"
	"ITAssetPro/internal/model"
)

// ToolCall is retained for compatibility with the governed intent selector.
type ToolCall struct {
	Tool   string                 `json:"tool"`
	Params map[string]interface{} `json:"params"`
	Reason string                 `json:"reason,omitempty"`
}

// validateToolCall permits only statically compiled read implementations.
func validateToolCall(call *ToolCall, _ string) bool {
	return call != nil && isStaticReadImplementationKey(call.Tool)
}

// inferToolCall is the legacy structured selector used by compatibility tests.
// Production Ask and Stream requests use AIOrchestrator.Select instead.
func inferToolCall(ctx context.Context, cfg *config.Config, question string, toolDocs []string, _ int64, _ *chatUserInfo, sessionContext string) (*ToolCall, error) {
	if cfg == nil || strings.TrimSpace(cfg.AI.Intent.Model) == "" || len(toolDocs) == 0 {
		return nil, nil
	}
	prompt := strings.Join([]string{
		"你是意图解析助手。只能从下面经过当前用户权限裁剪的工具中选择一个。",
		"只使用工具描述中出现的标识，并且只填入其参数 schema 允许的业务参数。",
		"身份、角色和数据范围由服务器提供，不能作为工具参数。",
		"若没有合适工具或问题含义不明确，输出 {}。",
		"输出格式: {\"tool\":\"工具标识\",\"params\":{},\"reason\":\"原因\"}，仅输出 JSON。",
		"可用工具:",
		strings.Join(toolDocs, "\n\n"),
	}, "\n")
	userPayload := map[string]interface{}{
		"question": question,
		"tools":    toolDocs,
	}
	if sessionContext != "" {
		userPayload["session_context"] = sessionContext
	}
	payload, err := encodePromptJSON(userPayload)
	if err != nil {
		return nil, err
	}
	response, _, err := callOpenAICompatibleWithEndpoint(ctx, cfg, &cfg.AI.Intent, prompt, payload, "intent-tool")
	if err != nil {
		return nil, err
	}
	call, err := parseToolCall(response)
	if err != nil {
		return nil, nil
	}
	if call == nil || !isStaticReadImplementationKey(call.Tool) || !descriptorDocumentsContainTool(toolDocs, call.Tool) {
		return nil, nil
	}
	return call, nil
}

func descriptorDocumentsContainTool(toolDocs []string, toolKey string) bool {
	toolKey = strings.TrimSpace(toolKey)
	for _, document := range toolDocs {
		for _, line := range strings.Split(document, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "标识:") && strings.TrimSpace(strings.TrimPrefix(line, "标识:")) == toolKey {
				return true
			}
		}
	}
	return false
}

func parseToolCall(text string) (*ToolCall, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil, nil
	}
	trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "json"))
	if strings.HasPrefix(trimmed, "```") {
		trimmed = strings.TrimPrefix(trimmed, "```")
		if index := strings.Index(trimmed, "\n"); index >= 0 {
			trimmed = trimmed[index+1:]
		}
		if end := strings.LastIndex(trimmed, "```"); end >= 0 {
			trimmed = trimmed[:end]
		}
		trimmed = strings.TrimSpace(trimmed)
	}
	jsonText := trimmed
	if start, end := strings.Index(trimmed, "{"), strings.LastIndex(trimmed, "}"); start >= 0 && end > start {
		jsonText = trimmed[start : end+1]
	}
	if !strings.HasPrefix(strings.TrimSpace(jsonText), "{") {
		return nil, errors.New("no json payload")
	}
	var call ToolCall
	if err := json.Unmarshal([]byte(jsonText), &call); err != nil {
		return nil, fmt.Errorf("invalid tool call json: %w", err)
	}
	if call.Params == nil {
		call.Params = map[string]interface{}{}
	}
	call.Tool = strings.TrimSpace(call.Tool)
	return &call, nil
}

var assetNoPattern = regexp.MustCompile(`(?i)([A-Z]{1,5}-[A-Z]{1,5}-\d{2,10}|[A-Z]{1,5}\d{4,10})`)

func isNumericOnly(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	for _, char := range value {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

func extractAssetNo(question string) string {
	matches := assetNoPattern.FindStringSubmatch(question)
	if len(matches) > 1 {
		return strings.TrimSpace(matches[1])
	}
	return ""
}

// enrichToolCallParams derives business filters only. Identity and scope always
// come from ActorContext inside the gateway.
func enrichToolCallParams(call *ToolCall, question string, _ int64) {
	if call == nil || call.Params == nil || !isStaticReadImplementationKey(call.Tool) {
		return
	}
	assetNo := extractAssetNo(question)
	switch strings.TrimSpace(call.Tool) {
	case "asset.my.detail", "asset.my.assignment_history", "asset.my.flow_history", "asset.scoped.detail":
		if stringParam(call.Params, "id") == "" && stringParam(call.Params, "asset_no") == "" && stringParam(call.Params, "query") == "" && assetNo != "" {
			call.Params["asset_no"] = assetNo
		}
	case "asset.my.list", "asset.scoped.list":
		if stringParam(call.Params, "category") == "" {
			if category := matchCategoryFromQuestion(question); category != "" {
				call.Params["category"] = category
			}
		}
		if stringParam(call.Params, "location") == "" {
			if location := extractLocationFromQuestion(question); location != "" {
				call.Params["location"] = location
			}
		}
		if stringParam(call.Params, "keyword") == "" && assetNo != "" {
			call.Params["keyword"] = assetNo
		}
	case "asset.assignable.users":
		if stringParam(call.Params, "keyword") == "" {
			call.Params["keyword"] = strings.TrimSpace(question)
		}
	}
}

func extractLocationFromQuestion(question string) string {
	question = strings.TrimSpace(question)
	if question == "" {
		return ""
	}
	patterns := []string{
		`(?:在|按|位于|地点|位置|到)?\s*([\p{Han}A-Za-z0-9_-]{1,16}(?:总部|园区|机房|办公室|大厦|分部|仓库|区域))`,
		`(?:在|按|位于|地点|位置)?\s*([\p{Han}A-Za-z0-9_-]{1,10}(?:楼|层)[\p{Han}A-Za-z0-9_-]{0,12}(?:区|室|办公室|工位|座位|卡位)?)`,
		`(?:在|按|位于|地点|位置)?\s*([A-Za-z]?\d{2,5}(?:室|办公室|工位|座位|卡位))`,
	}
	for _, pattern := range patterns {
		matches := regexp.MustCompile(pattern).FindStringSubmatch(question)
		if len(matches) > 1 {
			candidate := strings.TrimSpace(matches[1])
			if candidate != "" && len([]rune(candidate)) <= 24 {
				return candidate
			}
		}
	}
	return ""
}

func isMyAssetQuestion(question string) bool {
	for _, pattern := range []string{"我的", "我名下", "名下的", "我有", "我用", "分配给我", "属于我"} {
		if strings.Contains(question, pattern) {
			return true
		}
	}
	return false
}

func matchCategoryFromQuestion(question string) string {
	for alias, code := range model.AssetCategoryAliasMap() {
		if strings.Contains(question, alias) {
			return code
		}
	}
	return ""
}

func ruleBasedToolSelection(question string, _ int64) *ToolCall {
	lower := strings.ToLower(strings.TrimSpace(question))
	if lower == "" {
		return nil
	}
	if assetNo := extractAssetNo(question); assetNo != "" {
		toolKey := "asset.my.detail"
		switch {
		case strings.Contains(lower, "分配历史") || strings.Contains(lower, "领用历史"):
			toolKey = "asset.my.assignment_history"
		case strings.Contains(lower, "流转历史") || strings.Contains(lower, "流转记录"):
			toolKey = "asset.my.flow_history"
		}
		return &ToolCall{Tool: toolKey, Params: map[string]interface{}{"asset_no": assetNo}, Reason: "规则匹配:受治理资产查询"}
	}
	if strings.Contains(lower, "可分配") || strings.Contains(lower, "可指派") {
		switch {
		case strings.Contains(lower, "用户") || strings.Contains(lower, "人员") || strings.Contains(lower, "员工"):
			return &ToolCall{Tool: "asset.assignable.users", Params: map[string]interface{}{}, Reason: "规则匹配:可分配用户"}
		case strings.Contains(lower, "部门"):
			return &ToolCall{Tool: "asset.assignable.departments", Params: map[string]interface{}{}, Reason: "规则匹配:可分配部门"}
		case strings.Contains(lower, "地点") || strings.Contains(lower, "位置"):
			return &ToolCall{Tool: "asset.assignable.locations", Params: map[string]interface{}{}, Reason: "规则匹配:可分配地点"}
		}
	}
	if strings.Contains(lower, "待办") || strings.Contains(lower, "待审批") {
		return &ToolCall{Tool: "workflow.my.pending", Params: map[string]interface{}{}, Reason: "规则匹配:我的流程待办"}
	}
	params := map[string]interface{}{}
	if category := matchCategoryFromQuestion(question); category != "" {
		params["category"] = category
	}
	if location := extractLocationFromQuestion(question); location != "" {
		params["location"] = location
	}
	if isMyAssetQuestion(question) {
		return &ToolCall{Tool: "asset.my.list", Params: params, Reason: "规则匹配:我的资产"}
	}
	if strings.Contains(lower, "资产") || strings.Contains(lower, "设备") || strings.Contains(lower, "电脑") {
		return &ToolCall{Tool: "asset.scoped.list", Params: params, Reason: "规则匹配:范围内资产"}
	}
	return nil
}

func stringParam(params map[string]interface{}, key string) string {
	if params == nil {
		return ""
	}
	value, ok := params[key]
	if !ok || value == nil {
		return ""
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case json.Number:
		return typed.String()
	case float64:
		return strings.TrimSuffix(strings.TrimSuffix(fmt.Sprintf("%f", typed), "0"), ".")
	case int:
		return fmt.Sprintf("%d", typed)
	case int64:
		return fmt.Sprintf("%d", typed)
	default:
		return strings.TrimSpace(fmt.Sprint(typed))
	}
}
