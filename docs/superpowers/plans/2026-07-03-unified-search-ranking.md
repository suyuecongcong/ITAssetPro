# Unified Search Ranking Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 为系统内主要关键词搜索引入统一的匹配规则与排序层，让 `/assets` 和首批核心列表都具备“精准命中优先，同时保留模糊召回”的一致搜索体验。

**Architecture:** 新增 `internal/searchx` 作为统一关键词标准化、别名扩展、召回条件和排序评分构建层；各 handler 改为声明搜索规格而不是手写大串 `LIKE`。先接入 IT 资产列表与资产工具接口作为主验证场景，再扩展到其他资产模块、实体型列表和长文本列表，保持现有权限和结构化筛选不变。

**Tech Stack:** Go 1.23、Gin、GORM、SQLite/MySQL 兼容 SQL 表达式、现有 handler 单元测试体系。

**Spec:** `docs/superpowers/specs/2026-07-03-unified-search-ranking-design.md`

---

## File Structure

| 文件 | 责任 | 改动类型 |
|------|------|---------|
| `internal/searchx/searchx.go` | 定义统一搜索结构、标准化、别名扩展、SQL 片段组装 | Create |
| `internal/searchx/searchx_test.go` | 覆盖标准化、别名扩展、排序 SQL 生成 | Create |
| `internal/handler/asset.go` | IT 资产列表、工作流资产列表接入统一搜索层 | Modify |
| `internal/handler/tool_api.go` | 资产工具接口、用户/供应商/日志工具接口接入统一搜索层 | Modify |
| `internal/handler/asset_search_test.go` | IT 资产与工具接口搜索排序测试 | Create |
| `internal/handler/general_asset.go` | 通用资产搜索接入 | Modify |
| `internal/handler/intangible_asset.go` | 无形资产搜索接入 | Modify |
| `internal/handler/admin_asset.go` | 行政资产搜索接入 | Modify |
| `internal/handler/open_api.go` | 开放接口搜索接入 | Modify |
| `internal/handler/open_api_ext.go` | 开放扩展接口搜索接入 | Modify |
| `internal/handler/user.go` | 用户/人员列表搜索接入 | Modify |
| `internal/handler/supplier.go` | 供应商搜索接入 | Modify |
| `internal/handler/chat.go` | 聊天记录搜索接入 | Modify |
| `internal/handler/workflow.go` | 工作流待办关键词搜索接入 | Modify |
| `internal/handler/admin.go` | 后台日志类搜索接入 | Modify |
| `internal/handler/search_misc_test.go` | 用户、供应商、聊天、日志等代表性排序测试 | Create |

---

### Task 1: 建立统一搜索层基础能力（TDD）

**Files:**
- Create: `internal/searchx/searchx.go`
- Test: `internal/searchx/searchx_test.go`

- [ ] **Step 1: 写标准化与别名扩展失败测试**

在 `internal/searchx/searchx_test.go` 新建：

```go
package searchx

import "testing"

func TestNormalizeKeyword_TrimsCompactsAndSplits(t *testing.T) {
	kw := NormalizeKeyword(" ThinkPad   X1  张三 ")
	if kw.Raw != " ThinkPad   X1  张三 " {
		t.Fatalf("raw mismatch: %#v", kw)
	}
	if kw.Compact != "ThinkPad X1 张三" {
		t.Fatalf("compact mismatch: %#v", kw)
	}
	if kw.Lower != "thinkpad x1 张三" {
		t.Fatalf("lower mismatch: %#v", kw)
	}
	if len(kw.Terms) != 3 || kw.Terms[0] != "ThinkPad" || kw.Terms[2] != "张三" {
		t.Fatalf("terms mismatch: %#v", kw.Terms)
	}
}

func TestExpandAliases_PreservesOriginalAndAddsMappedValues(t *testing.T) {
	spec := SearchSpec{
		AliasResolvers: []AliasResolver{
			func(kw NormalizedKeyword) []string {
				if kw.Compact == "闲置" {
					return []string{"idle"}
				}
				return nil
			},
		},
	}
	expanded := ExpandAliases(spec, NormalizeKeyword("闲置"))
	if len(expanded.Terms) == 0 || expanded.Terms[0] != "闲置" {
		t.Fatalf("expected original term preserved: %#v", expanded.Terms)
	}
	found := false
	for _, v := range expanded.ExtraTerms {
		if v == "idle" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected alias idle in extra terms: %#v", expanded.ExtraTerms)
	}
}
```

