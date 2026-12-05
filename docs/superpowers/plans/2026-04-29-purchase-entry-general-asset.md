# 采购入库支持通用资产分流 — 实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在采购入库工作流中支持按设备行选择固定资产/通用资产，提交后拆分为独立工作流，通用资产走4步流程并自动入库到 GeneralItem + GeneralStock。

**Architecture:** 步骤1共用现有采购申请页面，设备行新增 `is_fixed_asset` 开关。提交时按类型拆分为两个独立 WorkflowInstance（固定资产5步、通用资产4步）。通用资产的步骤2-4使用独立页面模板和 handler。步骤3完成后自动匹配并入库到通用资产。

**Tech Stack:** Go 1.23, Gin, GORM, html/template, Tailwind CSS

**Design Spec:** `docs/superpowers/specs/2026-04-29-purchase-entry-general-asset-design.md`

---

## File Structure

| File | Action | Responsibility |
|------|--------|---------------|
| `internal/model/workflow.go` | Modify | 新增 `BusinessTypePurchaseEntryGeneral` 常量和 `GetBusinessTypeName` 映射 |
| `internal/model/workflow_template.go` | Modify | 新增通用资产采购入库模板到 `DefaultWorkflowTemplates` |
| `internal/handler/workflow.go` | Modify | 修改 `CreatePurchaseEntryRequest`、`CreatePurchaseEntry` 拆分逻辑、`HandleStep` 权限/副作用 |
| `internal/handler/general_asset_workflow.go` | Create | 3个页面 handler + `createGeneralItemsFromWorkflow` 核心函数 |
| `internal/router/routes.go` | Modify | 新增3条页面路由 |
| `internal/service/todo_notifier.go` | Modify | `buildHandleURL` 新增 `purchase_entry_general` 路由 |
| `web/templates/purchase_entry.html` | Modify | 设备行新增资产类型选择列 |
| `web/templates/workflow_general_receive.html` | Create | 步骤2：资产接收页面 |
| `web/templates/workflow_general_it_confirm.html` | Create | 步骤3：IT确认页面 |
| `web/templates/workflow_general_reimbursement.html` | Create | 步骤4：报销单页面 |

---

### Task 1: 新增业务类型常量和模板种子数据

**Files:**
- Modify: `internal/model/workflow.go:17-29` (常量区)
- Modify: `internal/model/workflow.go:134-154` (GetBusinessTypeName)
- Modify: `internal/model/workflow_template.go:125-308` (DefaultWorkflowTemplates)

- [ ] **Step 1: 新增业务类型常量**

在 `internal/model/workflow.go` 第29行 `BusinessTypeGeneralAssign` 之后新增：

```go
BusinessTypePurchaseEntryGeneral = "purchase_entry_general" // 通用资产采购入库
```

在 `GetBusinessTypeName` 的 map 中新增：

```go
BusinessTypePurchaseEntryGeneral: "通用资产采购入库",
```

- [ ] **Step 2: 新增工作流模板**

在 `internal/model/workflow_template.go` 的 `DefaultWorkflowTemplates` 函数中，`BusinessTypeGeneralAssign` 模板之后（约第240行）、行政固定资产工作流注释之前，新增：

```go
{
    AssetType:    AssetTypeIT,
    BusinessType: BusinessTypePurchaseEntryGeneral,
    Name:         "通用资产采购入库流程",
    Enabled:      true,
    Steps: WorkflowTemplateSteps{
        {StepNo: 1, Role: RolePurchase,    Name: "采购申请"},
        {StepNo: 2, Role: RoleAssetAdmin,  Name: "资产接收"},
        {StepNo: 3, Role: RoleITEngineer,  Name: "IT确认"},
        {StepNo: 4, Role: RolePurchase,    Name: "采购报销"},
    },
},
```

- [ ] **Step 3: 验证编译**

Run: `cd /Volumes/date/vs/ITAssetPro/ITAssetPro && go build ./...`
Expected: 编译成功，无错误

- [ ] **Step 4: 提交**

```bash
git add internal/model/workflow.go internal/model/workflow_template.go
git commit -m "feat: 新增 purchase_entry_general 业务类型和工作流模板"
```

---

### Task 2: 修改请求结构体，支持设备行标记资产类型

**Files:**
- Modify: `internal/handler/workflow.go:4976-4985` (CreatePurchaseEntryRequest.AssetList)

- [ ] **Step 1: 在 AssetList 结构体中新增字段**

在 `CreatePurchaseEntryRequest` 的 `AssetList` 元素结构体中（第4984行 `Remark` 字段之后），新增：

```go
IsFixedAsset *bool `json:"is_fixed_asset"` // 是否固定资产，nil/true=固定资产，false=通用资产
```

- [ ] **Step 2: 验证编译**

