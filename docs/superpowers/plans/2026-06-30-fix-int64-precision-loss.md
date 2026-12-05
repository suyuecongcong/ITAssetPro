# 修复 int64 大整数精度丢失 Bug 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 彻底修复系统内雪花 ID（~2e18，>2^53）被 `float64` 处理导致的精度丢失 bug，止血新数据 + 还原历史脏数据，让资产归属、工作流、逾期通知恢复正确。

**Architecture:** 从 HTTP 入口（Gin `EnableDecoderUseNumber`）→ 存储（`FormData.Scan` 改 `UseNumber`）→ 读取（统一 `toInt64Value` 支持 `json.Number`）→ 断言层（改造 `.(float64)` 取 ID 的断言）四层精确处理 `json.Number`；历史数据用未被污染的 DB int64 列（`handler_id`/`initiator_id`）作旁路还原。

**Tech Stack:** Go + Gin + GORM + SQLite；测试用标准库 `testing` + 内存 SQLite。

---

## 背景与根因（执行者必读）

系统用 `map[string]interface{}`（`FormData` 类型）承载 JSON。Go 标准库 `json.Unmarshal` 默认把所有 JSON 数字解码成 `float64`。雪花 ID（约 1.5e18~2.07e18）远超 `float64` 精确整数上限 `2^53`（9e15），约 31% 的 ID 末几位被改写（如 `1551179932078374912` → `1551179932078374900`）。

**四层根因：**
1. **HTTP 入口**：`HandleStepRequest.FormData map[string]interface{}`（`internal/handler/workflow.go:5745`）经 `c.ShouldBindJSON`（`workflow.go:6185`）解析，大 ID 变 `float64`。**这是写入时污染的源头**。Gin 默认不开 `UseNumber`。
2. **存储层**：`FormData.Scan`（`internal/model/workflow.go:92`）用 `json.Unmarshal` 无 `UseNumber`，DB 读回时再丢一次精度。
3. **读取层**：`toInt64Value` 的 `workflow.go:2342` 版本**缺 `case json.Number`**；另有 8 处直接 `.(float64)` 断言取 ID（`workflow.go:4053/4192/6840/7491/7727/7731/8330/8336`）。
4. **响应层（次生）**：`FormData` 无自定义 `MarshalJSON`，int64 ID 返回前端时序列化成 JSON 数字，前端 JS 也丢精度，形成"后端→前端→后端"双向污染闭环。

**实际损坏范围（生产库实测）：**
- `workflow_instances.form_data`：`pending_user_id` 87% 损坏、`asset_id` 66% 损坏 —— **100% 可用旁路还原**（无永久丢失）
- `it_assets.responsible_user_id`：18 个坏值，其中 **14 个永久丢失**（无旁路），4 个可还原
- 主键 id（users/it_assets/...）：审计统计的"损坏"实为**易损性**（值不可被 float64 精确表示），DB int64 列存的是精确值，**不批量改主键**

**直接触发用户问题的链路**：employee 工单 `asset_receive` step2 的 `pending_user_id` 在 form_data 里是坏的 → 即使配了 employee 提醒、扫描也跑了，`resolveWorkflowPendingUserIDs`（`todo_notifier.go:1525`）读出的 ID 错了几位 → 通知发错人或查无此人。

---

## 阶段总览

| 阶段 | 目标 | 风险 |
|---|---|---|
| 阶段 0 | 备份数据库与代码 | 无 |
| 阶段 1 | 后端代码止血：新数据不再被污染 | 中（全局解析行为变化，需全量测试） |
| 阶段 2 | 历史数据还原：修 form_data + responsible_user_id | 中（写生产库，必须备份先行） |
| 阶段 3 | 配置调整 + 验证 employee 逾期通知真正送达 | 低 |
| 阶段 4（后续独立计划） | 彻底打破前端闭环：响应层 ID string 化 + 前端 JS | 大，本计划仅列大纲 |