- [ ] **Step 2: 写排序 SQL 生成失败测试**

在同一测试文件追加：

```go
func TestBuildKeywordRank_PrioritizesExactPrefixCoreAndWeakFields(t *testing.T) {
	spec := SearchSpec{
		ExactFields:  []FieldSpec{{Expr: "it_assets.asset_no", Weight: 1000}},
		PrefixFields: []FieldSpec{{Expr: "it_assets.asset_no", Weight: 300}},
		CoreFields:   []FieldSpec{{Expr: "it_assets.name", Weight: 120}},
		WeakFields:   []FieldSpec{{Expr: "it_assets.specifications", Weight: 20}},
		StableOrder:  "it_assets.updated_at DESC, it_assets.id DESC",
	}
	rank := BuildKeywordRank(spec, ExpandAliases(spec, NormalizeKeyword("TH-001")))
	if rank.OrderSQL == "" {
		t.Fatalf("expected non-empty order sql")
	}
	if len(rank.Args) == 0 {
		t.Fatalf("expected bound args")
	}
}
```

- [ ] **Step 3: 运行测试，确认失败**

Run: `go test ./internal/searchx -v`
Expected: FAIL，提示 `undefined: NormalizeKeyword` / `undefined: SearchSpec` 等。

- [ ] **Step 4: 实现统一搜索基础结构**

在 `internal/searchx/searchx.go` 新建：

```go
package searchx

import "strings"

type NormalizedKeyword struct {
	Raw     string
	Compact string
	Lower   string
	Terms   []string
}

type FieldSpec struct {
	Expr   string
	Weight int
}

type AliasResolver func(NormalizedKeyword) []string

type SearchSpec struct {
	ExactFields    []FieldSpec
	PrefixFields   []FieldSpec
	CoreFields     []FieldSpec
	WeakFields     []FieldSpec
	AliasResolvers []AliasResolver
	StableOrder    string
}

type ExpandedKeyword struct {
	Keyword    NormalizedKeyword
	Terms      []string
	ExtraTerms []string
}

type KeywordRank struct {
	WhereSQL string
	OrderSQL string
	Args     []interface{}
}

func NormalizeKeyword(input string) NormalizedKeyword {
	compact := strings.Join(strings.Fields(strings.TrimSpace(input)), " ")
	lower := strings.ToLower(compact)
	terms := []string{}
	if compact != "" {
		terms = strings.Fields(compact)
	}
	return NormalizedKeyword{
		Raw:     input,
		Compact: compact,
		Lower:   lower,
		Terms:   terms,
	}
}

func ExpandAliases(spec SearchSpec, kw NormalizedKeyword) ExpandedKeyword {
	extra := []string{}
	for _, resolver := range spec.AliasResolvers {
		extra = append(extra, resolver(kw)...)
	}
	return ExpandedKeyword{
		Keyword:    kw,
		Terms:      append([]string{}, kw.Terms...),
		ExtraTerms: extra,
	}
}
```

- [ ] **Step 5: 实现基础排序构建**

继续在 `internal/searchx/searchx.go` 追加：

```go
func BuildKeywordRank(spec SearchSpec, expanded ExpandedKeyword) KeywordRank {
	if expanded.Keyword.Compact == "" {
		return KeywordRank{}
	}
	var orderParts []string
	args := make([]interface{}, 0, 16)

	for _, field := range spec.ExactFields {
		orderParts = append(orderParts, "CASE WHEN "+field.Expr+" = ? THEN "+itoa(field.Weight)+" ELSE 0 END")
		args = append(args, expanded.Keyword.Compact)
	}
	for _, field := range spec.PrefixFields {
		orderParts = append(orderParts, "CASE WHEN "+field.Expr+" LIKE ? THEN "+itoa(field.Weight)+" ELSE 0 END")
		args = append(args, expanded.Keyword.Compact+"%")
	}
	for _, field := range spec.CoreFields {
		orderParts = append(orderParts, "CASE WHEN "+field.Expr+" LIKE ? THEN "+itoa(field.Weight)+" ELSE 0 END")
		args = append(args, "%"+expanded.Keyword.Compact+"%")
	}
	for _, field := range spec.WeakFields {
		orderParts = append(orderParts, "CASE WHEN "+field.Expr+" LIKE ? THEN "+itoa(field.Weight)+" ELSE 0 END")
		args = append(args, "%"+expanded.Keyword.Compact+"%")
	}
	orderSQL := "(" + strings.Join(orderParts, " + ") + ") DESC"
	if spec.StableOrder != "" {
		orderSQL += ", " + spec.StableOrder
	}
	return KeywordRank{OrderSQL: orderSQL, Args: args}
}
```