Run: `cd /Volumes/date/vs/ITAssetPro/ITAssetPro && go build ./...`
Expected: 编译成功

- [ ] **Step 3: 提交**

```bash
git add internal/handler/workflow.go
git commit -m "feat: CreatePurchaseEntryRequest 新增 is_fixed_asset 字段"
```

---

### Task 3: 修改 CreatePurchaseEntry 提交逻辑，按资产类型拆分工作流

**Files:**
- Modify: `internal/handler/workflow.go:4989-5382` (CreatePurchaseEntry 函数)

这是最核心的修改。现有逻辑按部门分组创建工作流，需要改为先按部门分组、再在部门内按资产类型分组。

- [ ] **Step 1: 修改分组逻辑**

在 `CreatePurchaseEntry` 函数中，找到按部门分组的代码块（约第5231-5254行）。将现有的 `deptAssetGroup` 和分组逻辑替换为按「部门+资产类型」双维度分组。

将原有的：

```go
// 按部门分组资产，每个部门创建独立的工作流
type deptAssetGroup struct {
    DepartmentID int64
    AssetList    []map[string]interface{}
}
assetGroups := make(map[int64]*deptAssetGroup)
for _, item := range req.AssetList {
    if _, exists := assetGroups[item.DepartmentID]; !exists {
        assetGroups[item.DepartmentID] = &deptAssetGroup{
            DepartmentID: item.DepartmentID,
            AssetList:    make([]map[string]interface{}, 0),
        }
    }
    assetGroups[item.DepartmentID].AssetList = append(assetGroups[item.DepartmentID].AssetList, map[string]interface{}{
        "department_id":       item.DepartmentID,
        "category":            item.Category,
        "name":                item.Name,
        "quantity":            item.Quantity,
        "price":               item.Price,
        "purchase_request_no": item.PurchaseRequestNo,
        "warranty_years":      item.WarrantyYears,
        "remark":              item.Remark,
    })
}
```

替换为：

```go
// 按部门+资产类型分组，每组创建独立的工作流
type assetTypeGroup struct {
    DepartmentID int64
    IsGeneral    bool
    AssetList    []map[string]interface{}
}
assetGroups := make(map[string]*assetTypeGroup)
for _, item := range req.AssetList {
    isGeneral := item.IsFixedAsset != nil && !*item.IsFixedAsset
    groupKey := fmt.Sprintf("%d:%v", item.DepartmentID, isGeneral)
    if _, exists := assetGroups[groupKey]; !exists {
        assetGroups[groupKey] = &assetTypeGroup{
            DepartmentID: item.DepartmentID,
            IsGeneral:    isGeneral,
            AssetList:    make([]map[string]interface{}, 0),
        }
    }
    itemMap := map[string]interface{}{
        "department_id":       item.DepartmentID,
        "category":            item.Category,
        "name":                item.Name,
        "quantity":            item.Quantity,
        "price":               item.Price,
        "purchase_request_no": item.PurchaseRequestNo,
        "warranty_years":      item.WarrantyYears,
        "remark":              item.Remark,
    }
    if isGeneral {
        itemMap["is_fixed_asset"] = false
    }
    assetGroups[groupKey].AssetList = append(assetGroups[groupKey].AssetList, itemMap)
}
```

- [ ] **Step 2: 修改工作流创建循环**

将原有的创建循环中（约第5256行）对 `assetGroups` 的迭代修改为使用新的 `assetTypeGroup` 结构，根据 `IsGeneral` 字段决定 `BusinessType` 和 `TotalSteps`。

将原有的：

```go
// 为每个部门创建独立的工作流
createdWorkflows := make([]model.WorkflowInstance, 0, len(assetGroups))
if err := model.DB.Transaction(func(tx *gorm.DB) error {
    for _, group := range assetGroups {
        workflowID, err := model.GenerateWorkflowID(tx)
        if err != nil {
            return err
        }
        deptIDs := []int64{group.DepartmentID}
        workflow := model.WorkflowInstance{
            ID:           workflowID,
            BusinessType: model.BusinessTypePurchaseEntry,
            CurrentStep:  1,
            TotalSteps:   totalSteps,
            ...
```

替换为：