**执行顺序**：阶段 0 → 阶段 1 → 阶段 2 → 阶段 3。阶段 4 单独立项，不阻塞本次。

---

## 阶段 0：备份

### Task 0.1：备份生产数据库与代码

**Files:** 无代码改动

- [ ] **Step 1: 停止应用写入（或确保低峰期），拷贝数据库快照**

```bash
cp /Volumes/date/vs/ITAssetPro/ITAssetPro/data/itassetpro.db /Volumes/date/vs/ITAssetPro/ITAssetPro/data/itassetpro.db.bak.20260630
ls -lh /Volumes/date/vs/ITAssetPro/ITAssetPro/data/itassetpro.db.bak.20260630
```
Expected: 备份文件大小与原库接近（约 20MB）。

- [ ] **Step 2: 确认 git 工作区干净或已 stash，记录当前 commit**

```bash
cd /Volumes/date/vs/ITAssetPro/ITAssetPro
git status
git rev-parse HEAD
```
Expected: 记录 commit hash，便于回滚。

---

## 阶段 1：后端代码止血（防止新数据继续被污染）

> 本阶段所有代码改动后必须跑 `go test ./...` 全量通过，且 `go build ./...` 通过。

### Task 1.1：统一 `toInt64Value`，补 `case json.Number` 分支

**Files:**
- Modify: `internal/handler/workflow.go:2342-2356`（`toInt64Value`）
- Test: `internal/handler/workflow_test.go`（新增）

- [ ] **Step 1: 写失败测试**

在 `internal/handler/workflow_test.go` 末尾追加：

```go
func TestToInt64Value_PreservesLargeSnowflakeID(t *testing.T) {
	big := int64(1551179932078374912) // > 2^53, mod 256 != 0, 会被 float64 改写
	// 模拟 UseNumber 后从 JSON 解析得到的 json.Number
	num := json.Number(strconv.FormatInt(big, 10))
	got := toInt64Value(num)
	if got != big {
		t.Fatalf("json.Number 精度丢失: got %d want %d", got, big)
	}
	// 兼容旧 float64 / int64 / string 路径不回归
	if toInt64Value(float64(60)) != 60 { t.Fatalf("float64 回归") }
	if toInt64Value(int64(60)) != 60 { t.Fatalf("int64 回归") }
	if toInt64Value("60") != 60 { t.Fatalf("string 回归") }
}
```

- [ ] **Step 2: 跑测试，确认失败**

Run: `go test ./internal/handler/ -run TestToInt64Value_PreservesLargeSnowflakeID -v`
Expected: FAIL（当前 `workflow.go` 版本无 `case json.Number`，落到 default 返回 0）。

- [ ] **Step 3: 改 `toInt64Value`，补 json.Number 分支**

`internal/handler/workflow.go:2342-2356` 改为（与 `todo_notifier.go:1947` 对齐）：

```go
func toInt64Value(value interface{}) int64 {
	switch v := value.(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case int32:
		return int64(v)
	case float64:
		return int64(v)
	case float32:
		return int64(v)
	case json.Number:
		id, _ := v.Int64()
		return id
	case string:
		id, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		return id
	}
	return 0
}
```
确认 `encoding/json` 与 `strconv` 已在 import 中（若无则补）。

- [ ] **Step 4: 跑测试，确认通过**

Run: `go test ./internal/handler/ -run TestToInt64Value_PreservesLargeSnowflakeID -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/handler/workflow.go internal/handler/workflow_test.go
git commit -m "fix(workflow): toInt64Value 补 json.Number 分支，修复大整数精度丢失"
```

---

### Task 1.2：新增 `formDataInt64` / `formDataFloat64` 辅助函数

**Files:**
- Modify: `internal/handler/workflow.go`（在 `toInt64Value` 附近新增）
- Test: `internal/handler/workflow_test.go`

- [ ] **Step 1: 写失败测试**