再补一个最小辅助函数：

```go
func itoa(v int) string { return strconv.Itoa(v) }
```

并补 `strconv` import。

- [ ] **Step 6: 实现召回条件构建与 GORM 接口**

继续在 `internal/searchx/searchx.go` 追加：

```go
func ApplyKeywordSearch(query *gorm.DB, spec SearchSpec, raw string) *gorm.DB {
	kw := NormalizeKeyword(raw)
	if kw.Compact == "" {
		return query
	}
	expanded := ExpandAliases(spec, kw)
	rank := BuildKeywordRank(spec, expanded)
	whereSQL, whereArgs := buildRecallWhere(spec, expanded)
	if whereSQL != "" {
		query = query.Where(whereSQL, whereArgs...)
	}
	if rank.OrderSQL != "" {
		query = query.Order(clause.Expr{SQL: rank.OrderSQL, Vars: rank.Args})
	}
	return query
}
```

再实现 `buildRecallWhere`，至少覆盖：
- 整串关键词在 `CoreFields`/`WeakFields` 中的 `%LIKE%`
- 所有 `ExtraTerms` 也参与召回
- 空关键词直接返回空条件

- [ ] **Step 7: 运行测试，确认通过**

Run: `go test ./internal/searchx -v`
Expected: PASS。

- [ ] **Step 8: Commit**

```bash
git add internal/searchx/searchx.go internal/searchx/searchx_test.go
git commit -m "feat(search): add shared keyword normalization and ranking layer"
```

---

### Task 2: 接入 IT 资产列表与资产工具接口（TDD）

**Files:**
- Modify: `internal/handler/asset.go`
- Modify: `internal/handler/tool_api.go`
- Test: `internal/handler/asset_search_test.go`

- [ ] **Step 1: 写 IT 资产搜索排序失败测试**

在 `internal/handler/asset_search_test.go` 新建：

```go
package handler

import "testing"

func TestBuildITAssetSearchSpec_ExactAssetNoBeatsDescriptionMatch(t *testing.T) {
	spec := buildITAssetSearchSpec()
	if len(spec.ExactFields) == 0 {
		t.Fatalf("expected exact fields")
	}
	if spec.ExactFields[0].Expr != "it_assets.asset_no" {
		t.Fatalf("unexpected first exact field: %#v", spec.ExactFields[0])
	}
}

func TestResolveAssetSearchAliases_StillSupportsChineseLabels(t *testing.T) {
	cats, statuses := resolveAssetSearchAliases("闲置")
	if len(statuses) == 0 {
		t.Fatalf("expected status aliases for 闲置, got cats=%#v statuses=%#v", cats, statuses)
	}
}
```

- [ ] **Step 2: 写工具接口复用失败测试**

在同一文件追加：

```go
func TestBuildToolAssetSearchSpec_MirrorsAssetListCoreFields(t *testing.T) {
	spec := buildITAssetSearchSpec()
	foundName := false
	for _, field := range spec.CoreFields {
		if field.Expr == "it_assets.name" {
			foundName = true
		}
	}
	if !foundName {
		t.Fatalf("expected it_assets.name in core fields: %#v", spec.CoreFields)
	}
}
```

- [ ] **Step 3: 运行测试，确认失败**

Run: `go test ./internal/handler -run 'TestBuildITAssetSearchSpec|TestBuildToolAssetSearchSpec|TestResolveAssetSearchAliases' -v`
Expected: FAIL，提示 `undefined: buildITAssetSearchSpec`。

- [ ] **Step 4: 在 asset handler 中提取搜索规格**

在 `internal/handler/asset.go` 中新增：