```go
createdWorkflows := make([]model.WorkflowInstance, 0, len(assetGroups))
if err := model.DB.Transaction(func(tx *gorm.DB) error {
    for _, group := range assetGroups {
        workflowID, err := model.GenerateWorkflowID(tx)
        if err != nil {
            return err
        }
        businessType := model.BusinessTypePurchaseEntry
        groupTotalSteps := totalSteps
        if group.IsGeneral {
            businessType = model.BusinessTypePurchaseEntryGeneral
            if tpl, err := model.GetWorkflowTemplate(model.AssetTypeIT, model.BusinessTypePurchaseEntryGeneral); err == nil && tpl != nil && len(tpl.Steps) > 0 {
                groupTotalSteps = len(tpl.Steps)
            } else {
                groupTotalSteps = 4
            }
        }
        deptIDs := []int64{group.DepartmentID}
        workflow := model.WorkflowInstance{
            ID:           workflowID,
            BusinessType: businessType,
            CurrentStep:  1,
            TotalSteps:   groupTotalSteps,
            Status:       model.WorkflowStatusPending,
            InitiatorID:  userID,
            FormData: model.FormData{
                "contract_name":       req.ContractName,
                "contract_no":         req.ContractNo,
                "supplier":            req.Supplier,
                "supplier_address":    req.SupplierAddress,
                "supplier_contact":    req.SupplierContact,
                "supplier_phone":      req.SupplierPhone,
                "check_appearance":    req.CheckAppearance,
                "check_attachment":    req.CheckAttachment,
                "check_config":        req.CheckConfig,
                "check_safety":        req.CheckSafety,
                "check_aftersale":     req.CheckAftersale,
                "check_function":      req.CheckFunction,
                "check_performance":   req.CheckPerformance,
                "check_compatibility": req.CheckCompatibility,
                "check_other":         req.CheckOther,
                "department_ids":      deptIDs,
                "department_id":       group.DepartmentID,
                "asset_list":          group.AssetList,
            },
        }
        if err := tx.Create(&workflow).Error; err != nil {
            return err
        }
        ...
```

注意：步骤1的 `initialRole` 逻辑和步骤推进逻辑保持不变，因为模板中步骤1的角色都是 `purchase`。

- [ ] **Step 3: 验证编译**

Run: `cd /Volumes/date/vs/ITAssetPro/ITAssetPro && go build ./...`
Expected: 编译成功

- [ ] **Step 4: 提交**

```bash
git add internal/handler/workflow.go
git commit -m "feat: CreatePurchaseEntry 按资产类型拆分工作流"
```

---

### Task 4: 新增通用资产工作流 handler 文件

**Files:**
- Create: `internal/handler/general_asset_workflow.go`

- [ ] **Step 1: 创建 handler 文件**

创建 `internal/handler/general_asset_workflow.go`，包含：

1. 3个页面 handler：`GeneralPurchaseReceivePage`、`GeneralPurchaseITConfirmPage`、`GeneralPurchaseReimbursementPage`
2. 核心入库函数：`createGeneralItemsFromWorkflow`

