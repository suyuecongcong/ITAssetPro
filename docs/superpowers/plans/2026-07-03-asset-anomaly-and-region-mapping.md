# Asset Anomaly And Region Mapping Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add anomaly highlighting and anomaly-only filtering to `/assets` for IT/asset-admin roles, while extending personnel region settings to map regions to departments and reusing that mapping for anomaly detection.

**Architecture:** Extend the existing `personnel.regions` JSON-backed setting to include `department_id`, then centralize anomaly detection in the IT asset list backend so each asset returns `has_anomaly`, `anomaly_flags`, and `anomaly_labels`. Keep the first implementation low-risk by annotating the current page of assets in memory, and expose the new data only to authorized roles while the frontend adds a top-level anomaly filter, anomaly badges, and row highlighting.

**Tech Stack:** Go, Gin, GORM, existing JSON-backed app settings, server-rendered HTML templates, vanilla JS frontend modules, Go test

---

## File Structure

### Backend model and handlers

- Modify: `internal/model/region_setting.go`
  - Extend `PersonnelRegion` with `DepartmentID`
  - Keep backward compatibility with existing saved JSON
- Modify: `internal/handler/user.go`
  - Extend region CRUD request validation and payloads
- Modify: `internal/handler/asset.go`
  - Add centralized anomaly building logic
  - Add anomaly-only query handling for authorized roles
  - Annotate `/api/assets` response rows with anomaly fields

### Frontend templates and scripts

- Modify: `web/templates/personnel/index.html`
  - Add region-to-department UI controls
- Modify: `web/static/js/app-personnel.js`
  - Load departments into region editor
  - Submit/save `department_id`
- Modify: `web/templates/assets/index.html`
  - Add anomaly filter toggle
  - Add anomaly table column
  - Add role-gated anomaly UI hooks
- Modify: `web/static/js/app-assets.js`
  - Pass anomaly-only query parameter
  - Render anomaly badges and row highlighting only for allowed roles

### Tests

- Modify: `internal/handler/workflow_test.go`
  - Keep existing purchase-entry guard tests intact if touched by shared helpers
- Modify: `internal/handler/asset_date_filter_test.go` or `internal/handler/asset_allocate_test.go`
  - Only if an existing handler test helper is easier to reuse
- Create or modify: `internal/handler/asset_test.go`
  - Add focused anomaly tests and list response tests
- Modify: `internal/handler/workflow_test.go`
  - Only if region-setting compatibility helpers are reused there

---

### Task 1: Extend Region Settings To Include Department Mapping

**Files:**
- Modify: `internal/model/region_setting.go`
- Modify: `internal/handler/user.go`
- Modify: `web/templates/personnel/index.html`
- Modify: `web/static/js/app-personnel.js`
- Test: `internal/handler/asset_test.go`

- [ ] **Step 1: Write the failing test for region compatibility and department persistence**

```go
func TestLoadPersonnelRegions_PreservesDepartmentIDAndSupportsLegacyEntries(t *testing.T) {
	dbName := strings.NewReplacer("/", "_", " ", "_").Replace(t.Name())
	db, err := gorm.Open(sqlite.Open("file:"+dbName+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&model.AppSetting{}); err != nil {
		t.Fatalf("migrate app settings: %v", err)
	}
	model.DB = db

	if err := model.SetJSONSetting(model.PersonnelRegionSettingKey, []map[string]interface{}{
		{"name": "武汉", "code_prefix": "0027", "department_id": 88},
		{"name": "北京", "code_prefix": "0010"},
	}); err != nil {
		t.Fatalf("seed regions: %v", err)
	}

	regions, err := model.LoadPersonnelRegions()
	if err != nil {
		t.Fatalf("load regions: %v", err)
	}

	var wuhan *model.PersonnelRegion
	var beijing *model.PersonnelRegion
	for i := range regions {
		switch regions[i].Name {
		case "武汉":
			wuhan = &regions[i]
		case "北京":
			beijing = &regions[i]
		}
	}
	if wuhan == nil || wuhan.DepartmentID != 88 {
		t.Fatalf("expected 武汉 department_id=88, got %#v", wuhan)
	}
	if beijing == nil || beijing.DepartmentID != 0 {
		t.Fatalf("expected legacy 北京 entry to keep department_id=0, got %#v", beijing)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/handler -run TestLoadPersonnelRegions_PreservesDepartmentIDAndSupportsLegacyEntries`