```go
func buildITAssetSearchSpec() searchx.SearchSpec {
	return searchx.SearchSpec{
		ExactFields: []searchx.FieldSpec{
			{Expr: "it_assets.asset_no", Weight: 1000},
			{Expr: "it_assets.finance_asset_no", Weight: 900},
			{Expr: "it_assets.purchase_request_no", Weight: 850},
			{Expr: "it_assets.invoice_no", Weight: 800},
		},
		PrefixFields: []searchx.FieldSpec{
			{Expr: "it_assets.asset_no", Weight: 320},
			{Expr: "it_assets.model", Weight: 180},
			{Expr: "it_assets.name", Weight: 160},
		},
		CoreFields: []searchx.FieldSpec{
			{Expr: "it_assets.name", Weight: 140},
			{Expr: "it_assets.brand", Weight: 120},
			{Expr: "it_assets.model", Weight: 120},
			{Expr: "it_assets.location", Weight: 80},
			{Expr: "ru.real_name", Weight: 90},
			{Expr: "ru.username", Weight: 90},
			{Expr: "rd.name", Weight: 70},
			{Expr: "pu.real_name", Weight: 70},
			{Expr: "pd.name", Weight: 60},
		},
		WeakFields: []searchx.FieldSpec{
			{Expr: "it_assets.specifications", Weight: 20},
		},
		AliasResolvers: []searchx.AliasResolver{
			func(kw searchx.NormalizedKeyword) []string {
				categoryCodes, statusCodes := resolveAssetSearchAliases(kw.Compact)
				return append(categoryCodes, statusCodes...)
			},
		},
		StableOrder: "it_assets.updated_at DESC, it_assets.id DESC",
	}
}
```

- [ ] **Step 5: 用统一搜索层替换资产列表关键词大串 LIKE**

把 `internal/handler/asset.go` 中 `List` 里 `if keyword != "" { ... }` 的大段 OR 查询改成：

```go
	if keyword != "" {
		query = query.
			Joins("LEFT JOIN users ru ON ru.id = it_assets.responsible_user_id").
			Joins("LEFT JOIN departments rd ON rd.id = it_assets.responsible_department_id").
			Joins("LEFT JOIN users pu ON pu.id = it_assets.pending_user_id").
			Joins("LEFT JOIN departments pd ON pd.id = it_assets.pending_department_id")

		var exactAssetNoCount int64
		model.DB.Model(&model.ITAsset{}).Where("asset_no = ?", keyword).Count(&exactAssetNoCount)
		if exactAssetNoCount > 0 {
			query = query.Where("it_assets.asset_no = ?", keyword)
		} else {
			query = searchx.ApplyKeywordSearch(query, buildITAssetSearchSpec(), keyword)
		}
	}
```

- [ ] **Step 6: 用同一规格替换工具接口资产搜索**

把 `internal/handler/tool_api.go` 中 `buildToolAssetQuery` 的关键词搜索段改成：

```go
	if keyword != "" {
		query = query.
			Joins("LEFT JOIN users ru ON ru.id = it_assets.responsible_user_id").
			Joins("LEFT JOIN departments rd ON rd.id = it_assets.responsible_department_id").
			Joins("LEFT JOIN users pu ON pu.id = it_assets.pending_user_id").
			Joins("LEFT JOIN departments pd ON pd.id = it_assets.pending_department_id")
		query = searchx.ApplyKeywordSearch(query, buildITAssetSearchSpec(), keyword)
	}
```

- [ ] **Step 7: 运行定向测试**

Run: `go test ./internal/handler -run 'TestBuildITAssetSearchSpec|TestBuildToolAssetSearchSpec|TestResolveAssetSearchAliases' -v`
Expected: PASS。

- [ ] **Step 8: 运行资产相关回归**

Run: `go test ./internal/handler -run 'TestApplyITAssetDateFilter|TestAllocate|TestCompleteTransferWorkflow' -v`
Expected: PASS。

- [ ] **Step 9: Commit**

```bash
git add internal/handler/asset.go internal/handler/tool_api.go internal/handler/asset_search_test.go
git commit -m "feat(search): unify IT asset keyword ranking"
```

---

### Task 3: 接入其他资产模块与开放资产接口

**Files:**
- Modify: `internal/handler/general_asset.go`
- Modify: `internal/handler/intangible_asset.go`
- Modify: `internal/handler/admin_asset.go`
- Modify: `internal/handler/open_api.go`
- Modify: `internal/handler/open_api_ext.go`
- Test: `internal/handler/search_misc_test.go`

- [ ] **Step 1: 写实体型资产搜索规格失败测试**

在 `internal/handler/search_misc_test.go` 新建：