```go
package handler

import (
	"fmt"
	"net/http"
	"strings"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// GeneralPurchaseReceivePage 通用资产采购入库 - 步骤2：资产接收
func (h *WorkflowHandler) GeneralPurchaseReceivePage(c *gin.Context) {
	id := c.Param("id")
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")
	rolesVal, _ := c.Get("roles")
	var roles []string
	if rlist, ok := rolesVal.([]string); ok && len(rlist) > 0 {
		roles = rlist
	} else if role != nil {
		if rstr, ok := role.(string); ok && rstr != "" {
			roles = []string{rstr}
		}
	}
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	var workflow model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Where("id = ?", id).First(&workflow).Error; err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{
			"title":   "流程不存在",
			"message": "未找到指定的工作流",
		})
		return
	}

	c.HTML(http.StatusOK, "workflow_general_receive.html", gin.H{
		"title":      util.TitleWithSystemName("通用资产接收"),
		"page_title": "通用资产接收",
		"user":       user,
		"role":       role,
		"roles":      roles,
		"roles_str":  rolesStr,
		"workflow":   workflow,
	})
}

// GeneralPurchaseITConfirmPage 通用资产采购入库 - 步骤3：IT确认
func (h *WorkflowHandler) GeneralPurchaseITConfirmPage(c *gin.Context) {
	id := c.Param("id")
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")
	rolesVal, _ := c.Get("roles")
	var roles []string
	if rlist, ok := rolesVal.([]string); ok && len(rlist) > 0 {
		roles = rlist
	} else if role != nil {
		if rstr, ok := role.(string); ok && rstr != "" {
			roles = []string{rstr}
		}
	}
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	var workflow model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Where("id = ?", id).First(&workflow).Error; err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{
			"title":   "流程不存在",
			"message": "未找到指定的工作流",
		})
		return
	}

	c.HTML(http.StatusOK, "workflow_general_it_confirm.html", gin.H{
		"title":      util.TitleWithSystemName("通用资产IT确认"),
		"page_title": "通用资产IT确认",
		"user":       user,
		"role":       role,
		"roles":      roles,
		"roles_str":  rolesStr,
		"workflow":   workflow,
	})
}

// GeneralPurchaseReimbursementPage 通用资产采购入库 - 步骤4：报销单
func (h *WorkflowHandler) GeneralPurchaseReimbursementPage(c *gin.Context) {
	id := c.Param("id")
	userID, _ := c.Get("user_id")
	role, _ := c.Get("role")
	rolesVal, _ := c.Get("roles")
	var roles []string
	if rlist, ok := rolesVal.([]string); ok && len(rlist) > 0 {
		roles = rlist
	} else if role != nil {
		if rstr, ok := role.(string); ok && rstr != "" {
			roles = []string{rstr}
		}
	}
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	var workflow model.WorkflowInstance
	if err := model.DB.Preload("Initiator").Where("id = ?", id).First(&workflow).Error; err != nil {
		c.HTML(http.StatusNotFound, "error.html", gin.H{
			"title":   "流程不存在",
			"message": "未找到指定的工作流",
		})
		return
	}

	c.HTML(http.StatusOK, "workflow_general_reimbursement.html", gin.H{
		"title":      util.TitleWithSystemName("通用资产采购报销"),
		"page_title": "通用资产采购报销",
		"user":       user,
		"role":       role,
		"roles":      roles,
		"roles_str":  rolesStr,
		"workflow":   workflow,
	})
}

// createGeneralItemsFromWorkflow 通用资产自动入库核心函数
// 按「分类+名称+品牌+型号」匹配现有 GeneralItem，匹配到则增加库存，否则新建
func createGeneralItemsFromWorkflow(workflow *model.WorkflowInstance, operatorID int64) error {
	assetListRaw, ok := workflow.FormData["asset_list"]
	if !ok {
		return nil
	}
	assetList, ok := assetListRaw.([]map[string]interface{})
	if !ok || len(assetList) == 0 {
		return nil
	}

	return model.DB.Transaction(func(tx *gorm.DB) error {
		for _, item := range assetList {
			category, _ := item["category"].(string)
			name, _ := item["name"].(string)
			brand, _ := item["brand"].(string)
			if brand == "" {
				brand, _ = item["model"].(string) // 采购单的 model 字段映射为品牌
			}
			modelName, _ := item["model"].(string)
			if modelName == "" {
				modelName, _ = item["name"].(string)
			}
			quantity := 1
			if q, ok := item["quantity"].(int); ok {
				quantity = q
			} else if q, ok := item["quantity"].(float64); ok {
				quantity = int(q)
			}
			if quantity <= 0 {
				quantity = 1
			}
			remark, _ := item["remark"].(string)
			description := fmt.Sprintf("采购入库，工作流：%s", workflow.ID)
			if remark != "" {
				description = remark
			}

			// 按分类+名称+品牌+型号匹配
			var existing model.GeneralItem
			err := tx.Where("category = ? AND name = ? AND brand = ? AND model = ?",
				strings.TrimSpace(category),
				strings.TrimSpace(name),
				strings.TrimSpace(brand),
				strings.TrimSpace(modelName),
			).First(&existing).Error

			var generalItem model.GeneralItem
			if err == nil && existing.ID > 0 {
				// 已存在，更新描述（如有新信息）
				generalItem = existing
				if description != "" && generalItem.Description == "" {
					generalItem.Description = description
					tx.Save(&generalItem)
				}
			} else {
				// 不存在，新建 GeneralItem
				generalItem = model.GeneralItem{
					Category:    strings.TrimSpace(category),
					Name:        strings.TrimSpace(name),
					Brand:       strings.TrimSpace(brand),
					Model:       strings.TrimSpace(modelName),
					Unit:        "个",
					Description: description,
					Enabled:     true,
				}
				if err := tx.Create(&generalItem).Error; err != nil {
					return fmt.Errorf("创建通用物料失败(%s %s): %w", category, name, err)
				}
			}

			// 更新或创建库存
			var stock model.GeneralStock
			if err := tx.Where("item_id = ?", generalItem.ID).First(&stock).Error; err != nil {
				stock = model.GeneralStock{
					ItemID:        generalItem.ID,
					StockQuantity: quantity,
				}
				if err := tx.Create(&stock).Error; err != nil {
					return fmt.Errorf("创建库存记录失败: %w", err)
				}
			} else {
				stock.StockQuantity += quantity
				if err := tx.Save(&stock).Error; err != nil {
					return fmt.Errorf("更新库存失败: %w", err)
				}
			}

			// 创建流水记录
			flow := model.GeneralFlow{
				ItemID:     generalItem.ID,
				FlowType:   "purchase_in",
				Quantity:   quantity,
				OperatorID: operatorID,
				Remark:     fmt.Sprintf("采购入库，工作流：%s", workflow.ID),
			}
			if err := tx.Create(&flow).Error; err != nil {
				return fmt.Errorf("创建流水记录失败: %w", err)
			}
		}
		return nil
	})
}
```

- [ ] **Step 2: 验证编译**