```go
func TestFormDataInt64_And_Float64(t *testing.T) {
	fd := map[string]interface{}{
		"pending_user_id": json.Number("1551179932078374912"),
		"quantity":         json.Number("3"),
		"price":            json.Number("199.5"),
	}
	if got := formDataInt64(fd, "pending_user_id"); got != 1551179932078374912 {
		t.Fatalf("formDataInt64 大 ID 精度丢失: %d", got)
	}
	if got := formDataInt64(nil, "x"); got != 0 { t.Fatalf("nil map 应返回 0") }
	if got := formDataInt64(fd, "missing"); got != 0 { t.Fatalf("缺键应返回 0") }
	if got := formDataFloat64(fd, "price"); got != 199.5 { t.Fatalf("formDataFloat64 price 错: %v", got) }
	if got := formDataFloat64(fd, "quantity"); got != 3 { t.Fatalf("formDataFloat64 quantity 错: %v", got) }
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/handler/ -run TestFormDataInt64_And_Float64 -v`
Expected: FAIL（函数未定义）。

- [ ] **Step 3: 新增两个辅助函数**（`workflow.go`，`toInt64Value` 之后）

```go
// formDataInt64 从 map 安全读取 int64，兼容 json.Number/float64/int64/string。
func formDataInt64(fd map[string]interface{}, key string) int64 {
	if fd == nil {
		return 0
	}
	v, ok := fd[key]
	if !ok {
		return 0
	}
	return toInt64Value(v)
}

// formDataFloat64 从 map 安全读取 float64，兼容 json.Number/float64/int64/string。
// 用于 quantity/price/original_value 等非 ID 数值字段。
func formDataFloat64(fd map[string]interface{}, key string) float64 {
	if fd == nil {
		return 0
	}
	v, ok := fd[key]
	if !ok {
		return 0
	}
	switch val := v.(type) {
	case float64:
		return val
	case float32:
		return float64(val)
	case json.Number:
		f, _ := val.Float64()
		return f
	case int64:
		return float64(val)
	case int:
		return float64(val)
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(val), 64)
		return f
	}
	return 0
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/handler/ -run TestFormDataInt64_And_Float64 -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/handler/workflow.go internal/handler/workflow_test.go
git commit -m "refactor(workflow): 新增 formDataInt64/formDataFloat64 安全取值辅助函数"
```

---

### Task 1.3：改造 8 处 ID 类 `.(float64)` 断言（防 UseNumber 后崩 + 修精度）

> **改造清单**（执行者逐处替换，模式相同：把 `v.(float64)` 取 ID 改为 `toInt64Value(v)`）：

| 行号 | 现状片段 | 改为 |
|---|---|---|
| `workflow.go:4053` | `if f, ok := v.(float64); ok { assetID = int64(f) }` | `assetID = toInt64Value(v)`（配合 `if v != nil`） |
| `workflow.go:4192` | 同上模式取 `asset_id` | `assetID = toInt64Value(v)` |
| `workflow.go:6840` | 同上模式取 `asset_id` | `assetID = toInt64Value(v)` |
| `workflow.go:7491` | 同上模式取 `asset_id` | `assetID = toInt64Value(v)` |
| `workflow.go:7727` | `assignDetail["responsible_user_id"].(float64)` | `toInt64Value(assignDetail["responsible_user_id"])` |
| `workflow.go:7731` | `assignDetail["responsible_department_id"].(float64)` | `toInt64Value(assignDetail["responsible_department_id"])` |
| `workflow.go:8330` | `formData["responsible_user_id"].(float64)` | `toInt64Value(formData["responsible_user_id"])` |
| `workflow.go:8336` | `formData["responsible_department_id"].(float64)` | `toInt64Value(formData["responsible_department_id"])` |

- [ ] **Step 1: 写一个代表性回归测试**（确保 asset_id 大数读取正确）

在 `workflow_test.go`：