```go
package handler

import "testing"

func TestBuildGeneralAssetSearchSpec_HasNameAndModelPriority(t *testing.T) {
	spec := buildGeneralAssetSearchSpec()
	if len(spec.CoreFields) == 0 {
		t.Fatalf("expected core fields")
	}
}

func TestBuildIntangibleAssetSearchSpec_HasAssetNoExactField(t *testing.T) {
	spec := buildIntangibleAssetSearchSpec()
	if len(spec.ExactFields) == 0 {
		t.Fatalf("expected exact fields")
	}
}
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `go test ./internal/handler -run 'TestBuildGeneralAssetSearchSpec|TestBuildIntangibleAssetSearchSpec' -v`
Expected: FAIL，提示 `undefined`。

- [ ] **Step 3: 为各资产模块增加搜索规格函数**

分别新增：
- `buildGeneralAssetSearchSpec()`
- `buildIntangibleAssetSearchSpec()`
- `buildAdminAssetSearchSpec()`

核心代码模式：

```go
func buildIntangibleAssetSearchSpec() searchx.SearchSpec {
	return searchx.SearchSpec{
		ExactFields: []searchx.FieldSpec{
			{Expr: "asset_no", Weight: 1000},
			{Expr: "license_key", Weight: 900},
			{Expr: "registration_no", Weight: 850},
		},
		PrefixFields: []searchx.FieldSpec{
			{Expr: "asset_no", Weight: 280},
			{Expr: "name", Weight: 180},
		},
		CoreFields: []searchx.FieldSpec{
			{Expr: "name", Weight: 140},
			{Expr: "version", Weight: 110},
		},
		WeakFields: []searchx.FieldSpec{
			{Expr: "description", Weight: 20},
		},
		StableOrder: "created_at DESC, id DESC",
	}
}
```

- [ ] **Step 4: 用统一搜索层替换各模块 keyword 段**

将这些 handler 中的 `if keyword != "" { like := ... }` 替换为：

```go
	if keyword != "" {
		query = searchx.ApplyKeywordSearch(query, buildIntangibleAssetSearchSpec(), keyword)
	}
```

对于开放资产接口，同样使用对应资产类型的搜索规格，保持返回协议不变。

- [ ] **Step 5: 运行定向测试**

Run: `go test ./internal/handler -run 'TestBuildGeneralAssetSearchSpec|TestBuildIntangibleAssetSearchSpec' -v`
Expected: PASS。

- [ ] **Step 6: 编译回归**

Run: `go build ./...`
Expected: PASS。

- [ ] **Step 7: Commit**

```bash
git add internal/handler/general_asset.go internal/handler/intangible_asset.go internal/handler/admin_asset.go internal/handler/open_api.go internal/handler/open_api_ext.go internal/handler/search_misc_test.go
git commit -m "feat(search): unify keyword ranking for asset modules"
```

---

### Task 4: 接入用户、供应商、日志、聊天、工作流搜索

**Files:**
- Modify: `internal/handler/user.go`
- Modify: `internal/handler/supplier.go`
- Modify: `internal/handler/chat.go`
- Modify: `internal/handler/workflow.go`
- Modify: `internal/handler/admin.go`
- Modify: `internal/handler/tool_api.go`
- Test: `internal/handler/search_misc_test.go`

- [ ] **Step 1: 写代表性失败测试**

在 `internal/handler/search_misc_test.go` 追加：

```go
func TestBuildUserSearchSpec_PrefersUsernameAndRealName(t *testing.T) {
	spec := buildUserSearchSpec()
	if len(spec.ExactFields) == 0 || len(spec.CoreFields) == 0 {
		t.Fatalf("unexpected empty spec: %#v", spec)
	}
}

func TestBuildSupplierSearchSpec_PrefersNameOverContact(t *testing.T) {
	spec := buildSupplierSearchSpec()
	if len(spec.CoreFields) == 0 {
		t.Fatalf("expected core fields")
	}
}