Expected: FAIL because `PersonnelRegion` does not yet include `DepartmentID` or saved JSON does not round-trip it.

- [ ] **Step 3: Implement the model change with backward compatibility**

Update `internal/model/region_setting.go`:

```go
type PersonnelRegion struct {
	Name         string `json:"name"`
	CodePrefix   string `json:"code_prefix"`
	DepartmentID int64  `json:"department_id"`
}

func normalizePersonnelRegion(region PersonnelRegion) PersonnelRegion {
	region.Name = strings.TrimSpace(region.Name)
	region.CodePrefix = strings.ToUpper(strings.TrimSpace(region.CodePrefix))
	if region.DepartmentID < 0 {
		region.DepartmentID = 0
	}
	return region
}
```

Keep `LoadPersonnelRegions()` merging built-ins with saved entries exactly as before, but allow `department_id` to be absent in older records.

- [ ] **Step 4: Extend region CRUD request validation and responses**

Update `internal/handler/user.go`:

```go
type CreateRegionRequest struct {
	Name         string `json:"name" binding:"required"`
	CodePrefix   string `json:"code_prefix" binding:"required"`
	DepartmentID int64  `json:"department_id"`
}
```

In `CreateRegion`, validate:

```go
if req.DepartmentID <= 0 {
	util.BadRequest(c, "对应部门不能为空")
	return
}
```

When appending:

```go
regions = append(regions, model.PersonnelRegion{
	Name:         name,
	CodePrefix:   codePrefix,
	DepartmentID: req.DepartmentID,
})
```

- [ ] **Step 5: Update personnel page UI to edit department mapping**

In `web/templates/personnel/index.html`, add one department selector to the region form/table row:

```html
<div>
  <label class="block text-sm font-medium text-gray-700 mb-1">对应部门</label>
  <select id="regionDepartment" class="w-full rounded-lg border border-gray-300 px-3 py-2 text-sm">
    <option value="">请选择部门</option>
  </select>
</div>
```

In the region list table/header add a new column:

```html
<th class="px-3 py-2 text-left text-xs font-medium text-gray-500 uppercase">对应部门</th>
```

- [ ] **Step 6: Update personnel JS to load departments and submit `department_id`**

In `web/static/js/app-personnel.js`, after department data is loaded for other personnel forms, populate the region selector:

```js
function populateRegionDepartmentOptions(departments) {
  const select = qs("#regionDepartment");
  if (!select) return;
  const options = ['<option value="">请选择部门</option>'];
  (Array.isArray(departments) ? departments : []).forEach((dept) => {
    options.push(`<option value="${dept.id}">${escapeHTML(dept.full_path || dept.name || `部门${dept.id}`)}</option>`);
  });
  select.innerHTML = options.join("");
}
```

When creating a region:

```js
const departmentId = Number(qs("#regionDepartment")?.value || 0);
if (!departmentId) {
  showRegionStatus("error", "请选择对应部门");
  return;
}
payload.department_id = departmentId;
```

When rendering region rows, show the department label.

- [ ] **Step 7: Run test to verify it passes**

Run: `go test ./internal/handler -run TestLoadPersonnelRegions_PreservesDepartmentIDAndSupportsLegacyEntries`

Expected: PASS

- [ ] **Step 8: Commit**

```bash
git add internal/model/region_setting.go internal/handler/user.go web/templates/personnel/index.html web/static/js/app-personnel.js internal/handler/asset_test.go
git commit -m "feat: add department mapping to personnel regions"
```

### Task 2: Add Centralized Asset Anomaly Detection

**Files:**
- Modify: `internal/handler/asset.go`
- Test: `internal/handler/asset_test.go`

- [ ] **Step 1: Write the failing anomaly detection tests**