Run: `cd /Volumes/date/vs/ITAssetPro/ITAssetPro && go build ./...`
Expected: 编译成功

- [ ] **Step 3: 提交**

```bash
git add internal/handler/general_asset_workflow.go
git commit -m "feat: 新增通用资产采购入库工作流 handler 和入库函数"
```

---

### Task 5: 修改 HandleStep 支持通用资产采购工作流

**Files:**
- Modify: `internal/handler/workflow.go` (HandleStep 函数，约第5769-5950行权限区和第6156-6221行步骤3副作用区)

- [ ] **Step 1: 在 HandleStep 权限检查中新增通用资产采购类型**

在 `HandleStep` 函数的权限 switch（约第5769行 `switch workflow.BusinessType`）中，找到 `case model.BusinessTypePurchaseEntry:` 块（第5770行），在其 `}` 后（约第5789行之后）新增：

```go
case model.BusinessTypePurchaseEntryGeneral:
    // 通用资产采购入库
    if workflow.CurrentStep == 4 {
        // 步骤4报销单允许发起人处理
        if userID == workflow.InitiatorID {
            allowed = true
            break
        }
        for _, r := range roles {
            if r == model.RoleAdmin {
                allowed = true
                break
            }
        }
        break
    }
    for _, r := range roles {
        if r == expectedRole || r == model.RoleAdmin {
            allowed = true
            break
        }
    }
```

- [ ] **Step 2: 在步骤3完成后触发通用资产自动入库**

在 HandleStep 函数中，找到固定资产步骤3的副作用块（第6156行 `if workflow.BusinessType == model.BusinessTypePurchaseEntry && workflow.CurrentStep == 3`），在该块结束后（约第6221行 `}` 之后），新增：

```go
// 通用资产采购入库步骤3（IT确认）完成后自动入库
if workflow.BusinessType == model.BusinessTypePurchaseEntryGeneral && workflow.CurrentStep == 3 {
    if req.FormData != nil {
        if workflow.FormData == nil {
            workflow.FormData = model.FormData{}
        }
        if verifyComment, ok := req.FormData["verify_comment"]; ok {
            workflow.FormData["verify_comment"] = verifyComment
        }
    }
    if err := createGeneralItemsFromWorkflow(&workflow, userID); err != nil {
        util.InternalError(c, "通用资产入库失败: "+err.Error())
        return
    }
    workflow.CurrentStep = 4
    workflow.CurrentRole = workflow.GetCurrentStepRole()
    model.DB.Save(&workflow)
    LogOperationWithDetail(
        c,
        model.OpTypeWorkflowHandle,
        "workflow",
        workflow.ID,
        fmt.Sprintf("流程#%s", workflow.DisplayNo()),
        fmt.Sprintf("通过IT确认（流程#%s），通用资产已入库，进入下一步：采购报销", workflow.DisplayNo()),
        gin.H{
            "workflow_id":     workflow.ID,
            "business_type":   workflow.BusinessType,
            "action":          req.Action,
            "step_no":         step.StepNo,
            "step_name":       stepName,
            "role":            role,
            "comment":         req.Comment,
            "next_step_no":    workflow.CurrentStep,
            "next_step_name":  "采购报销",
            "initiator_id":    workflow.InitiatorID,
            "initiator":       gin.H{"id": initiator.ID, "username": initiator.Username, "real_name": initiator.RealName},
            "workflow_status":  workflow.Status,
        },
    )
    go func(wfID string) {
        if notifier := service.GetTodoNotifier(); notifier != nil {
            notifier.NotifyWorkflowAssigned(context.Background(), wfID)
        }
    }(workflow.ID)
    util.SuccessWithMessage(c, "通用资产已入库，等待采购填写报销单", workflow)
    return
}
```

- [ ] **Step 3: 步骤4报销单验证**

在 HandleStep 中，找到步骤4报销单验证逻辑（第5920行 `if req.Action == model.StepActionApprove && workflow.BusinessType == model.BusinessTypePurchaseEntry && workflow.CurrentStep == 4`），在该 `if` 块结束后新增同样的验证逻辑用于通用资产：