```go
func TestToInt64Value_FromFormDataAssetID(t *testing.T) {
	big := int64(1551179932078374912)
	fd := map[string]interface{}{"asset_id": json.Number(strconv.FormatInt(big, 10))}
	if got := formDataInt64(fd, "asset_id"); got != big {
		t.Fatalf("asset_id 精度丢失: %d", got)
	}
}
```

- [ ] **Step 2: 逐处替换**（按上表 8 处，Read 每处上下文确认变量名后用 Edit 替换）

> 执行者注意：每处的 `v`/`assignDetail`/`formData` 变量名与外层逻辑不同，必须先 Read 该行附近 15 行上下文，确认赋值目标变量名（如 `assetID`）与 nil 判断，再替换。**只改这一处断言，不动周围逻辑。**

- [ ] **Step 3: `go build ./...` 确认编译通过**

Run: `go build ./...`
Expected: 无错误。

- [ ] **Step 4: 跑全量 handler 测试**

Run: `go test ./internal/handler/... -v`
Expected: PASS（所有现有测试不回归 + 新测试通过）。

- [ ] **Step 5: Commit**

```bash
git add internal/handler/workflow.go internal/handler/workflow_test.go
git commit -m "fix(workflow): 8 处 asset/责任人 ID 断言改用 toInt64Value，修复精度丢失"
```

---

### Task 1.4：适配非 ID 类 `.(float64)` 断言（防 UseNumber 后崩溃）

> 这些字段是 quantity/price/original_value/depreciation_years/net_value，值小不丢精度，但开启 UseNumber 后 `.(float64)` 会断言失败（json.Number ≠ float64），必须适配。**改造清单：**

| 行号 | 字段 | 改为 |
|---|---|---|
| `workflow.go:5578` | `item["quantity"]` | `int64(formDataFloat64(item, "quantity"))` 或保持数量语义 |
| `workflow.go:7611` | `assetData["quantity"]` | `formDataFloat64(assetData, "quantity")` |
| `workflow.go:7660` | `assetData["quantity"]` | `formDataFloat64(assetData, "quantity")` |
| `workflow.go:7663` | `assetData["price"]` | `formDataFloat64(assetData, "price")` |
| `workflow.go:7742` | `financeDetail["original_value"]` | `formDataFloat64(financeDetail, "original_value")` |
| `workflow.go:7745` | `financeDetail["depreciation_years"]` | `formDataFloat64(financeDetail, "depreciation_years")` |
| `workflow.go:7748` | `financeDetail["net_value"]` | `formDataFloat64(financeDetail, "net_value")` |
| `workflow.go:7987` | `assetData["quantity"]` | `formDataFloat64(assetData, "quantity")` |
| `workflow.go:8025` | `assetData["quantity"]` | `formDataFloat64(assetData, "quantity")` |
| `workflow.go:8028` | `assetData["price"]` | `formDataFloat64(assetData, "price")` |
| `workflow.go:8347` | `formData["original_value"]` | `formDataFloat64(formData, "original_value")` |
| `workflow.go:8352` | `formData["depreciation_years"]` | `formDataFloat64(formData, "depreciation_years")` |
| `workflow.go:8357` | `formData["net_value"]` | `formDataFloat64(formData, "net_value")` |
| `workflow.go:8682` | `financeDetail["original_value"]` | `formDataFloat64(financeDetail, "original_value")` |
| `workflow.go:8687` | `financeDetail["depreciation_years"]` | `formDataFloat64(financeDetail, "depreciation_years")` |
| `workflow.go:8693` | `financeDetail["net_value"]` | `formDataFloat64(financeDetail, "net_value")` |
| `general_asset_workflow.go:136` | `item["quantity"]` | `formDataFloat64(item, "quantity")` |
| `asset.go:3182` | `getStr` 内 `v.(float64)` | 增 `case json.Number`: `return strings.TrimSpace(v.String())` |

- [ ] **Step 1: 逐处替换**（按上表，每处先 Read 上下文确认赋值目标与类型，quantity 若需 int 则用 `int64(formDataFloat64(...))`）

