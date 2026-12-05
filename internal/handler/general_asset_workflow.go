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

// GeneralPurchaseReceivePage 通用资产采购入库步骤2页面（资产接收）
func (h *WorkflowHandler) GeneralPurchaseReceivePage(c *gin.Context) {
	id := c.Param("id")
	userID := middleware.GetCurrentUserID(c)
	role := middleware.GetCurrentRole(c)
	roles := middleware.GetCurrentRoles(c)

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
	if forbidWorkflowPageIfNoAccess(c, &workflow) {
		return
	}

	c.HTML(http.StatusOK, "workflow_general_receive.html", gin.H{
		"title":         util.TitleWithSystemName("通用资产采购入库 - 资产接收"),
		"page_title":    "通用资产采购入库 - 资产接收",
		"user":          user,
		"role":          role,
		"roles":         roles,
		"workflow":      workflow,
		"roles_str":     strings.Join(roles, ","),
		"business_type": workflow.BusinessType,
	})
}

// GeneralPurchaseITConfirmPage 通用资产采购入库步骤3页面（IT确认）
func (h *WorkflowHandler) GeneralPurchaseITConfirmPage(c *gin.Context) {
	id := c.Param("id")
	userID := middleware.GetCurrentUserID(c)
	role := middleware.GetCurrentRole(c)
	roles := middleware.GetCurrentRoles(c)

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
	if forbidWorkflowPageIfNoAccess(c, &workflow) {
		return
	}

	c.HTML(http.StatusOK, "workflow_general_it_confirm.html", gin.H{
		"title":         util.TitleWithSystemName("通用资产采购入库 - IT确认"),
		"page_title":    "通用资产采购入库 - IT确认",
		"user":          user,
		"role":          role,
		"roles":         roles,
		"workflow":      workflow,
		"roles_str":     strings.Join(roles, ","),
		"business_type": workflow.BusinessType,
	})
}

// GeneralPurchaseReimbursementPage 通用资产采购入库步骤4页面（报销单）
func (h *WorkflowHandler) GeneralPurchaseReimbursementPage(c *gin.Context) {
	id := c.Param("id")
	userID := middleware.GetCurrentUserID(c)
	role := middleware.GetCurrentRole(c)
	roles := middleware.GetCurrentRoles(c)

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
	if forbidWorkflowPageIfNoAccess(c, &workflow) {
		return
	}

	c.HTML(http.StatusOK, "workflow_general_reimbursement.html", gin.H{
		"title":         util.TitleWithSystemName("通用资产采购入库 - 报销单"),
		"page_title":    "通用资产采购入库 - 报销单",
		"user":          user,
		"role":          role,
		"roles":         roles,
		"workflow":      workflow,
		"roles_str":     strings.Join(roles, ","),
		"business_type": workflow.BusinessType,
	})
}