```go
if req.Action == model.StepActionApprove && workflow.BusinessType == model.BusinessTypePurchaseEntryGeneral && workflow.CurrentStep == 4 {
    mergedFormData := cloneFormData(workflow.FormData)
    if mergedFormData == nil {
        mergedFormData = model.FormData{}
    }
    for k, v := range req.FormData {
        mergedFormData[k] = v
    }
    reimbursementNo := strings.TrimSpace(fmt.Sprintf("%v", mergedFormData["reimbursement_no"]))
    if reimbursementNo == "" || reimbursementNo == "<nil>" {
        util.BadRequest(c, "请填写报销单号")
        return
    }
    reimbursementDate := strings.TrimSpace(fmt.Sprintf("%v", mergedFormData["reimbursement_date"]))
    if reimbursementDate == "" || reimbursementDate == "<nil>" {
        util.BadRequest(c, "请填写报销日期")
        return
    }
    amountText := strings.TrimSpace(fmt.Sprintf("%v", mergedFormData["reimbursement_amount"]))
    amount, _ := strconv.ParseFloat(amountText, 64)
    if amount <= 0 {
        util.BadRequest(c, "请填写有效的报销金额")
        return
    }
    contractNo := strings.TrimSpace(fmt.Sprintf("%v", mergedFormData["contract_no"]))
    if contractNo == "" || contractNo == "<nil>" {
        util.BadRequest(c, "请填写合同编号")
        return
    }
}
```

- [ ] **Step 4: 验证编译**

Run: `cd /Volumes/date/vs/ITAssetPro/ITAssetPro && go build ./...`
Expected: 编译成功

- [ ] **Step 5: 提交**

```bash
git add internal/handler/workflow.go
git commit -m "feat: HandleStep 支持通用资产采购工作流权限、入库、报销验证"
```

---

### Task 6: 新增路由

**Files:**
- Modify: `internal/router/routes.go` (约第333-335行，通用资产工作流路由区域)

- [ ] **Step 1: 在路由文件中新增3条页面路由**

在 `internal/router/routes.go` 中，找到通用资产工作流路由区域（约第333行 `auth.GET("/workflow/:id/general-apply"` 附近），在该组路由之后新增：

```go
auth.GET("/workflow/:id/general-receive", workflowHandler.GeneralPurchaseReceivePage)
auth.GET("/workflow/:id/general-it-confirm", workflowHandler.GeneralPurchaseITConfirmPage)
auth.GET("/workflow/:id/general-reimbursement", workflowHandler.GeneralPurchaseReimbursementPage)
```

- [ ] **Step 2: 验证编译**

Run: `cd /Volumes/date/vs/ITAssetPro/ITAssetPro && go build ./...`
Expected: 编译成功

- [ ] **Step 3: 提交**

```bash
git add internal/router/routes.go
git commit -m "feat: 新增通用资产采购入库工作流页面路由"
```

---

### Task 7: 修改待办通知路由

**Files:**
- Modify: `internal/service/todo_notifier.go:2115-2149` (buildHandleURL)

- [ ] **Step 1: 在 buildHandleURL 中新增通用资产采购入库路由**

在 `buildHandleURL` 函数的 switch 中（第2115行），找到 `case model.BusinessTypePurchaseEntry:` 块（第2134行），在其 `}` 之后、`case model.BusinessTypeFinanceCard:` 之前，新增：

```go
case model.BusinessTypePurchaseEntryGeneral:
    switch instance.CurrentStep {
    case 2:
        path = fmt.Sprintf("/workflow/%s/general-receive", instance.ID)
    case 3:
        path = fmt.Sprintf("/workflow/%s/general-it-confirm", instance.ID)
    case 4:
        path = fmt.Sprintf("/workflow/%s/general-reimbursement", instance.ID)
    default:
        path = fmt.Sprintf("/workflow/%s/purchase-entry", instance.ID)
    }
```

- [ ] **Step 2: 验证编译**

Run: `cd /Volumes/date/vs/ITAssetPro/ITAssetPro && go build ./...`
Expected: 编译成功

- [ ] **Step 3: 提交**

```bash
git add internal/service/todo_notifier.go
git commit -m "feat: todo_notifier 新增通用资产采购入库待办路由"
```

---

### Task 8: 修改步骤1前端模板，新增资产类型选择

**Files:**
- Modify: `web/templates/purchase_entry.html`

- [ ] **Step 1: 在设备行表格中新增资产类型列**

找到设备行表格的表头区域，在「类别」列之前（或「备注」列之前合适位置），新增表头：

```html
<th class="...">资产类型</th>
```

在设备行数据模板中，对应位置新增下拉选择：

```html
<td>
    <select name="asset_type" class="...">
        <option value="fixed" selected>固定资产</option>
        <option value="general">通用资产</option>
    </select>
</td>
```

- [ ] **Step 2: 在 JS 中将选择值映射到提交数据**

找到提交数据组装逻辑（`assetList.push(...)` 附近），新增字段映射：

```javascript
is_fixed_asset: row.querySelector('[name="asset_type"]')?.value !== 'general'
```

同时确保 Excel 导入时新增的「资产类型」列也能被正确解析。

- [ ] **Step 3: Excel 模板新增列**

在 `ExportPurchaseEntryTemplate` handler（约第3387行）中，找到 Excel 模板生成逻辑，在现有列之后新增「资产类型」列，值为「固定资产/通用资产」。