- [ ] **Step 2: `go build ./...` + `go test ./internal/handler/... -v`**

Expected: 编译通过 + 所有测试通过。

- [ ] **Step 3: Commit**

```bash
git add internal/handler/workflow.go internal/handler/general_asset_workflow.go internal/handler/asset.go
git commit -m "fix(workflow): 非 ID 数值断言适配 json.Number，防止 UseNumber 后崩溃"
```

---

### Task 1.5：`FormData.Scan` 改用 `UseNumber`

**Files:**
- Modify: `internal/model/workflow.go:80-93`（`FormData.Scan`）
- Test: `internal/model/workflow_test.go`（若无则新建）

- [ ] **Step 1: 写失败测试**

```go
func TestFormData_Scan_PreservesLargeInt64(t *testing.T) {
	big := int64(1551179932078374912)
	src := []byte(`{"pending_user_id":` + strconv.FormatInt(big, 10) + `}`)
	var fd model.FormData
	if err := fd.Scan(src); err != nil { t.Fatalf("Scan err: %v", err) }
	num, ok := fd["pending_user_id"].(json.Number)
	if !ok { t.Fatalf("期望 json.Number，实际 %T", fd["pending_user_id"]) }
	got, _ := num.Int64()
	if got != big { t.Fatalf("精度丢失: got %d want %d", got, big) }
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/model/ -run TestFormData_Scan_PreservesLargeInt64 -v`
Expected: FAIL（当前 Scan 用 json.Unmarshal，值是 float64）。

- [ ] **Step 3: 改 `FormData.Scan`**

`internal/model/workflow.go:92` 的 `return json.Unmarshal(bytes, f)` 改为：

```go
func (f *FormData) Scan(value interface{}) error {
	if value == nil {
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		str, ok := value.(string)
		if !ok {
			return nil
		}
		bytes = []byte(str)
	}
	decoder := json.NewDecoder(bytes.NewReader(bytes))
	decoder.UseNumber()
	return decoder.Decode(f)
}
```
确认 `bytes`（标准库 `bytes`）已在 import。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/model/ -run TestFormData_Scan_PreservesLargeInt64 -v`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/model/workflow.go internal/model/workflow_test.go
git commit -m "fix(model): FormData.Scan 改用 UseNumber，从 DB 读回大整数不丢精度"
```

---

### Task 1.6：HTTP 入口止血（Gin `EnableDecoderUseNumber`）

**Files:**
- Modify: `main.go`（Gin 引擎初始化处，约 `main.go:170`）

- [ ] **Step 1: 确认 Gin 版本支持 `EnableDecoderUseNumber`**

Run: `grep "gin-gonic/gin" go.mod`
Expected: Gin >= 1.7.0（该全局开关自 1.7 起支持）。若版本更低，**停止本 Task**，改用 Task 1.6 备选。

- [ ] **Step 2: 在 Gin 引擎创建前开启 UseNumber**

在 `main.go` 创建引擎（`r := gin.Default()`）**之前**插入：

```go
import "github.com/gin-gonic/gin/binding"

// 在 r := gin.Default() 之前：
binding.EnableDecoderUseNumber = true
```

> **原理**：开启后所有 `ShouldBindJSON` 把 JSON 数字解析成 `json.Number`（精确），只有解码到 `interface{}`（如 `HandleStepRequest.FormData`）时生效；解码到具体 `int64`/`FlexInt64` 字段不受影响（它们各自精确解析）。这一行从源头堵住新数据被 `float64` 污染。

- [ ] **Step 3: 写端到端验证测试**（模拟前端提交大 ID 的 HandleStep 请求）

在 `internal/handler/workflow_test.go`：