// createGeneralItemsFromWorkflow 从工作流创建通用资产入库记录
func createGeneralItemsFromWorkflow(workflow *model.WorkflowInstance, operatorID int64) error {
	if workflow == nil || workflow.FormData == nil {
		return fmt.Errorf("workflow or form data is empty")
	}

	assetList := normalizeGeneralWorkflowAssetList(workflow.FormData["asset_list"])
	if len(assetList) == 0 {
		return fmt.Errorf("资产列表为空")
	}

	return model.DB.Transaction(func(tx *gorm.DB) error {
		var order model.GeneralInboundOrder
		err := tx.Where("workflow_id = ?", workflow.ID).First(&order).Error
		if err == nil && order.Status == model.GeneralOrderStatusCompleted {
			return nil
		}
		if err != nil && err != gorm.ErrRecordNotFound {
			return fmt.Errorf("查询通用资产入库单失败: %w", err)
		}
		if err == gorm.ErrRecordNotFound {
			order = model.GeneralInboundOrder{
				ID: util.GenerateID(), OrderNo: workflow.ID, Status: model.GeneralOrderStatusPending,
				InitiatorID: workflow.InitiatorID, WorkflowID: workflow.ID,
			}
			if err := tx.Create(&order).Error; err != nil {
				return fmt.Errorf("创建通用资产入库单失败: %w", err)
			}
		}

		inventory := service.NewGeneralInventoryService(tx)
		for index, item := range assetList {
			category := toTrimmedStringValue(item["category"])
			name := toTrimmedStringValue(item["name"])
			if category == "" || name == "" {
				return fmt.Errorf("资产清单第%d行分类和名称不能为空", index+1)
			}
			quantity := 1
			if q, ok := item["quantity"].(int); ok {
				quantity = q
			} else {
				if q := formDataFloat64(item, "quantity"); q > 0 {
					quantity = int(q)
				}
			}
			if quantity <= 0 {
				return fmt.Errorf("资产清单第%d行数量必须大于0", index+1)
			}
			remark := toTrimmedStringValue(item["remark"])
			departmentID := generalWorkflowItemDepartmentID(item)
			attributes := generalWorkflowAttributes(item["attributes"])

			var existingItem model.GeneralItem
			err := tx.Where("category = ? AND name = ?", category, name).First(&existingItem).Error
			itemID := int64(0)

			if err == nil {
				itemID = existingItem.ID
				if existingItem.DepartmentID == nil && departmentID != nil {
					if operationErr := tx.Model(&model.GeneralItem{}).Where("id = ?", itemID).Update("department_id", *departmentID).Error; operationErr != nil {
						return fmt.Errorf("更新通用物料部门失败(%s %s): %w", category, name, operationErr)
					}
				}
			} else if err == gorm.ErrRecordNotFound {
				newItem := model.GeneralItem{
					Category:     category,
					Name:         name,
					Brand:        toTrimmedStringValue(item["brand"]),
					Model:        toTrimmedStringValue(item["model"]),
					Unit:         toTrimmedStringValue(item["unit"]),
					Attributes:   attributes,
					Description:  remark,
					DepartmentID: departmentID,
					Enabled:      true,
				}
				if operationErr := tx.Create(&newItem).Error; operationErr != nil {
					return fmt.Errorf("创建通用物料失败(%s %s): %w", category, name, operationErr)
				}
				itemID = newItem.ID
			} else {
				return fmt.Errorf("查询通用物料失败: %w", err)
			}

			unitPrice := formDataFloat64(item, "unit_price")
			if unitPrice == 0 {
				unitPrice = formDataFloat64(item, "price")
			}
			orderItem := model.GeneralInboundOrderItem{
				ID: util.GenerateID(), OrderID: order.ID, ItemID: itemID, ItemName: name,
				Quantity: quantity, UnitPrice: unitPrice,
			}
			if supplierID := toInt64Value(item["supplier_id"]); supplierID > 0 {
				orderItem.SupplierID = &supplierID
			}
			if err := tx.Create(&orderItem).Error; err != nil {
				return fmt.Errorf("创建通用资产入库明细失败: %w", err)
			}

			batchNo := toTrimmedStringValue(item["batch_no"])
			if batchNo == "" {
				batchNo = fmt.Sprintf("%s-%d", workflow.ID, index+1)
			}
			units := generalWorkflowUnits(item["units"])
			if len(units) == 0 {
				units = generalWorkflowSerialNumbers(item["serial_numbers"])
			}
			if err := inventory.PostInbound(service.GeneralInboundPosting{
				PostingKey: fmt.Sprintf("%s:inbound:%d", workflow.ID, index+1),
				OrderID:    order.ID, ItemID: itemID, Quantity: quantity, BatchNo: batchNo,
				StorageLocation: toTrimmedStringValue(item["storage_location"]), Source: "purchase",
				SupplierID: toInt64Value(item["supplier_id"]), UnitPrice: orderItem.UnitPrice,
				Attributes: attributes, Units: units, OperatorID: operatorID,
			}); err != nil {
				return fmt.Errorf("通用资产入库失败(%s): %w", name, err)
			}
		}
		if err := tx.Model(&order).Update("status", model.GeneralOrderStatusCompleted).Error; err != nil {
			return fmt.Errorf("完成通用资产入库单失败: %w", err)
		}
		return nil
	})
}

func generalWorkflowAttributes(raw interface{}) model.JSONAttributes {
	attributes := model.JSONAttributes{}
	switch values := raw.(type) {
	case map[string]interface{}:
		for key, value := range values {
			attributes[key] = value
		}
	case model.FormData:
		for key, value := range values {
			attributes[key] = value
		}
	case model.JSONAttributes:
		for key, value := range values {
			attributes[key] = value
		}
	}
	return attributes
}

func generalWorkflowUnits(raw interface{}) []service.GeneralUnitInput {
	items := normalizeGeneralWorkflowAssetList(raw)
	units := make([]service.GeneralUnitInput, 0, len(items))
	for _, item := range items {
		units = append(units, service.GeneralUnitInput{
			UnitNo: toTrimmedStringValue(item["unit_no"]), SerialNumber: toTrimmedStringValue(item["serial_number"]),
			Condition: toTrimmedStringValue(item["condition"]), Attributes: generalWorkflowAttributes(item["attributes"]),
		})
	}
	return units
}

func generalWorkflowSerialNumbers(raw interface{}) []service.GeneralUnitInput {
	var values []interface{}
	switch serials := raw.(type) {
	case []interface{}:
		values = serials
	case []string:
		values = make([]interface{}, len(serials))
		for index, serial := range serials {
			values[index] = serial
		}
	}
	units := make([]service.GeneralUnitInput, 0, len(values))
	for _, value := range values {
		if serial := toTrimmedStringValue(value); serial != "" {
			units = append(units, service.GeneralUnitInput{SerialNumber: serial})
		}
	}
	return units
}

func generalWorkflowItemDepartmentID(item map[string]interface{}) *int64 {
	deptID := int64(0)
	if v, ok := item["department_id"]; ok {
		deptID = toInt64Value(v)
	}
	if deptID == 0 {
		if v, ok := item["departmentId"]; ok {
			deptID = toInt64Value(v)
		}
	}
	if deptID <= 0 {
		return nil
	}
	return &deptID
}

func normalizeGeneralWorkflowAssetList(raw interface{}) []map[string]interface{} {
	switch list := raw.(type) {
	case []map[string]interface{}:
		return list
	case []model.FormData:
		items := make([]map[string]interface{}, 0, len(list))
		for _, item := range list {
			items = append(items, map[string]interface{}(item))
		}
		return items
	case []interface{}:
		items := make([]map[string]interface{}, 0, len(list))
		for _, rawItem := range list {
			switch item := rawItem.(type) {
			case map[string]interface{}:
				items = append(items, item)
			case model.FormData:
				items = append(items, map[string]interface{}(item))
			}
		}
		return items
	default:
		return nil
	}
}