- [ ] **Step 4: 在 ImportPurchaseEntryPreview 中解析新列**

在 `ImportPurchaseEntryPreview` handler（约第3512行）中，找到解析逻辑，新增对「资产类型」列的解析：

```go
isFixedAsset := true // 默认固定资产
if col == "资产类型" {
    val := strings.TrimSpace(cell)
    if val == "通用资产" {
        isFixedAsset = false
    }
}
```

- [ ] **Step 5: 提交**

```bash
git add web/templates/purchase_entry.html internal/handler/workflow.go
git commit -m "feat: 采购入库页面新增资产类型选择，Excel模板支持"
```

---

### Task 9: 创建步骤2页面模板 workflow_general_receive.html

**Files:**
- Create: `web/templates/workflow_general_receive.html`

- [ ] **Step 1: 创建模板文件**

参考现有 `asset_receive.html` 的布局结构，创建简化版本。核心内容：

```html
{{define "workflow_general_receive.html"}}
<!DOCTYPE html>
<html lang="zh-CN">
{{template "head" .}}
<body>
{{template "navbar" .}}
<div class="container mx-auto px-4 py-6 max-w-5xl">
    <!-- 流程信息头部 -->
    <div class="mb-6">
        <h1 class="text-2xl font-bold">通用资产接收</h1>
        <p class="text-gray-500 mt-1">流程编号：{{.workflow.DisplayNo}}</p>
    </div>

    <!-- 步骤进度条 -->
    <div class="flex items-center mb-6">
        <!-- 4步进度：采购申请 → 资产接收(当前) → IT确认 → 报销 -->
    </div>

    <!-- 采购信息（只读） -->
    <div class="bg-white rounded-lg shadow p-6 mb-4">
        <h2 class="text-lg font-semibold mb-4">采购信息</h2>
        <div class="grid grid-cols-2 gap-4">
            <div><span class="text-gray-500">合同名称：</span>{{.workflow.FormData.contract_name}}</div>
            <div><span class="text-gray-500">合同编号：</span>{{.workflow.FormData.contract_no}}</div>
            <div><span class="text-gray-500">供应商：</span>{{.workflow.FormData.supplier}}</div>
            <div><span class="text-gray-500">联系人：</span>{{.workflow.FormData.supplier_contact}}</div>
        </div>
    </div>

    <!-- 通用资产清单（只读） -->
    <div class="bg-white rounded-lg shadow p-6 mb-4">
        <h2 class="text-lg font-semibold mb-4">通用资产清单</h2>
        <table class="w-full">
            <thead>
                <tr>
                    <th>类别</th><th>名称</th><th>品牌</th><th>型号</th>
                    <th>数量</th><th>单价</th><th>备注</th>
                </tr>
            </thead>
            <tbody>
            {{range .workflow.FormData.asset_list}}
                <tr>
                    <td>{{.category}}</td><td>{{.name}}</td>
                    <td>{{.brand}}</td><td>{{.model}}</td>
                    <td>{{.quantity}}</td><td>{{.price}}</td><td>{{.remark}}</td>
                </tr>
            {{end}}
            </tbody>
        </table>
    </div>

    <!-- 处理区域 -->
    <div class="bg-white rounded-lg shadow p-6">
        <textarea name="comment" placeholder="处理意见（可选）" class="w-full border rounded p-2 mb-4"></textarea>
        <div class="flex gap-4">
            <button onclick="handleApprove()" class="bg-green-600 text-white px-6 py-2 rounded">确认接收</button>
            <button onclick="handleReject()" class="bg-red-600 text-white px-6 py-2 rounded">拒绝</button>
        </div>
    </div>
</div>

<script>
const workflowId = '{{.workflow.ID}}';

function handleApprove() {
    submitStep('approve');
}
function handleReject() {
    const comment = document.querySelector('[name="comment"]').value;
    if (!comment.trim()) { alert('拒绝请填写处理意见'); return; }
    submitStep('reject');
}
function submitStep(action) {
    fetch(`/api/workflow/${workflowId}/handle`, {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({
            action: action,
            comment: document.querySelector('[name="comment"]').value,
            form_data: {}
        })
    }).then(r => r.json()).then(data => {
        if (data.code === 0) { alert(data.message); location.href = '/workflow/pending'; }
        else { alert(data.message); }
    });
}
</script>
</body>
</html>
{{end}}
```

注意：实际实现时需参考现有 `asset_receive.html` 的完整结构（包含 CSRF、认证 token、navbar 样式等），此处给出骨架。

- [ ] **Step 2: 提交**

```bash
git add web/templates/workflow_general_receive.html
git commit -m "feat: 新增通用资产接收页面模板"
```

---

### Task 10: 创建步骤3页面模板 workflow_general_it_confirm.html