```go
// 模拟 HTTP body: {"action":"approve","form_data":{"pending_user_id":1551179932078374912}}
func TestHandleStep_BigIDNotCorrupted(t *testing.T) {
	big := int64(1551179932078374912)
	body := fmt.Sprintf(`{"action":"approve","form_data":{"pending_user_id":%d}}`, big)
	var req HandleStepRequest
	// 用 binding 解析（模拟 Gin ShouldBindJSON + EnableDecoderUseNumber）
	dec := json.NewDecoder(strings.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil { t.Fatalf("decode: %v", err) }
	got := toInt64Value(req.FormData["pending_user_id"])
	if got != big { t.Fatalf("入口大 ID 被污染: got %d want %d", got, big) }
}
```

- [ ] **Step 4: `go build ./...` + 全量测试**

Run: `go build ./... && go test ./... `
Expected: 全部 PASS。**若有任何测试因 UseNumber 失败，回到 Task 1.3/1.4 排查遗漏的断言。**

- [ ] **Step 5: Commit**

```bash
git add main.go internal/handler/workflow_test.go
git commit -m "fix(main): 开启 Gin EnableDecoderUseNumber，从 HTTP 入口杜绝大整数精度丢失"
```

---

## 阶段 2：历史数据还原（写生产库，必须阶段 0 备份先行）

> 本阶段用 SQL UPDATE 修复已污染数据。**每步先 SELECT 核对，再 UPDATE，UPDATE 后再 SELECT 验证。** 所有操作在备份存在的前提下进行。

### Task 2.1：核实主键是否实际损坏（澄清审计疑点）

**Files:** 无代码改动，纯查询

- [ ] **Step 1: 抽样核实主键 id 是否被实际改写**

```bash
sqlite3 /Volumes/date/vs/ITAssetPro/ITAssetPro/data/itassetpro.db <<'SQL'
-- it_assets.id 与引用它的 it_asset_flows.asset_id 是否一致（若主键坏，外键关联会断）
SELECT COUNT(*) AS orphan_flows
FROM it_asset_flows f
LEFT JOIN it_assets a ON f.asset_id = a.id
WHERE a.id IS NULL;
-- 反向：资产是否被流水引用
SELECT COUNT(*) AS assets_without_flow FROM it_assets a
WHERE NOT EXISTS (SELECT 1 FROM it_asset_flows f WHERE f.asset_id = a.id);
SQL
```

- [ ] **Step 2: 记录结论**

Expected: 若 `orphan_flows` 很大 → 主键确实损坏（需评估，但**本计划不改主键**，记录为已知问题）；若接近 0 → 主键未实际损坏（审计的"34%"是易损性误报，确认不修主键）。

- [ ] **Step 3: 不改主键，在结果里注明**（主键改动风险极高，需单独立项评估）

---

### Task 2.2：修复 `workflow_instances.form_data` 中的坏 ID（100% 可还原）

**Files:** 数据修复脚本 `scripts/fix_workflow_formdata_ids.sql`（新建）

> **还原策略**（按可信度优先级）：`workflow_steps.handler_id`（同 instance 最后一个非空 handler）> `workflow_instances.initiator_id` > `it_assets.responsible_user_id`（按 business_id）> `it_asset_flows.to_user_id`（同 business_id 最近流水）。

- [ ] **Step 1: 生成"待修复 + 旁路候选"清单，人工抽查**

用审计脚本 `/tmp/audit_wf_bypass.csv`（166 行）核对，或重跑：

```bash
python3 /tmp/audit_wf_bypass.py  # 若脚本不存在，由执行者参考审计逻辑重写：对每个 form_data 含 pending_user_id 的 instance，判断 roundtrip 是否变，并查旁路候选
```

Expected: 输出每个待修 instance 的 id、坏值、推荐还原值、旁路来源。

- [ ] **Step 2: 抽查 10 条，人工确认还原值合理**（如 handler_id 对应的用户确实是该工单的待办人）

- [ ] **Step 3: 写修复 SQL（事务包裹）**

`scripts/fix_workflow_formdata_ids.sql`：