func TestBuildChatHistorySearchSpec_UsesWeakFieldsForAnswerBody(t *testing.T) {
	spec := buildChatHistorySearchSpec()
	if len(spec.WeakFields) == 0 {
		t.Fatalf("expected weak fields")
	}
}
```

- [ ] **Step 2: 运行测试，确认失败**

Run: `go test ./internal/handler -run 'TestBuildUserSearchSpec|TestBuildSupplierSearchSpec|TestBuildChatHistorySearchSpec' -v`
Expected: FAIL。

- [ ] **Step 3: 实现实体型与长文本型搜索规格**

新增：

```go
func buildUserSearchSpec() searchx.SearchSpec {
	return searchx.SearchSpec{
		ExactFields: []searchx.FieldSpec{
			{Expr: "users.username", Weight: 1000},
		},
		PrefixFields: []searchx.FieldSpec{
			{Expr: "users.username", Weight: 300},
			{Expr: "users.real_name", Weight: 220},
		},
		CoreFields: []searchx.FieldSpec{
			{Expr: "users.real_name", Weight: 180},
			{Expr: "users.username", Weight: 160},
			{Expr: "departments.name", Weight: 90},
		},
		StableOrder: "users.id ASC",
	}
}
```

```go
func buildSupplierSearchSpec() searchx.SearchSpec {
	return searchx.SearchSpec{
		ExactFields: []searchx.FieldSpec{{Expr: "name", Weight: 1000}},
		PrefixFields: []searchx.FieldSpec{{Expr: "name", Weight: 260}},
		CoreFields: []searchx.FieldSpec{
			{Expr: "name", Weight: 180},
			{Expr: "contact", Weight: 90},
		},
		StableOrder: "updated_at DESC, id DESC",
	}
}
```

```go
func buildChatHistorySearchSpec() searchx.SearchSpec {
	return searchx.SearchSpec{
		CoreFields: []searchx.FieldSpec{{Expr: "question", Weight: 120}},
		WeakFields: []searchx.FieldSpec{{Expr: "answer", Weight: 30}},
		StableOrder: "id DESC",
	}
}
```

同理新增工作流、操作日志规格函数，给 `id`、`workflow_id`、`username`、`target_name` 更高权重，`description/detail` 放弱字段。

- [ ] **Step 4: 用统一搜索层替换各 handler 中的 keyword 段**

替换模式：

```go
	if keyword != "" {
		query = searchx.ApplyKeywordSearch(query, buildUserSearchSpec(), keyword)
	}
```

注意：
- `user.go` 需要保留部门 join
- `tool_api.go` 里的 `UsersList`、`SuppliersList`、`OperationLogsList` 分别复用同一规格
- `chat.go` 只调整关键词召回与排序，不改权限
- `workflow.go` 保留现有日期和角色筛选

- [ ] **Step 5: 运行定向测试**

Run: `go test ./internal/handler -run 'TestBuildUserSearchSpec|TestBuildSupplierSearchSpec|TestBuildChatHistorySearchSpec' -v`
Expected: PASS。

- [ ] **Step 6: 运行主要 handler 回归**

Run: `go test ./internal/handler/...`
Expected: PASS；若存在与搜索无关的历史失败，记录失败测试名并确认不是本次引入。

- [ ] **Step 7: Commit**

```bash
git add internal/handler/user.go internal/handler/supplier.go internal/handler/chat.go internal/handler/workflow.go internal/handler/admin.go internal/handler/tool_api.go internal/handler/search_misc_test.go
git commit -m "feat(search): unify keyword ranking for core business lists"
```

---

### Task 5: 完成全量验证与回归记录

**Files:**
- Modify: `docs/superpowers/plans/2026-07-03-unified-search-ranking.md`

- [ ] **Step 1: 运行全量编译与测试**

Run:

```bash
go build ./...
go test ./internal/searchx ./internal/handler/...
```

Expected: PASS。

- [ ] **Step 2: 手动验证主要页面**

按下面顺序手动验证：

1. `/assets`
   - 搜精确资产编号，应把该资产排第一
   - 搜编号前缀，应优先返回同前缀资产
   - 搜 `ThinkPad 张三`，同时命中资产名与责任人的记录应排前
2. 用户/人员
   - 搜用户名精确值，应排在同名描述命中前
3. 供应商
   - 搜供应商名，应排在联系人描述命中前
4. 聊天记录/日志
   - 搜长文本关键词仍可召回，但编号/用户名类命中排前

- [ ] **Step 3: 在计划文件末尾记录验证结果**

在本文件末尾追加：

```md
## Verification Notes

- `go build ./...`: PASS
- `go test ./internal/searchx ./internal/handler/...`: PASS
- Manual `/assets` exact asset no ranking: PASS
- Manual user/supplier/chat/log keyword ranking checks: PASS
```

- [ ] **Step 4: Commit**

```bash
git add docs/superpowers/plans/2026-07-03-unified-search-ranking.md
git commit -m "docs(search): record unified search verification results"
```