**Files:**
- Create: `web/templates/workflow_general_it_confirm.html`

- [ ] **Step 1: 创建模板文件**

与步骤2结构类似，但：
- 步骤进度条高亮第3步（IT确认）
- 显示前两步的已处理信息（只读）
- 仅有确认验收/拒绝按钮 + 备注输入
- 无技术规格（CPU/内存/存储/显卡）录入区域

```html
{{define "workflow_general_it_confirm.html"}}
<!-- 骨架同步骤2，区别： -->
<!-- 1. 标题为"通用资产IT确认" -->
<!-- 2. 步骤进度高亮第3步 -->
<!-- 3. 额外显示步骤2的确认信息（只读） -->
<!-- 4. 底部按钮为"确认验收"/"拒绝" -->
<!-- 5. submitStep 提交时可带 verify_comment 字段 -->

<script>
function submitStep(action) {
    fetch(`/api/workflow/${workflowId}/handle`, {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({
            action: action,
            comment: document.querySelector('[name="comment"]').value,
            form_data: { verify_comment: document.querySelector('[name="verify_comment"]')?.value || '' }
        })
    }).then(r => r.json()).then(data => {
        if (data.code === 0) { alert(data.message); location.href = '/workflow/pending'; }
        else { alert(data.message); }
    });
}
</script>
{{end}}
```

- [ ] **Step 2: 提交**

```bash
git add web/templates/workflow_general_it_confirm.html
git commit -m "feat: 新增通用资产IT确认页面模板"
```

---

### Task 11: 创建步骤4页面模板 workflow_general_reimbursement.html

**Files:**
- Create: `web/templates/workflow_general_reimbursement.html`

- [ ] **Step 1: 创建模板文件**

参考现有 `purchase_reimbursement.html`，报销单表单字段相同，但：
- 步骤进度条为4步（非5步）
- 提交成功后显示「流程已完成」（因为步骤4是最后一步）

```html
{{define "workflow_general_reimbursement.html"}}
<!-- 骨架参考 purchase_reimbursement.html，区别： -->
<!-- 1. 标题为"通用资产采购报销" -->
<!-- 2. 步骤进度为4步 -->
<!-- 3. 报销表单字段：报销单号、报销金额、报销日期、合同编号、附件说明、备注 -->
<!-- 4. 提交后成功提示"流程已完成" -->

<script>
function submitStep(action) {
    const formData = {
        reimbursement_no: document.querySelector('[name="reimbursement_no"]').value,
        reimbursement_amount: document.querySelector('[name="reimbursement_amount"]').value,
        reimbursement_date: document.querySelector('[name="reimbursement_date"]').value,
        contract_no: document.querySelector('[name="contract_no"]').value,
        attachment_desc: document.querySelector('[name="attachment_desc"]')?.value || '',
    };
    fetch(`/api/workflow/${workflowId}/handle`, {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({
            action: action,
            comment: document.querySelector('[name="comment"]').value,
            form_data: formData
        })
    }).then(r => r.json()).then(data => {
        if (data.code === 0) {
            alert(data.message);
            location.href = '/workflow/pending';
        } else { alert(data.message); }
    });
}
</script>
{{end}}
```

- [ ] **Step 2: 提交**

```bash
git add web/templates/workflow_general_reimbursement.html
git commit -m "feat: 新增通用资产采购报销页面模板"
```

---

### Task 12: 集成测试与验证

**Files:**
- 无新文件

- [ ] **Step 1: 启动应用**

Run: `cd /Volumes/date/vs/ITAssetPro/ITAssetPro && go run .`
Expected: 应用正常启动，数据库自动迁移新增模板

- [ ] **Step 2: 验证数据库模板**

检查 `workflow_templates` 表是否新增了 `purchase_entry_general` 记录：

Run: `sqlite3 data/itassetpro.db "SELECT id, business_type, name FROM workflow_templates WHERE business_type = 'purchase_entry_general';"`
Expected: 1条记录，名称为"通用资产采购入库流程"

- [ ] **Step 3: 功能验证清单**

在浏览器中依次验证：

1. 访问 `/workflow/purchase-entry`，设备行新增「资产类型」列
2. 混合添加固定资产和通用资产行，提交
3. 验证创建了两个工作流（一个5步、一个4步）
4. 通用资产行访问 `/workflow/:id/general-receive`，步骤2页面正常
5. 通过步骤2后，访问 `/workflow/:id/general-it-confirm`，步骤3页面正常
6. 通过步骤3后，检查 `general_items` 和 `general_stocks` 表数据
7. 访问 `/workflow/:id/general-reimbursement`，步骤4页面正常
8. 通过步骤4后，工作流状态为 completed

- [ ] **Step 4: 最终提交（如有修复）**

```bash
git add -A
git commit -m "fix: 集成测试修复"
```