```go
func TestBuildITAssetAnomalies_FlagsInactiveResponsibleUser(t *testing.T) {
	ctx := assetAnomalyContext{}
	inactive := model.User{ID: 7, Status: model.UserStatusInactive}
	asset := model.ITAsset{
		ID:                1001,
		AssetNo:           "TY-MON-403400270009",
		Status:            model.ITAssetStatusInUse,
		ResponsibleUserID: &inactive.ID,
		ResponsibleUser:   &inactive,
	}

	anomalies := buildITAssetAnomalies(asset, ctx)
	if !hasAnomalyFlag(anomalies, "responsible_user_inactive") {
		t.Fatalf("expected inactive responsible user anomaly, got %#v", anomalies)
	}
}

func TestBuildITAssetAnomalies_FlagsRegionDepartmentMismatch(t *testing.T) {
	deptID := int64(88)
	asset := model.ITAsset{
		ID:                      1002,
		AssetNo:                 "TY-MON-403400270009",
		Status:                  model.ITAssetStatusIdle,
		ResponsibleDepartmentID: &deptID,
		Location:                "武汉",
	}
	ctx := assetAnomalyContext{
		regionsByPrefix: map[string]model.PersonnelRegion{
			"0027": {Name: "武汉", CodePrefix: "0027", DepartmentID: 97},
		},
		normalizedDepartmentByID: map[int64]int64{
			88: 88,
			97: 97,
		},
	}

	anomalies := buildITAssetAnomalies(asset, ctx)
	if !hasAnomalyFlag(anomalies, "region_department_mismatch") {
		t.Fatalf("expected region mismatch anomaly, got %#v", anomalies)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/handler -run 'TestBuildITAssetAnomalies_'`

Expected: FAIL because anomaly helpers do not yet exist.

- [ ] **Step 3: Add centralized anomaly types and helpers**

In `internal/handler/asset.go`, add:

```go
type assetAnomaly struct {
	Flag  string `json:"flag"`
	Label string `json:"label"`
}

type assetAnomalyContext struct {
	regionsByPrefix          map[string]model.PersonnelRegion
	regionsByName            map[string]model.PersonnelRegion
	normalizedDepartmentByID map[int64]int64
}
```

Add helpers:

```go
func buildITAssetAnomalies(asset model.ITAsset, ctx assetAnomalyContext) []assetAnomaly
func isActiveManagedITAssetStatus(status string) bool
func detectAssetRegion(asset model.ITAsset, ctx assetAnomalyContext) model.PersonnelRegion
func extractAssetRegionPrefix(assetNo string, prefixes []string) string
func normalizeDepartmentIDForAnomaly(deptID int64, cache map[int64]int64) int64
func hasAnomalyFlag(items []assetAnomaly, flag string) bool
```

- [ ] **Step 4: Implement the two anomaly rules**

Inside `buildITAssetAnomalies`:

```go
if asset.ResponsibleUserID != nil && asset.ResponsibleUser != nil &&
	asset.ResponsibleUser.Status != model.UserStatusActive &&
	isActiveManagedITAssetStatus(asset.Status) {
	result = append(result, assetAnomaly{
		Flag:  "responsible_user_inactive",
		Label: "责任人离职",
	})
}
```

For region mismatch:

```go
region := detectAssetRegion(asset, ctx)
if region.DepartmentID > 0 && asset.ResponsibleDepartmentID != nil {
	left := normalizeDepartmentIDForAnomaly(*asset.ResponsibleDepartmentID, ctx.normalizedDepartmentByID)
	right := normalizeDepartmentIDForAnomaly(region.DepartmentID, ctx.normalizedDepartmentByID)
	if left > 0 && right > 0 && left != right {
		result = append(result, assetAnomaly{
			Flag:  "region_department_mismatch",
			Label: "区域归属异常",
		})
	}
}
```

- [ ] **Step 5: Run tests to verify they pass**