```sql
-- 逐条 UPDATE，每条用 json_set 精确替换 pending_user_id
-- 示例模板（实际值由 Step 1 清单生成）：
BEGIN;
-- 对每个 instance_id：
-- UPDATE workflow_instances
--   SET form_data = json_set(form_data, '$.pending_user_id', <还原值>)
--   WHERE id = '<instance_id>';
-- UPDATE workflow_instances
--   SET form_data = json_set(form_data, '$.asset_id', <还原值>)
--   WHERE id = '<instance_id>';   -- asset_id 用 business_id 或流水旁路还原
COMMIT;
```

> 执行者：根据 Step 1 清单，把每条 UPDATE 填入实际 instance_id 与还原值。**asset_id 还原**：用 `workflow_instances.business_id`（DB int64 列，精确）直接覆盖 `$.asset_id`。

- [ ] **Step 4: 执行前先在备份库上验证**

```bash
cp data/itassetpro.db /tmp/test_fix.db
sqlite3 /tmp/test_fix.db < scripts/fix_workflow_formdata_ids.sql
# 重跑审计，确认 form_data 坏值降为 0
python3 /tmp/audit_corruption.py /tmp/test_fix.db
```
Expected: 修复后 `pending_user_id` 坏值 = 0。

- [ ] **Step 5: 在生产库执行**

```bash
sqlite3 data/itassetpro.db < scripts/fix_workflow_formdata_ids.sql
python3 /tmp/audit_corruption.py data/itassetpro.db
```
Expected: `workflow_instances.form_data` 各 ID 字段坏值 = 0。

---

### Task 2.3：修复 `it_assets.responsible_user_id`（4 条可还原 + 14 条标记待盘点）

**Files:** 数据修复脚本 `scripts/fix_asset_responsible.sql`（新建）

- [ ] **Step 1: 列出 18 个坏/孤儿 responsible_user_id 及旁路**

参考 `/tmp/audit_asset_responsible.csv`。区分：4 个有 `it_asset_flows.to_user_id` 旁路（可自动修），14 个无旁路（永久丢失）。

- [ ] **Step 2: 对 4 个有旁路的，写 UPDATE（事务包裹）**

`scripts/fix_asset_responsible.sql`：

```sql
BEGIN;
-- 对每个有旁路的 asset_id：
-- UPDATE it_assets SET responsible_user_id = <最近一次 asset_flows.to_user_id>
--   WHERE id = <asset_id>;
COMMIT;
```

- [ ] **Step 3: 对 14 个无旁路的，标记为"待盘点确认"（不臆造归属）**

```sql
-- 不清空（清空会影响在途盘点），改为加备注或登记到待办清单：
-- 建议生成一份 CSV 交给盘点组人工核对，核对后再单独 UPDATE。
-- 本计划只生成清单，不自动改这 14 条。
```

执行者：把 14 条导出为 `scripts/pending_asset_responsible_review.csv`（asset_id, 当前坏值, 资产编号），交用户/盘点组处理。

- [ ] **Step 4: 备份库验证 → 生产库执行（4 条）**

```bash
sqlite3 /tmp/test_fix.db < scripts/fix_asset_responsible.sql
python3 /tmp/audit_recovery.py /tmp/test_fix.db  # 确认只剩 14 条无旁路
sqlite3 data/itassetpro.db < scripts/fix_asset_responsible.sql
```

---

## 阶段 3：配置调整 + 验证 employee 逾期通知

### Task 3.1：把逾期提醒扫描间隔从 1440 调到 60 分钟

**Files:** 一条 SQL（或后台 UI 操作）

- [ ] **Step 1: 调整 interval_minutes**

```bash
sqlite3 data/itassetpro.db "UPDATE todo_notification_settings SET interval_minutes=60 WHERE trigger_type='overdue' AND enabled=1;"
sqlite3 data/itassetpro.db "SELECT id, interval_minutes, overdue_minutes, target_roles, last_run_at FROM todo_notification_settings WHERE trigger_type='overdue';"
```
Expected: interval_minutes=60。> 或让用户在 `/admin/notifications` 后台把"检查间隔"改成 60 保存。

- [ ] **Step 2: 把 last_run_at 回拨到 1 小时前，让下一次扫描尽快生效**

```bash
sqlite3 data/itassetpro.db "UPDATE todo_notification_settings SET last_run_at=datetime('now','-1 hour') WHERE trigger_type='overdue' AND enabled=1;"
```

---

### Task 3.2：验证 employee 逾期通知发给正确的人

**Files:** 无代码改动，端到端验证

- [ ] **Step 1: 重启应用，加载阶段 1 修复后的代码**

由用户重启服务（`! <重启命令>` 或用户自行重启）。

- [ ] **Step 2: 等待下一次扫描（≤60 分钟），查 notification_logs**

```bash
sqlite3 data/itassetpro.db "SELECT id, entity_id, recipients, status, error_msg, created_at FROM notification_logs WHERE trigger_type='overdue' ORDER BY id DESC LIMIT 20;"
```
Expected: 出现 `role='employee'`（或 recipients 是真实员工企微）的 success 记录。

- [ ] **Step 3: 确认收件人 ID 与工单真实 pending_user 一致**

核对：日志里的 recipients 对应的 user_id，等于 `workflow_instances.form_data` 修复后的 `pending_user_id`（精确值），且该 user 在 `wx_users` 已绑定。

- [ ] **Step 4: 抽查一个 employee 工单，确认待办列表正常显示**

用真实员工账号登录，看 `/workflow/pending` 是否能看到本该属于他的领用确认工单。

---

## 阶段 4：彻底打破前端闭环（后续独立计划，本计划仅大纲）

> 阶段 1 的 `EnableDecoderUseNumber` 已能止血"前端提交精确 JSON 数字"的情况。但响应层若不 string 化，前端 JS 拿到大 ID 仍丢精度，若前端把丢精度的 ID 回写，闭环仍在。彻底方案（单独立项）：
- 给 `FormData` 加自定义 `MarshalJSON`，把已知 ID 字段序列化成 JSON string（参考已有 `created_asset_ids` 用 `int64SliceToStringSlice` 转 string 的 workaround：`workflow.go:276-284`）
- 前端 JS：所有大 ID 字段用 String 处理（提交 JSON 时加引号、内部不做 Number 运算）
- 主键损坏核实与处置（若 Task 2.1 证实主键实际损坏）

---

## Self-Review（已自检）

1. **Spec 覆盖**：用户问题"逾期待办没提醒" → 阶段 1（代码精确）+ 阶段 2（还原坏 form_data）+ 阶段 3（配置+验证）完整覆盖。精度 bug 四层根因（入口/Scan/断言/响应）在阶段 1 覆盖前三层，响应层列入阶段 4。
2. **占位符扫描**：断言改造用完整清单表 + 代表性代码，非"TODO"；数据修复 SQL 给出模板 + 明确"由清单生成实际值"的指令。
3. **类型一致**：`toInt64Value`/`formDataInt64`/`formDataFloat64` 签名在 Task 1.1/1.2 定义，后续 Task 引用一致；`json.Number` 分支在两处 toInt64Value 对齐。

## 风险与回滚

- **阶段 1 最大风险**：`EnableDecoderUseNumber` 全局生效，若有遗漏的 `.(float64)` 断言（Task 1.3/1.4 清单之外）会在运行时返回 false（不 panic，但取值变零值）。**缓解**：Task 1.6 Step 4 全量 `go test` + 部署后观察日志。回滚：`git revert` 阶段 1 的 commit。
- **阶段 2 最大风险**：误改 form_data / responsible_user_id。**缓解**：必须先备份（阶段 0），先在 `/tmp/test_fix.db` 验证再上生产。回滚：`cp data/itassetpro.db.bak.20260630 data/itassetpro.db`。
- **14 条永久丢失的 responsible_user_id**：不臆造，交盘点组人工核对。