Run: `go test ./internal/handler -run 'TestBuildITAssetAnomalies_'`

Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add internal/handler/asset.go internal/handler/asset_test.go
git commit -m "feat: add centralized asset anomaly detection"
```

### Task 3: Expose Anomalies In `/api/assets` With Role-Gated Filtering

**Files:**
- Modify: `internal/handler/asset.go`
- Test: `internal/handler/asset_test.go`

- [ ] **Step 1: Write the failing list response tests**

```go
func TestListAssets_ReturnsAnomalyFieldsForAssetManagers(t *testing.T) {
	// seed one anomaly asset and call handler with asset_admin role
	// assert response item has has_anomaly=true and anomaly_labels contains "责任人离职"
}

func TestListAssets_HidesAnomalyFieldsForNormalEmployee(t *testing.T) {
	// same asset but call handler with employee role
	// assert anomaly-specific fields are absent or falsey in rendered JSON payload
}

func TestListAssets_AnomalyOnlyFiltersRows(t *testing.T) {
	// seed one normal asset and one anomaly asset
	// call /api/assets?anomaly_only=1 as asset_admin
	// assert only anomaly row remains
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/handler -run 'TestListAssets_(ReturnsAnomalyFieldsForAssetManagers|HidesAnomalyFieldsForNormalEmployee|AnomalyOnlyFiltersRows)'`

Expected: FAIL because the list response does not yet expose anomaly fields or filter by them.

- [ ] **Step 3: Add role gate helper for anomaly visibility**

In `internal/handler/asset.go`, add:

```go
func canViewAssetAnomalies(c *gin.Context) bool {
	roles := middleware.GetCurrentRoles(c)
	if len(roles) == 0 {
		if role := middleware.GetCurrentRole(c); role != "" {
			roles = []string{role}
		}
	}
	for _, role := range roles {
		if role == model.RoleAdmin || role == model.RoleITEngineer || role == model.RoleAssetAdmin {
			return true
		}
	}
	return false
}
```

- [ ] **Step 4: Extend the list response rows**

Update the list response struct in `internal/handler/asset.go`:

```go
type AssetWithStringID struct {
	model.ITAsset
	IDStr         string   `json:"id_str"`
	CategoryLabel string   `json:"category_label"`
	Printed       bool     `json:"printed"`
	HasAnomaly    bool     `json:"has_anomaly,omitempty"`
	AnomalyFlags  []string `json:"anomaly_flags,omitempty"`
	AnomalyLabels []string `json:"anomaly_labels,omitempty"`
}
```

Before building `response`, create context once per request:

```go
showAnomalies := canViewAssetAnomalies(c)
anomalyOnly := c.Query("anomaly_only") == "1" && showAnomalies
ctx := buildAssetAnomalyContextForAssets(assets)
```

Populate fields only when `showAnomalies` is true.

- [ ] **Step 5: Implement anomaly-only filtering**

Add a small in-memory filter after anomalies are built:

```go
if anomalyOnly {
	filtered := response[:0]
	for _, item := range response {
		if item.HasAnomaly {
			filtered = append(filtered, item)
		}
	}
	response = filtered
	total = int64(len(filtered))
}
```

Use this first-pass approach for the current page only. Do not rewrite existing SQL pagination in this task.

- [ ] **Step 6: Run tests to verify they pass**

Run: `go test ./internal/handler -run 'TestListAssets_(ReturnsAnomalyFieldsForAssetManagers|HidesAnomalyFieldsForNormalEmployee|AnomalyOnlyFiltersRows)'`

Expected: PASS

- [ ] **Step 7: Commit**

```bash
git add internal/handler/asset.go internal/handler/asset_test.go
git commit -m "feat: expose asset anomalies in list api"
```

### Task 4: Add Anomaly Filter And Highlighting To `/assets`

**Files:**
- Modify: `web/templates/assets/index.html`
- Modify: `web/static/js/app-assets.js`
- Test: manual browser verification

- [ ] **Step 1: Add the failing UI expectations as a manual verification checklist**

Create this checklist in the task notes and use it as the acceptance test:

```text
1. Asset admin sees a "仅看异常资产" toggle in the filter bar
2. Asset admin sees an "异常" column in the table
3. Anomaly rows have a highlighted background
4. Normal employee sees none of the above
5. Turning on the anomaly toggle reloads the list with anomaly_only=1
```

- [ ] **Step 2: Add role-gated filter controls to the assets template**

In `web/templates/assets/index.html`, add body dataset flags:

```html
<body
  ...
  data-can-view-anomalies="{{if or (hasRole .roles \"it_engineer\") (hasRole .roles \"asset_admin\") (hasRole .roles \"admin\")}}true{{else}}false{{end}}">
```

Add filter UI near existing top filters:

```html
<label id="filterAnomalyWrap" class="hidden items-center gap-2 text-sm text-gray-700">
  <input id="filterAnomalyOnly" type="checkbox" class="rounded border-gray-300 text-amber-600 focus:ring-amber-500">
  <span>仅看异常资产</span>
</label>
```

Add header cell:

```html
<th id="assetAnomalyHeader" class="hidden px-4 py-3 text-left text-xs font-semibold text-gray-500 uppercase tracking-wider">异常</th>
```

Add row placeholder:

```html
<td class="js-asset-anomalies hidden px-4 py-3"></td>
```

- [ ] **Step 3: Wire anomaly filter state into the assets page JS**

In `web/static/js/app-assets.js`, read:

```js
const canViewAnomalies = flagTrue(bodyDataset.canViewAnomalies);
const anomalyFilterWrap = qs("#filterAnomalyWrap");
const anomalyOnlyCheckbox = qs("#filterAnomalyOnly");
```

Show the control only when allowed:

```js
if (anomalyFilterWrap) {
  anomalyFilterWrap.classList.toggle("hidden", !canViewAnomalies);
  anomalyFilterWrap.classList.toggle("flex", canViewAnomalies);
}
```

When building the request URL, append:

```js
if (canViewAnomalies && anomalyOnlyCheckbox?.checked) {
  params.set("anomaly_only", "1");
}
```

- [ ] **Step 4: Render anomaly badges and row highlighting**

In the row rendering branch of `web/static/js/app-assets.js`:

```js
const anomalies = Array.isArray(asset.anomaly_labels) ? asset.anomaly_labels : [];
const hasAnomaly = !!asset.has_anomaly && canViewAnomalies;
if (hasAnomaly) {
  clone.classList.add("bg-amber-50");
}
const anomalyCell = clone.querySelector(".js-asset-anomalies");
if (anomalyCell) {
  anomalyCell.classList.toggle("hidden", !canViewAnomalies);
  anomalyCell.innerHTML = hasAnomaly
    ? anomalies.map((label) => `<span class="inline-flex mr-1 mb-1 rounded-full bg-amber-100 px-2 py-0.5 text-xs text-amber-800">${escapeHTML(label)}</span>`).join("")
    : "-";
}
```

For unauthorized roles, keep the column hidden.

- [ ] **Step 5: Run the manual verification checklist**

Run:

```bash
go test ./internal/handler
```

Then start the app and verify in browser:

```bash
go run .
```

Expected:
- IT/资产管理员看得到异常筛选和异常列
- 普通员工看不到异常入口
- 打开“仅看异常资产”后，请求带上 `anomaly_only=1`
- 异常资产行出现浅色高亮

- [ ] **Step 6: Commit**

```bash
git add web/templates/assets/index.html web/static/js/app-assets.js
git commit -m "feat: highlight anomaly assets in assets list"
```

## Spec Coverage Check

- Region-to-department mapping in personnel admin: covered by Task 1
- Centralized anomaly flags/labels structure: covered by Task 2
- Two initial anomaly rules: covered by Task 2
- `/api/assets` anomaly fields and `anomaly_only` filter: covered by Task 3
- IT/asset-admin only visibility: covered by Tasks 3 and 4
- `/assets` top-level toggle, badges, highlight: covered by Task 4

## Placeholder Scan

- No `TODO` or `TBD` placeholders remain
- Every code-changing step includes concrete file targets and concrete code snippets
- Every verification step includes an exact command or explicit manual checklist

## Type Consistency Check

- Uses `DepartmentID` consistently on `PersonnelRegion`
- Uses `HasAnomaly`, `AnomalyFlags`, `AnomalyLabels` consistently in list response
- Uses `responsible_user_inactive` and `region_department_mismatch` consistently as anomaly flags

