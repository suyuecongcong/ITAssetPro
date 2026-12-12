package handler

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"

	"ITAssetPro/internal/license"
	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"
)

type assetExportField struct {
	Key   string
	Label string
}

var assetTemplateHeaders = []string{
	"资产编号",
	"型号",
	"类别",
	"序列号",
	"品牌",
	"状态",
	"资产归属",
	"责任人",
	"领用部门",
	"存放位置",
	"CPU",
	"内存",
	"存储",
	"显卡",
	"合同编号",
	"供应商",
	"保修年限",
	"保修到期",
	"采购申请单",
	"财务资产编号",
	"原值",
	"净值",
	"发票号",
}

var assetTemplateSampleRow = []interface{}{
	"ASSET-2025-0001",
	"ThinkPad X13",
	"笔记本",
	"SN123456789",
	"Lenovo",
	"在用",
	"公共资产",
	"张三",
	"技术部",
	"上海张江办公区",
	"Intel i5-1240P",
	"16GB",
	"512GB SSD",
	"RTX 4050",
	"HT-2025-001",
	"联想中国",
	3,
	"2028-05-01",
	"PR-2025-009",
	"FA-5566",
	8500.00,
	5200.00,
	"FP-2025-001",
}

var assetExportFieldsDefault = []assetExportField{
	{Key: "asset_no", Label: "资产编号"},
	{Key: "model", Label: "型号"},
	{Key: "category", Label: "类别"},
	{Key: "sn", Label: "序列号"},
	{Key: "brand", Label: "品牌"},
	{Key: "status", Label: "状态"},
	{Key: "ownership", Label: "资产归属"},
	{Key: "responsible", Label: "责任人"},
	{Key: "department", Label: "领用部门"},
	{Key: "location", Label: "存放位置"},
	{Key: "cpu", Label: "CPU"},
	{Key: "memory", Label: "内存"},
	{Key: "storage", Label: "存储"},
	{Key: "gpu", Label: "显卡"},
	{Key: "contract_no", Label: "合同编号"},
	{Key: "supplier", Label: "供应商"},
	{Key: "warranty_years", Label: "保修年限"},
	{Key: "warranty_end", Label: "保修到期"},
	{Key: "purchase_request_no", Label: "采购申请单"},
	{Key: "finance_asset_no", Label: "财务资产编号"},
	{Key: "original_value", Label: "原值"},
	{Key: "net_value", Label: "净值"},
	{Key: "invoice_no", Label: "发票号"},
	{Key: "inbound_date", Label: "入库时间"},
}

// assetExportFieldsExtra 附加可选导出字段：不进入默认导出（保持导出文件可回导），
// 用户在导出字段选择中勾选后才会出现在导出结果中。
var assetExportFieldsExtra = []assetExportField{
	{Key: "asset_level", Label: "资产等级"},
	{Key: "purchase_price", Label: "单价"},
}

var assetExportFieldByKey = func() map[string]assetExportField {
	m := make(map[string]assetExportField, len(assetExportFieldsDefault)+len(assetExportFieldsExtra))
	for _, f := range assetExportFieldsDefault {
		m[f.Key] = f
	}
	for _, f := range assetExportFieldsExtra {
		m[f.Key] = f
	}
	return m
}()

func parseAssetExportFields(raw string) ([]assetExportField, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return assetExportFieldsDefault, nil
	}
	parts := strings.Split(trimmed, ",")
	seen := map[string]bool{}
	result := make([]assetExportField, 0, len(parts))
	for _, p := range parts {
		key := strings.TrimSpace(p)
		if key == "" {
			continue
		}
		if seen[key] {
			continue
		}
		f, ok := assetExportFieldByKey[key]
		if !ok {
			return nil, fmt.Errorf("无效的导出字段: %s", key)
		}
		seen[key] = true
		result = append(result, f)
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("请至少选择一个导出字段")
	}
	return result, nil
}

var statusAliasMap = map[string]string{
	"idle":           model.ITAssetStatusIdle,
	"闲置":             model.ITAssetStatusIdle,
	"in_use":         model.ITAssetStatusInUse,
	"在用":             model.ITAssetStatusInUse,
	"pending_accept": model.ITAssetStatusPendingAccept,
	"待接受":            model.ITAssetStatusPendingAccept,
	"待接收":            model.ITAssetStatusPendingAccept,
	"pending_return": model.ITAssetStatusPendingReturn,
	"待归还":            model.ITAssetStatusPendingReturn,
	"待归还确认":          model.ITAssetStatusPendingReturn,
	"maintenance":    model.ITAssetStatusMaintenance,
	"维修中":            model.ITAssetStatusMaintenance,
	"scrapped":       model.ITAssetStatusScrapped,
	"已报废":            model.ITAssetStatusScrapped,
}

var ownershipAliasMap = map[string]string{
	"public":   model.ITAssetOwnershipPublic,
	"公共":       model.ITAssetOwnershipPublic,
	"公共资产":     model.ITAssetOwnershipPublic,
	"personal": model.ITAssetOwnershipPersonal,
	"个人":       model.ITAssetOwnershipPersonal,
	"个人资产":     model.ITAssetOwnershipPersonal,
}

func mapOwnership(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return model.ITAssetOwnershipPublic, nil
	}
	if mapped, ok := ownershipAliasMap[strings.ToLower(trimmed)]; ok {
		return mapped, nil
	}
	if mapped, ok := ownershipAliasMap[trimmed]; ok {
		return mapped, nil
	}
	return "", fmt.Errorf("不支持的资产归属: %s", value)
}

// AssetImportError 行级错误信息
type AssetImportError struct {
	Row     int               `json:"row"`
	Field   string            `json:"field"`
	Message string            `json:"message"`
	RowData map[string]string `json:"row_data"`
}

// AssetImportResult 导入结果
type AssetImportResult struct {
	TotalRows                int                                  `json:"total_rows"`
	SuccessCount             int                                  `json:"success_count"`
	FailCount                int                                  `json:"fail_count"`
	NeedConfirm              bool                                 `json:"need_confirm"`
	Conflicts                []AssetImportError                   `json:"conflicts"`
	Errors                   []AssetImportError                   `json:"errors"`
	NewCount                 int                                  `json:"new_count"`
	UpdatedCount             int                                  `json:"updated_count"`
	UnchangedCount           int                                  `json:"unchanged_count"`
	SkippedChangeCount       int                                  `json:"skipped_change_count"`
	ChangePreviews           []AssetImportChangePreview           `json:"change_previews"`
	ReceiveConfirmCandidates []AssetImportReceiveConfirmCandidate `json:"receive_confirm_candidates"`
}

type AssetImportChangeField struct {
	Field  string `json:"field"`
	Label  string `json:"label"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type AssetImportChangePreview struct {
	Row       int                      `json:"row"`
	AssetID   string                   `json:"asset_id"`
	AssetNo   string                   `json:"asset_no"`
	AssetName string                   `json:"asset_name"`
	Fields    []AssetImportChangeField `json:"fields"`
}

type AssetImportReceiveConfirmCandidate struct {
	AssetID        string `json:"asset_id"`
	AssetNo        string `json:"asset_no"`
	AssetName      string `json:"asset_name"`
	TargetUserID   string `json:"target_user_id"`
	DepartmentID   string `json:"department_id,omitempty"`
	Location       string `json:"location"`
	ChangeType     string `json:"change_type"`
	ChangeTypeText string `json:"change_type_text"`
}

type HeaderMismatch struct {
	Index    int    `json:"index"`
	Expected string `json:"expected"`
	Actual   string `json:"actual"`
}

type parsedAssetRow struct {
	RowNumber             int
	Asset                 model.ITAsset
	RowData               map[string]string
	OriginalValueProvided bool
	NetValueProvided      bool
	InvoiceNoProvided     bool
	ResponsibleProvided   bool
	DepartmentProvided    bool
}

// ExportTemplate 导出导入模板
func (h *AssetHandler) ExportTemplate(c *gin.Context) {
	if !hasExportPermission(c) {
		util.Forbidden(c, "无权限导出")
		return
	}

	buf := bytes.NewBuffer(nil)
	f := excelize.NewFile()
	sheet := "资产导入模板"
	idx, err := f.NewSheet(sheet)
	if err != nil {
		util.InternalError(c, "创建Excel工作表失败: "+err.Error())
		return
	}
	if exportErr := f.DeleteSheet("Sheet1"); exportErr != nil {
		util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
		return
	}
	f.SetActiveSheet(idx)

	headerStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	for i, header := range assetTemplateHeaders {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		if exportErr := f.SetCellValue(sheet, cell, header); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
		if exportErr := f.SetCellStyle(sheet, cell, cell, headerStyle); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
		col := string(rune('A' + i))
		if exportErr := f.SetColWidth(sheet, col, col, 18); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
	}
	for i, value := range assetTemplateSampleRow {
		cell, _ := excelize.CoordinatesToCellName(i+1, 2)
		if exportErr := f.SetCellValue(sheet, cell, value); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
	}

	if err := f.Write(buf); err != nil {
		util.InternalError(c, "生成模板失败: "+err.Error())
		return
	}

	fileName := url.QueryEscape("资产信息模板.xlsx")
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", fileName))
	c.Writer.WriteHeader(http.StatusOK)
	_, _ = c.Writer.Write(buf.Bytes())
}

// ExportData 导出资产数据
func (h *AssetHandler) ExportData(c *gin.Context) {
	if !hasExportPermission(c) {
		util.Forbidden(c, "无权限导出")
		return
	}

	fields, err := parseAssetExportFields(c.Query("fields"))
	if err != nil {
		util.BadRequest(c, err.Error())
		return
	}

	query := buildAssetListQuery(c)
	var assets []model.ITAsset
	dataQuery := query
	if strings.TrimSpace(c.Query("keyword")) != "" {
		dataQuery = dataQuery.Select("it_assets.*")
	}
	if queryErr := dataQuery.Preload("ResponsibleUser").Preload("ResponsibleDepartment").Preload("PendingUser").Order("created_at DESC").Find(&assets).Error; queryErr != nil {
		util.InternalError(c, "加载导出资产失败: "+queryErr.Error())
		return
	}
	columns, departmentPaths, err := buildAssetExportColumns(fields, assets)
	if err != nil {
		util.InternalError(c, "加载导出部门层级失败: "+err.Error())
		return
	}

	LogOperationWithDetail(
		c,
		model.OpTypeAssetExport,
		"asset",
		"-",
		"资产清单",
		fmt.Sprintf("导出资产清单：%d条", len(assets)),
		gin.H{
			"row_count": len(assets),
			"filters": gin.H{
				"keyword":    strings.TrimSpace(c.Query("keyword")),
				"status":     strings.TrimSpace(c.Query("status")),
				"assignee":   strings.TrimSpace(c.Query("assignee")),
				"department": strings.TrimSpace(c.Query("department")),
			},
		},
	)

	f := excelize.NewFile()
	sheet := "资产清单"
	idx, err := f.NewSheet(sheet)
	if err != nil {
		util.InternalError(c, "创建Excel工作表失败: "+err.Error())
		return
	}
	if exportErr := f.DeleteSheet("Sheet1"); exportErr != nil {
		util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
		return
	}
	f.SetActiveSheet(idx)

	headerStyle, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	for i, field := range columns {
		header := field.Label
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		if exportErr := f.SetCellValue(sheet, cell, header); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
		if exportErr := f.SetCellStyle(sheet, cell, cell, headerStyle); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
		col, exportErr := excelize.ColumnNumberToName(i + 1)
		if exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
		if exportErr := f.SetColWidth(sheet, col, col, 18); exportErr != nil {
			util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
			return
		}
	}
	categoryLabelMap := make(map[string]string)
	for _, category := range model.AssetCategoryOptions() {
		value := strings.ToLower(strings.TrimSpace(category.Value))
		label := strings.TrimSpace(category.Label)
		if value != "" && label != "" {
			categoryLabelMap[value] = label
		}
	}

	for rowIdx, asset := range assets {
		row := rowIdx + 2
		warrantyEnd := ""
		if asset.WarrantyEndDate != nil {
			warrantyEnd = asset.WarrantyEndDate.Format("2006-01-02")
		} else if asset.PurchaseDate != nil && asset.WarrantyYears > 0 {
			end := asset.PurchaseDate.AddDate(asset.WarrantyYears, 0, 0)
			warrantyEnd = end.Format("2006-01-02")
		} else if !asset.CreatedAt.IsZero() && asset.WarrantyYears > 0 {
			end := asset.CreatedAt.AddDate(asset.WarrantyYears, 0, 0)
			warrantyEnd = end.Format("2006-01-02")
		}
		specs := asset.Specifications
		for colIdx, field := range columns {
			var value interface{}
			switch field.Key {
			case "asset_no":
				value = asset.AssetNo
			case "model":
				value = asset.Model
			case "category":
				categoryKey := strings.ToLower(strings.TrimSpace(asset.Category))
				if label := categoryLabelMap[categoryKey]; label != "" {
					value = label
				} else {
					value = asset.Category
				}
			case "sn":
				value = asset.SN
			case "brand":
				value = asset.Brand
			case "status":
				value = asset.GetStatusName()
			case "ownership":
				value = asset.GetOwnershipName()
			case "responsible":
				value = safeUserName(assetExportUser(asset))
			case "department":
				value = ""
				if field.DepartmentLevel <= len(departmentPaths[rowIdx]) {
					value = departmentPaths[rowIdx][field.DepartmentLevel-1]
				}
			case "location":
				value = asset.Location
			case "cpu":
				value = specs.CPU
			case "memory":
				value = specs.Memory
			case "storage":
				value = specs.Storage
			case "gpu":
				value = specs.GPU
			case "contract_no":
				value = asset.ContractNo
			case "supplier":
				value = asset.Supplier
			case "warranty_years":
				value = asset.WarrantyYears
			case "warranty_end":
				value = warrantyEnd
			case "purchase_request_no":
				value = asset.PurchaseRequestNo
			case "asset_level":
				value = model.AssetLevelName(asset.AssetLevel)
			case "purchase_price":
				value = asset.PurchasePrice
			case "finance_asset_no":
				value = asset.FinanceAssetNo
			case "original_value":
				value = asset.OriginalValue
			case "net_value":
				value = asset.NetValue
			case "invoice_no":
				value = asset.InvoiceNo
			case "inbound_date":
				if asset.InboundDate != nil {
					value = asset.InboundDate.Format("2006-01-02")
				}
			default:
				value = ""
			}
			// 空值保留为空单元格，避免部分预览器把空共享字符串的索引显示为数字。
			if text, ok := value.(string); ok && text == "" {
				continue
			}
			cell, _ := excelize.CoordinatesToCellName(colIdx+1, row)
			if exportErr := f.SetCellValue(sheet, cell, value); exportErr != nil {
				util.InternalError(c, "生成Excel文件失败: "+exportErr.Error())
				return
			}
		}
	}

	buf := new(bytes.Buffer)
	if err := f.Write(buf); err != nil {
		util.InternalError(c, "导出失败: "+err.Error())
		return
	}

	ts := time.Now().Format("20060102")
	fileName := url.QueryEscape(fmt.Sprintf("资产清单_%s.xlsx", ts))
	c.Header("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename*=UTF-8''%s", fileName))
	c.Writer.WriteHeader(http.StatusOK)
	_, _ = c.Writer.Write(buf.Bytes())
}

// Import 导入资产
func (h *AssetHandler) Import(c *gin.Context) {
	if !hasImportPermission(c) {
		util.Forbidden(c, "无权限导入")
		return
	}

	scopedDeptIDs, scoped := getITEngineerScopedDepartmentIDs(c)
	scopedLocations, hasLocationScope := getLocationScopedNames(c)
	scopeSet := map[int64]struct{}{}
	operatorID := middleware.GetCurrentUserID(c)
	var operatorDeptID *int64
	if operatorID > 0 {
		if deptID, err := model.GetUserDepartmentID(operatorID); err == nil && deptID > 0 {
			operatorDeptID = &deptID
		}
	}
	if scoped {
		if len(scopedDeptIDs) == 0 {
			util.Forbidden(c, "无法识别部门权限范围")
			return
		}
		for _, did := range scopedDeptIDs {
			if did <= 0 {
				continue
			}
			scopeSet[did] = struct{}{}
		}
		if len(scopeSet) == 0 {
			util.Forbidden(c, "无法识别部门权限范围")
			return
		}
	}

	formFile, err := c.FormFile("file")
	if err != nil {
		switch {
		case errors.Is(err, http.ErrMissingFile):
			util.BadRequest(c, "请上传Excel文件")
		case errors.Is(err, multipart.ErrMessageTooLarge):
			util.BadRequest(c, "上传表单字段过多或内容过大，请刷新页面后重新选择Excel文件导入")
		default:
			util.BadRequest(c, "无法解析上传表单，请重新选择Excel文件导入")
		}
		return
	}
	fileName := ""
	fileSize := int64(0)
	if formFile != nil {
		fileName = strings.TrimSpace(formFile.Filename)
		fileSize = formFile.Size
	}
	importMode := strings.ToLower(strings.TrimSpace(c.PostForm("mode")))
	if importMode == "" {
		if strings.TrimSpace(c.PostForm("confirm")) == "1" {
			importMode = "commit"
		} else {
			importMode = "preview"
		}
	}
	if importMode != "preview" && importMode != "commit" {
		util.BadRequest(c, "无效的导入模式")
		return
	}
	selectedChangeRows := parseAssetImportSelectedRows(c)
	replaceAllChanges := strings.TrimSpace(c.PostForm("replace_all")) == "1" ||
		strings.EqualFold(strings.TrimSpace(c.PostForm("confirm_changes")), "all")

	// 校验上传文件大小（不超过10MB）
	const maxImportSize = 10 << 20 // 10MB
	if formFile.Size > maxImportSize {
		util.BadRequest(c, "文件大小不能超过10MB")
		return
	}

	if ext := strings.ToLower(filepath.Ext(formFile.Filename)); ext != ".xlsx" {
		util.BadRequest(c, "仅支持.xlsx文件")
		return
	}

	opened, err := formFile.Open()
	if err != nil {
		util.BadRequest(c, "无法读取上传文件")
		return
	}
	defer opened.Close()

	// 校验文件实际内容类型（防止扩展名伪造）
	head := make([]byte, 512)
	n, _ := opened.Read(head)
	if n > 0 {
		detected := http.DetectContentType(head[:n])
		if detected != "application/zip" &&
			detected != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" &&
			!strings.HasPrefix(detected, "application/octet-stream") {
			util.BadRequest(c, "文件内容不是有效的Excel格式")
			return
		}
	}
	if seeker, ok := opened.(interface {
		Seek(int64, int) (int64, error)
	}); ok {
		if _, seekErr := seeker.Seek(0, 0); seekErr != nil {
			util.BadRequest(c, "读取导入文件失败: "+seekErr.Error())
			return
		}
	}

	f, err := excelize.OpenReader(opened)
	if err != nil {
		util.BadRequest(c, "Excel解析失败: "+err.Error())
		return
	}

	sheetName := f.GetSheetName(0)
	if sheetName == "" {
		util.BadRequest(c, "Excel中没有可用工作表")
		return
	}

	rows, err := f.GetRows(sheetName)
	if err != nil {
		util.BadRequest(c, "读取Excel内容失败")
		return
	}
	if len(rows) < 2 {
		util.BadRequest(c, "Excel中没有可用数据")
		return
	}

	rows, departmentPaths := normalizeAssetDepartmentImport(rows)
	headerRow := normalizeRow(rows[0], len(assetTemplateHeaders))
	if mismatches := validateHeaderRow(headerRow); len(mismatches) > 0 && !hasSameHeadersIgnoreOrder(headerRow) {
		c.JSON(http.StatusBadRequest, util.Response{
			Code:    400,
			Message: "表头格式不正确，请使用最新模板",
			Data: gin.H{
				"error":      "header_mismatch",
				"mismatches": mismatches,
				"expected":   assetTemplateHeaders,
				"actual":     headerRow,
			},
		})
		return
	}

	var (
		parsedRows []*parsedAssetRow
		allErrors  []AssetImportError
		assetNos   []string
		sns        []string
		seenNos    = map[string]bool{}
		seenSNs    = map[string]bool{}
	)

	// 预加载部门信息，用于分级部门匹配与校验
	var allDepartments []model.Department
	if err := model.DB.Find(&allDepartments).Error; err != nil {
		util.InternalError(c, "加载部门信息失败: "+err.Error())
		return
	}
	deptMap := buildDepartmentMap(allDepartments)

	for idx, row := range rows[1:] {
		rowNumber := idx + 2
		normalized := normalizeRow(row, len(assetTemplateHeaders))
		if isRowEmpty(normalized) {
			continue
		}
		rowData := rowToMap(normalized, headerRow)
		var departmentPath []string
		if departmentPaths != nil {
			departmentPath = departmentPaths[idx+1]
		}
		parsed, errs := parseAssetRow(rowNumber, rowData, deptMap, departmentPath)
		if len(errs) > 0 {
			allErrors = append(allErrors, errs...)
			continue
		}
		if seenNos[parsed.Asset.AssetNo] {
			allErrors = append(allErrors, AssetImportError{
				Row:     rowNumber,
				Field:   "资产编号",
				Message: "当前文件中资产编号重复",
				RowData: rowData,
			})
			continue
		}
		if seenSNs[parsed.Asset.SN] {
			allErrors = append(allErrors, AssetImportError{
				Row:     rowNumber,
				Field:   "序列号",
				Message: "当前文件中序列号重复",
				RowData: rowData,
			})
			continue
		}
		seenNos[parsed.Asset.AssetNo] = true
		seenSNs[parsed.Asset.SN] = true
		if scoped && operatorDeptID != nil && parsed.Asset.Status == model.ITAssetStatusIdle && parsed.Asset.ResponsibleDepartmentID == nil && parsed.Asset.PendingDepartmentID == nil && parsed.Asset.ResponsibleUserID == nil && parsed.Asset.PendingUserID == nil {
			parsed.Asset.ResponsibleDepartmentID = operatorDeptID
		}
		if scoped {
			if !assetBelongsToScopedDepartments(scopedDeptIDs, &parsed.Asset) && !isScopedAssetImportPendingAssignee(scopedDeptIDs, &parsed.Asset) {
				allErrors = append(allErrors, AssetImportError{
					Row:     rowNumber,
					Field:   "领用部门/责任人",
					Message: "仅允许导入被管理部门人员资产",
					RowData: rowData,
				})
				continue
			}
		}
		if hasLocationScope && len(scopedLocations) > 0 && !assetBelongsToScopedLocations(scopedLocations, &parsed.Asset) {
			allErrors = append(allErrors, AssetImportError{
				Row:     rowNumber,
				Field:   "存放位置",
				Message: "仅允许导入自己负责存放位置的资产",
				RowData: rowData,
			})
			continue
		}
		parsedRows = append(parsedRows, parsed)
		assetNos = append(assetNos, parsed.Asset.AssetNo)
		sns = append(sns, parsed.Asset.SN)
	}

	existingByNo := fetchExistingAssetsByAssetNo(assetNos)
	existingBySN := fetchExistingAssetsBySN(sns)

	// 已有资产的更新不增加数量；只为编号和序列号均未匹配的新增行预检额度。
	newAssetCount := 0
	for _, row := range parsedRows {
		_, hasNo := existingByNo[row.Asset.AssetNo]
		_, hasSN := existingBySN[row.Asset.SN]
		if !hasNo && !hasSN {
			newAssetCount++
		}
	}
	if err := license.CheckAssetQuotaBatch(newAssetCount); err != nil {
		util.BadRequest(c, err.Error())
		return
	}

	var successCount int
	var newCount int
	var updatedCount int
	var unchangedCount int
	var skippedChangeCount int
	changePreviews := make([]AssetImportChangePreview, 0)
	conflicts := make([]AssetImportError, 0)
	receiveConfirmCandidateMap := map[int64]AssetImportReceiveConfirmCandidate{}
	addReceiveConfirmCandidate := func(asset *model.ITAsset, changeType string) {
		if asset == nil || asset.ID == 0 || asset.ResponsibleUserID == nil || *asset.ResponsibleUserID <= 0 {
			return
		}
		if asset.Status == model.ITAssetStatusScrapped || asset.Status == model.ITAssetStatusMaintenance {
			return
		}
		location := strings.TrimSpace(asset.Location)
		if location == "" {
			return
		}
		changeType = strings.TrimSpace(strings.ToLower(changeType))
		if changeType != "new" && changeType != "updated" {
			changeType = "updated"
		}
		changeTypeText := "变更"
		if changeType == "new" {
			changeTypeText = "新增"
		}
		candidate := AssetImportReceiveConfirmCandidate{
			AssetID:        fmt.Sprintf("%d", asset.ID),
			AssetNo:        strings.TrimSpace(asset.AssetNo),
			AssetName:      strings.TrimSpace(asset.Name),
			TargetUserID:   fmt.Sprintf("%d", *asset.ResponsibleUserID),
			Location:       location,
			ChangeType:     changeType,
			ChangeTypeText: changeTypeText,
		}
		if asset.ResponsibleDepartmentID != nil && *asset.ResponsibleDepartmentID > 0 {
			candidate.DepartmentID = fmt.Sprintf("%d", *asset.ResponsibleDepartmentID)
		}
		receiveConfirmCandidateMap[asset.ID] = candidate
	}

	for _, row := range parsedRows {
		if row == nil {
			continue
		}
		byNo, hasNo := existingByNo[row.Asset.AssetNo]
		bySN, hasSN := existingBySN[row.Asset.SN]

		var target *model.ITAsset
		if hasNo && hasSN {
			if byNo.ID != bySN.ID {
				allErrors = append(allErrors, AssetImportError{
					Row:     row.RowNumber,
					Field:   "资产编号/序列号",
					Message: "资产编号与序列号分别命中不同资产",
					RowData: row.RowData,
				})
				continue
			}
			target = &byNo
		} else if hasNo {
			target = &byNo
		} else if hasSN {
			target = &bySN
		}

		if scoped && target != nil {
			if !assetBelongsToScopedDepartments(scopedDeptIDs, target) {
				allErrors = append(allErrors, AssetImportError{
					Row:     row.RowNumber,
					Field:   "领用部门",
					Message: "仅允许更新被管理部门资产",
					RowData: row.RowData,
				})
				continue
			}
		}
		if scoped && !assetBelongsToScopedDepartments(scopedDeptIDs, &row.Asset) && !isAssetImportPendingAssignee(target, &row.Asset) {
			allErrors = append(allErrors, AssetImportError{
				Row:     row.RowNumber,
				Field:   "领用部门/责任人",
				Message: "仅允许导入被管理部门人员资产",
				RowData: row.RowData,
			})
			continue
		}
		if hasLocationScope && len(scopedLocations) > 0 {
			if target != nil && !assetBelongsToScopedLocations(scopedLocations, target) {
				allErrors = append(allErrors, AssetImportError{
					Row:     row.RowNumber,
					Field:   "存放位置",
					Message: "仅允许更新自己负责存放位置的资产",
					RowData: row.RowData,
				})
				continue
			}
			if !assetBelongsToScopedLocations(scopedLocations, &row.Asset) {
				allErrors = append(allErrors, AssetImportError{
					Row:     row.RowNumber,
					Field:   "存放位置",
					Message: "仅允许导入自己负责存放位置的资产",
					RowData: row.RowData,
				})
				continue
			}
		}
		if target == nil {
			if importMode == "preview" {
				newCount++
				continue
			}
			if err := model.DB.Transaction(func(tx *gorm.DB) error {
				if err := tx.Create(&row.Asset).Error; err != nil {
					return err
				}
				if operatorID <= 0 {
					return nil
				}
				flow := model.ITAssetFlow{
					ID:         util.GenerateID(),
					AssetID:    row.Asset.ID,
					FlowType:   model.ITFlowTypeInbound,
					OperatorID: operatorID,
					Reason:     "导入资产入库",
				}
				return tx.Create(&flow).Error
			}); err != nil {
				allErrors = append(allErrors, AssetImportError{
					Row:     row.RowNumber,
					Field:   "资产编号",
					Message: "写入数据库失败: " + err.Error(),
					RowData: row.RowData,
				})
				continue
			}
			newCount++
			addReceiveConfirmCandidate(&row.Asset, "new")
			successCount++
			continue
		}

		updatedAsset := prepareAssetImportUpdate(target, row)
		changeFields := buildAssetImportChangeFields(target, &updatedAsset)
		if len(changeFields) == 0 {
			unchangedCount++
			continue
		}
		preview := AssetImportChangePreview{
			Row:       row.RowNumber,
			AssetID:   fmt.Sprintf("%d", target.ID),
			AssetNo:   strings.TrimSpace(target.AssetNo),
			AssetName: strings.TrimSpace(target.Name),
			Fields:    changeFields,
		}
		changePreviews = append(changePreviews, preview)

		if importMode == "preview" {
			updatedCount++
			conflicts = append(conflicts, AssetImportError{
				Row:     row.RowNumber,
				Field:   "变更字段",
				Message: formatAssetImportChangeSummary(changeFields),
				RowData: row.RowData,
			})
			continue
		}
		if !replaceAllChanges {
			if _, selected := selectedChangeRows[row.RowNumber]; !selected {
				skippedChangeCount++
				continue
			}
		}

		flow := newAssetImportUpdateFlow(operatorID, row.RowNumber, target, &updatedAsset, changeFields)
		if err := model.DB.Transaction(func(tx *gorm.DB) error {
			if err := tx.Save(&updatedAsset).Error; err != nil {
				return err
			}
			return tx.Create(&flow).Error
		}); err != nil {
			allErrors = append(allErrors, AssetImportError{
				Row:     row.RowNumber,
				Field:   "资产编号",
				Message: "更新资产失败: " + err.Error(),
				RowData: row.RowData,
			})
			continue
		}
		updatedCount++
		addReceiveConfirmCandidate(&updatedAsset, "updated")
		successCount++
	}

	failRowSet := map[int]struct{}{}
	for _, e := range allErrors {
		failRowSet[e.Row] = struct{}{}
	}
	candidateIDs := make([]int64, 0, len(receiveConfirmCandidateMap))
	for id := range receiveConfirmCandidateMap {
		candidateIDs = append(candidateIDs, id)
	}
	sort.Slice(candidateIDs, func(i, j int) bool { return candidateIDs[i] < candidateIDs[j] })
	receiveConfirmCandidates := make([]AssetImportReceiveConfirmCandidate, 0, len(candidateIDs))
	for _, id := range candidateIDs {
		receiveConfirmCandidates = append(receiveConfirmCandidates, receiveConfirmCandidateMap[id])
	}

	result := AssetImportResult{
		TotalRows:                len(parsedRows),
		SuccessCount:             successCount,
		FailCount:                len(failRowSet),
		NeedConfirm:              importMode == "preview" && len(changePreviews) > 0,
		Conflicts:                conflicts,
		Errors:                   allErrors,
		NewCount:                 newCount,
		UpdatedCount:             updatedCount,
		UnchangedCount:           unchangedCount,
		SkippedChangeCount:       skippedChangeCount,
		ChangePreviews:           changePreviews,
		ReceiveConfirmCandidates: receiveConfirmCandidates,
	}

	LogOperationWithDetail(
		c,
		model.OpTypeAssetImport,
		"asset",
		"-",
		"资产导入",
		fmt.Sprintf("资产导入%s：文件%s，总行%d，新增%d，变更%d，无变化%d，失败%d，需要确认：%v", importMode, safeFileNameForLog(formFile), result.TotalRows, result.NewCount, result.UpdatedCount, result.UnchangedCount, result.FailCount, result.NeedConfirm),
		gin.H{
			"file": gin.H{
				"name": fileName,
				"size": fileSize,
			},
			"total_rows":           result.TotalRows,
			"success":              result.SuccessCount,
			"fail":                 result.FailCount,
			"new_count":            result.NewCount,
			"updated_count":        result.UpdatedCount,
			"unchanged_count":      result.UnchangedCount,
			"skipped_change_count": result.SkippedChangeCount,
			"need_confirm":         result.NeedConfirm,
			"conflicts":            result.Conflicts,
			"errors":               result.Errors,
		},
	)

	message := "导入完成"
	if importMode == "preview" {
		message = "导入检测完成"
	}
	util.SuccessWithMessage(c, message, result)
}

func safeFileNameForLog(fh *multipart.FileHeader) string {
	if fh == nil {
		return "-"
	}
	name := strings.TrimSpace(fh.Filename)
	if name == "" {
		return "-"
	}
	return name
}

func parseAssetImportSelectedRows(c *gin.Context) map[int]struct{} {
	selected := make(map[int]struct{})
	for _, key := range []string{"change_rows", "replace_rows"} {
		for _, raw := range c.PostFormArray(key) {
			for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ';' }) {
				rowNumber, err := strconv.Atoi(strings.TrimSpace(part))
				if err == nil && rowNumber > 1 {
					selected[rowNumber] = struct{}{}
				}
			}
		}
	}
	return selected
}

func fetchExistingAssetsByAssetNo(assetNos []string) map[string]model.ITAsset {
	result := make(map[string]model.ITAsset, len(assetNos))
	if len(assetNos) == 0 {
		return result
	}
	var assets []model.ITAsset
	model.DB.Unscoped().Where("asset_no IN ?", assetNos).Find(&assets)
	for _, a := range assets {
		result[a.AssetNo] = a
	}
	return result
}

func fetchExistingAssetsBySN(sns []string) map[string]model.ITAsset {
	result := make(map[string]model.ITAsset, len(sns))
	if len(sns) == 0 {
		return result
	}
	var assets []model.ITAsset
	model.DB.Unscoped().Where("sn IN ?", sns).Find(&assets)
	for _, a := range assets {
		result[a.SN] = a
	}
	return result
}

func prepareAssetImportUpdate(target *model.ITAsset, row *parsedAssetRow) model.ITAsset {
	updated := *target
	updated.AssetNo = row.Asset.AssetNo
	updated.Name = row.Asset.Name
	updated.Model = row.Asset.Model
	updated.Category = row.Asset.Category
	updated.Ownership = row.Asset.Ownership
	updated.SN = row.Asset.SN
	updated.Brand = row.Asset.Brand
	updated.Status = row.Asset.Status
	updated.Location = row.Asset.Location
	updated.Specifications = row.Asset.Specifications
	updated.ContractNo = row.Asset.ContractNo
	updated.Supplier = row.Asset.Supplier
	updated.WarrantyYears = row.Asset.WarrantyYears
	updated.WarrantyEndDate = row.Asset.WarrantyEndDate
	updated.PurchaseRequestNo = row.Asset.PurchaseRequestNo
	updated.FinanceAssetNo = row.Asset.FinanceAssetNo
	updated.ResponsibleUserID = row.Asset.ResponsibleUserID
	updated.ResponsibleDepartmentID = row.Asset.ResponsibleDepartmentID
	// 导出展示的待接收人重新导入时，不应提前完成资产接受或转移。
	if isAssetImportPendingAssignee(target, &row.Asset) {
		updated.ResponsibleUserID = target.ResponsibleUserID
		updated.ResponsibleDepartmentID = target.ResponsibleDepartmentID
	}
	if row.OriginalValueProvided {
		updated.OriginalValue = row.Asset.OriginalValue
	}
	if row.NetValueProvided {
		updated.NetValue = row.Asset.NetValue
	}
	if row.InvoiceNoProvided {
		updated.InvoiceNo = row.Asset.InvoiceNo
	}
	return updated
}

func isAssetImportPendingAssignee(target, imported *model.ITAsset) bool {
	return target != nil && imported != nil && target.PendingUserID != nil && *target.PendingUserID > 0 &&
		target.Status == imported.Status && sameAssetImportInt64Ptr(target.PendingUserID, imported.ResponsibleUserID)
}

func isScopedAssetImportPendingAssignee(departmentIDs []int64, imported *model.ITAsset) bool {
	var targets []model.ITAsset
	if err := model.DB.Unscoped().Where("asset_no = ? OR sn = ?", imported.AssetNo, imported.SN).Find(&targets).Error; err != nil || len(targets) != 1 {
		return false
	}
	return isAssetImportPendingAssignee(&targets[0], imported) && assetBelongsToScopedDepartments(departmentIDs, &targets[0])
}

func buildAssetImportChangeFields(before, after *model.ITAsset) []AssetImportChangeField {
	if before == nil || after == nil {
		return nil
	}
	fields := make([]AssetImportChangeField, 0)
	add := func(field, label, beforeValue, afterValue string) {
		if beforeValue == afterValue {
			return
		}
		fields = append(fields, AssetImportChangeField{
			Field:  field,
			Label:  label,
			Before: beforeValue,
			After:  afterValue,
		})
	}

	add("asset_no", "资产编号", before.AssetNo, after.AssetNo)
	add("name", "资产名称", before.Name, after.Name)
	add("model", "型号", before.Model, after.Model)
	add("category", "类别", before.GetCategoryName(), after.GetCategoryName())
	add("sn", "序列号", before.SN, after.SN)
	add("brand", "品牌", before.Brand, after.Brand)
	add("status", "状态", before.GetStatusName(), after.GetStatusName())
	add("ownership", "资产归属", before.GetOwnershipName(), after.GetOwnershipName())
	if !sameAssetImportInt64Ptr(before.ResponsibleUserID, after.ResponsibleUserID) {
		add("responsible_user_id", "责任人", resolveAssetImportUserName(before.ResponsibleUserID), resolveAssetImportUserName(after.ResponsibleUserID))
	}
	if !sameAssetImportInt64Ptr(before.ResponsibleDepartmentID, after.ResponsibleDepartmentID) {
		add("responsible_department_id", "领用部门", resolveAssetImportDepartmentName(before.ResponsibleDepartmentID), resolveAssetImportDepartmentName(after.ResponsibleDepartmentID))
	}
	add("location", "存放位置", before.Location, after.Location)
	add("spec.cpu", "CPU", before.Specifications.CPU, after.Specifications.CPU)
	add("spec.memory", "内存", before.Specifications.Memory, after.Specifications.Memory)
	add("spec.storage", "存储", before.Specifications.Storage, after.Specifications.Storage)
	add("spec.gpu", "显卡", before.Specifications.GPU, after.Specifications.GPU)
	add("contract_no", "合同编号", before.ContractNo, after.ContractNo)
	add("supplier", "供应商", before.Supplier, after.Supplier)
	add("warranty_years", "保修年限", strconv.Itoa(before.WarrantyYears), strconv.Itoa(after.WarrantyYears))
	add("warranty_end_date", "保修到期", formatAssetImportDate(before.WarrantyEndDate), formatAssetImportDate(after.WarrantyEndDate))
	add("purchase_request_no", "采购申请单", before.PurchaseRequestNo, after.PurchaseRequestNo)
	add("finance_asset_no", "财务资产编号", before.FinanceAssetNo, after.FinanceAssetNo)
	add("original_value", "原值", strconv.FormatFloat(before.OriginalValue, 'f', 2, 64), strconv.FormatFloat(after.OriginalValue, 'f', 2, 64))
	add("net_value", "净值", strconv.FormatFloat(before.NetValue, 'f', 2, 64), strconv.FormatFloat(after.NetValue, 'f', 2, 64))
	add("invoice_no", "发票号", before.InvoiceNo, after.InvoiceNo)
	return fields
}

func sameAssetImportInt64Ptr(left, right *int64) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}

func resolveAssetImportUserName(id *int64) string {
	if id == nil || *id <= 0 {
		return ""
	}
	var user model.User
	if err := model.DB.Select("real_name", "username").First(&user, *id).Error; err != nil {
		return fmt.Sprintf("ID:%d", *id)
	}
	if name := strings.TrimSpace(user.RealName); name != "" {
		return name
	}
	return strings.TrimSpace(user.Username)
}

func resolveAssetImportDepartmentName(id *int64) string {
	if id == nil || *id <= 0 {
		return ""
	}
	var department model.Department
	if err := model.DB.Select("name").First(&department, *id).Error; err != nil {
		return fmt.Sprintf("ID:%d", *id)
	}
	return strings.TrimSpace(department.Name)
}

func formatAssetImportDate(value *time.Time) string {
	if value == nil {
		return ""
	}
	return value.Format("2006-01-02")
}

func displayAssetImportChangeValue(value string) string {
	if strings.TrimSpace(value) == "" {
		return "（空）"
	}
	return value
}

func formatAssetImportChangeSummary(fields []AssetImportChangeField) string {
	parts := make([]string, 0, len(fields))
	for _, field := range fields {
		parts = append(parts, fmt.Sprintf("%s：%s → %s", field.Label, displayAssetImportChangeValue(field.Before), displayAssetImportChangeValue(field.After)))
	}
	return strings.Join(parts, "；")
}

func newAssetImportUpdateFlow(operatorID int64, rowNumber int, before, after *model.ITAsset, fields []AssetImportChangeField) model.ITAssetFlow {
	beforeSnapshot := make(map[string]string, len(fields))
	afterSnapshot := make(map[string]string, len(fields))
	remarkParts := make([]string, 0, len(fields))
	for _, field := range fields {
		beforeSnapshot[field.Field] = field.Before
		afterSnapshot[field.Field] = field.After
		remarkParts = append(remarkParts, fmt.Sprintf("%s：%s → %s", field.Label, displayAssetImportChangeValue(field.Before), displayAssetImportChangeValue(field.After)))
	}
	beforeJSON, _ := json.Marshal(beforeSnapshot)
	afterJSON, _ := json.Marshal(afterSnapshot)
	flow := model.ITAssetFlow{
		ID:             util.GenerateID(),
		AssetID:        after.ID,
		FlowType:       model.ITFlowTypeUpdate,
		OperatorID:     operatorID,
		Reason:         fmt.Sprintf("Excel导入变更（第%d行）", rowNumber),
		Remark:         strings.Join(remarkParts, "\n"),
		SnapshotBefore: string(beforeJSON),
		SnapshotAfter:  string(afterJSON),
	}
	if !sameAssetImportInt64Ptr(before.ResponsibleUserID, after.ResponsibleUserID) {
		flow.FromUserID = before.ResponsibleUserID
		flow.ToUserID = after.ResponsibleUserID
	}
	if !sameAssetImportInt64Ptr(before.ResponsibleDepartmentID, after.ResponsibleDepartmentID) {
		flow.FromDeptID = before.ResponsibleDepartmentID
		flow.ToDeptID = after.ResponsibleDepartmentID
	}
	return flow
}

func buildAssetListQuery(c *gin.Context) *gorm.DB {
	userID := middleware.GetCurrentUserID(c)
	status := c.Query("status")
	keyword := c.Query("keyword")
	category := strings.TrimSpace(c.Query("category"))
	respDeptIDStr := strings.TrimSpace(c.Query("responsible_department_id"))
	warrantyScope := strings.TrimSpace(strings.ToLower(c.Query("warranty")))

	query := model.DB.Model(&model.ITAsset{})
	if status != "" {
		query = query.Where("status = ?", status)
	}
	if category != "" {
		query = query.Where("category = ?", category)
	}
	if respDeptIDStr != "" {
		if deptID, err := strconv.ParseInt(respDeptIDStr, 10, 64); err == nil && deptID > 0 {
			query = query.Where("responsible_department_id = ?", deptID)
		}
	}
	if !canViewAllAssets(c) {
		if userID == 0 {
			return query.Where("1=0")
		}
		if scopedLocations, ok := getLocationScopedNames(c); ok && len(scopedLocations) > 0 {
			query = applyLocationScopeQuery(query, scopedLocations)
		} else if scopedDeptIDs, ok := getITEngineerScopedDepartmentIDs(c); ok && len(scopedDeptIDs) > 0 {
			if !hasCompanyWideAssetScope(scopedDeptIDs) {
				query = query.Where("(responsible_department_id IN ? OR pending_department_id IN ? OR responsible_user_id IN (SELECT id FROM users WHERE department_id IN ?) OR pending_user_id IN (SELECT id FROM users WHERE department_id IN ?) OR (it_assets.status = ? AND it_assets.responsible_department_id IS NULL AND it_assets.pending_department_id IS NULL AND it_assets.responsible_user_id IS NULL AND it_assets.pending_user_id IS NULL AND it_assets.id IN (SELECT DISTINCT af.asset_id FROM it_asset_flows af JOIN users u ON u.id = af.operator_id WHERE af.flow_type = ? AND u.department_id IN ?)))", scopedDeptIDs, scopedDeptIDs, scopedDeptIDs, scopedDeptIDs, model.ITAssetStatusIdle, model.ITFlowTypeInbound, scopedDeptIDs)
			}
		} else {
			query = query.Where("responsible_user_id = ? OR pending_user_id = ?", userID, userID)
		}
	}
	switch warrantyScope {
	case "expiring_90":
		now := time.Now()
		upper := now.AddDate(0, 0, 90)
		query = query.Where("warranty_end_date IS NOT NULL AND warranty_end_date BETWEEN ? AND ?", now, upper)
	case "expired":
		now := time.Now()
		query = query.Where("warranty_end_date IS NOT NULL AND warranty_end_date < ?", now)
	case "normal":
		now := time.Now()
		query = query.Where("(warranty_end_date IS NULL) OR (warranty_end_date >= ?)", now)
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		categoryCodes, statusCodes := resolveAssetSearchAliases(keyword)
		clauses := []string{
			`it_assets.name LIKE ? OR it_assets.asset_no LIKE ? OR it_assets.sn LIKE ? OR it_assets.brand LIKE ? OR it_assets.model LIKE ? OR it_assets.category LIKE ? OR it_assets.status LIKE ? OR it_assets.location LIKE ? OR it_assets.contract_no LIKE ? OR it_assets.supplier LIKE ? OR it_assets.purchase_order_no LIKE ? OR it_assets.purchase_request_no LIKE ? OR it_assets.finance_asset_no LIKE ? OR it_assets.specifications LIKE ? OR ru.real_name LIKE ? OR ru.username LIKE ? OR rd.name LIKE ? OR pu.real_name LIKE ? OR pu.username LIKE ? OR pd.name LIKE ?`,
		}
		args := []interface{}{like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like, like}
		if len(categoryCodes) > 0 {
			clauses = append(clauses, "it_assets.category IN ?")
			args = append(args, categoryCodes)
		}
		if len(statusCodes) > 0 {
			clauses = append(clauses, "it_assets.status IN ?")
			args = append(args, statusCodes)
		}
		whereSQL := "(" + strings.Join(clauses, " OR ") + ")"
		query = query.
			Joins("LEFT JOIN users ru ON ru.id = it_assets.responsible_user_id").
			Joins("LEFT JOIN departments rd ON rd.id = it_assets.responsible_department_id").
			Joins("LEFT JOIN users pu ON pu.id = it_assets.pending_user_id").
			Joins("LEFT JOIN departments pd ON pd.id = it_assets.pending_department_id").
			Where(whereSQL, args...)
	}
	return query
}

func validateHeaderRow(header []string) []HeaderMismatch {
	mismatches := make([]HeaderMismatch, 0)
	for idx, expected := range assetTemplateHeaders {
		actual := ""
		if idx < len(header) {
			actual = strings.TrimSpace(header[idx])
		}
		if actual != expected {
			mismatches = append(mismatches, HeaderMismatch{
				Index:    idx,
				Expected: expected,
				Actual:   actual,
			})
		}
	}
	return mismatches
}

func hasSameHeadersIgnoreOrder(header []string) bool {
	if len(header) < len(assetTemplateHeaders) {
		return false
	}
	expectedCount := make(map[string]int, len(assetTemplateHeaders))
	for _, h := range assetTemplateHeaders {
		expectedCount[h]++
	}
	actualCount := make(map[string]int, len(assetTemplateHeaders))
	for i := 0; i < len(assetTemplateHeaders); i++ {
		actual := strings.TrimSpace(header[i])
		if actual == "" {
			return false
		}
		actualCount[actual]++
	}
	if len(actualCount) != len(expectedCount) {
		return false
	}
	for key, cnt := range expectedCount {
		if actualCount[key] != cnt {
			return false
		}
	}
	return true
}

func normalizeRow(row []string, expectedLen int) []string {
	normalized := make([]string, expectedLen)
	for i := 0; i < expectedLen; i++ {
		if i < len(row) {
			normalized[i] = strings.TrimSpace(row[i])
		} else {
			normalized[i] = ""
		}
	}
	return normalized
}

func isRowEmpty(row []string) bool {
	for _, value := range row {
		if strings.TrimSpace(value) != "" {
			return false
		}
	}
	return true
}

func rowToMap(row, header []string) map[string]string {
	data := make(map[string]string, len(assetTemplateHeaders))
	for idx, key := range header {
		if idx >= len(row) {
			break
		}
		data[strings.TrimSpace(key)] = row[idx]
	}
	for _, key := range assetTemplateHeaders {
		if _, ok := data[key]; !ok {
			data[key] = ""
		}
	}
	return data
}

func parseAssetRow(rowNumber int, data map[string]string, deptMap map[int64]*model.Department, departmentPath []string) (*parsedAssetRow, []AssetImportError) {
	var errs []AssetImportError
	wrapErr := func(field, message string) {
		errs = append(errs, AssetImportError{
			Row:     rowNumber,
			Field:   field,
			Message: message,
			RowData: data,
		})
	}

	assetNo := data["资产编号"]
	if assetNo == "" {
		wrapErr("资产编号", "不能为空")
	}
	modelName := data["型号"]
	if modelName == "" {
		wrapErr("型号", "不能为空")
	}

	categoryValue, err := mapCategory(data["类别"])
	if err != nil {
		wrapErr("类别", err.Error())
	}

	sn := data["序列号"]
	if sn == "" {
		wrapErr("序列号", "不能为空")
	}

	brand := data["品牌"]
	if brand == "" {
		wrapErr("品牌", "不能为空")
	}

	statusValue, err := mapStatus(data["状态"])
	if err != nil {
		wrapErr("状态", err.Error())
	}

	ownershipValue, err := mapOwnership(data["资产归属"])
	if err != nil {
		wrapErr("资产归属", err.Error())
	}

	departmentProvided := strings.TrimSpace(data["领用部门"]) != ""
	var department *model.Department
	var deptErr error
	if departmentPath != nil {
		department, deptErr = findAssetDepartmentByPath(departmentPath, deptMap)
	} else {
		department, deptErr = findDepartmentByName(data["领用部门"])
	}
	if deptErr != nil {
		wrapErr("领用部门", deptErr.Error())
	}

	responsibleProvided := strings.TrimSpace(data["责任人"]) != ""
	responsibleUser, err := findUserByRealNameWithDept(data["责任人"], department)
	if err != nil {
		wrapErr("责任人", err.Error())
	}
	if responsibleUser != nil && responsibleUser.WeComDepartedAt != nil {
		wrapErr("责任人", "该员工已离职，请选择在职员工")
	}

	location := data["存放位置"]

	cpuValue := data["CPU"]
	memoryValue := data["内存"]
	storageValue := data["存储"]
	gpuValue := data["显卡"]

	contractNo := data["合同编号"]
	supplier := data["供应商"]

	warrantyYears := 0
	if strings.TrimSpace(data["保修年限"]) != "" {
		parsedYears, parseErr := strconv.Atoi(data["保修年限"])
		if parseErr != nil || parsedYears < 0 {
			wrapErr("保修年限", "必须是非负整数")
		} else {
			warrantyYears = parsedYears
		}
	}

	warrantyEndDate, err := parseDateValue(data["保修到期"])
	if err != nil {
		wrapErr("保修到期", err.Error())
	}

	purchaseReq := data["采购申请单"]
	financeNo := data["财务资产编号"]
	invoiceNo := data["发票号"]

	originalValue := 0.0
	if strings.TrimSpace(data["原值"]) != "" {
		parsed, parseErr := strconv.ParseFloat(data["原值"], 64)
		if parseErr != nil {
			wrapErr("原值", "必须是数字")
		} else {
			originalValue = parsed
		}
	}

	netValue := 0.0
	if strings.TrimSpace(data["净值"]) != "" {
		parsed, parseErr := strconv.ParseFloat(data["净值"], 64)
		if parseErr != nil {
			wrapErr("净值", "必须是数字")
		} else {
			netValue = parsed
		}
	}

	// 状态对应的必填校验
	switch statusValue {
	case model.ITAssetStatusIdle:
		// already required: 资产编号/型号/类别/序列号/品牌/状态/存放位置
	case model.ITAssetStatusInUse:
		if !responsibleProvided {
			wrapErr("责任人", "在用资产必须填写责任人")
		}
		if !departmentProvided {
			wrapErr("领用部门", "在用资产必须填写领用部门")
		}
	default:
		// other statuses keep current validation set
	}

	// 若责任人的部门与导入的部门不一致，默认使用系统中的责任人部门
	if responsibleUser != nil && responsibleUser.DepartmentID != nil {
		if department == nil || department.ID != *responsibleUser.DepartmentID {
			if deptByID, derr := findDepartmentByID(*responsibleUser.DepartmentID); derr == nil {
				department = deptByID
			}
		}
	}

	if len(errs) > 0 {
		return nil, errs
	}

	var responsibleUserID *int64
	if responsibleUser != nil {
		responsibleUserID = &responsibleUser.ID
	}
	var departmentID *int64
	if department != nil {
		departmentID = &department.ID
	}

	asset := model.ITAsset{
		ID:                      util.GenerateID(),
		AssetNo:                 assetNo,
		Name:                    modelName,
		Model:                   modelName,
		Category:                categoryValue,
		Ownership:               ownershipValue,
		SN:                      sn,
		Brand:                   brand,
		Status:                  statusValue,
		ResponsibleUserID:       responsibleUserID,
		ResponsibleDepartmentID: departmentID,
		Location:                location,
		Specifications: model.Specifications{
			CPU:     cpuValue,
			Memory:  memoryValue,
			Storage: storageValue,
			GPU:     gpuValue,
		},
		ContractNo:        contractNo,
		Supplier:          supplier,
		WarrantyYears:     warrantyYears,
		WarrantyEndDate:   warrantyEndDate,
		PurchaseRequestNo: purchaseReq,
		FinanceAssetNo:    financeNo,
		OriginalValue:     originalValue,
		NetValue:          netValue,
		InvoiceNo:         invoiceNo,
	}

	parsed := &parsedAssetRow{
		RowNumber:             rowNumber,
		Asset:                 asset,
		RowData:               data,
		OriginalValueProvided: strings.TrimSpace(data["原值"]) != "",
		NetValueProvided:      strings.TrimSpace(data["净值"]) != "",
		InvoiceNoProvided:     strings.TrimSpace(data["发票号"]) != "",
		ResponsibleProvided:   responsibleProvided,
		DepartmentProvided:    departmentProvided,
	}
	return parsed, nil
}

func mapCategory(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", errors.New("不能为空")
	}
	aliasMap := model.AssetCategoryAliasMap()
	if mapped, ok := aliasMap[strings.ToLower(trimmed)]; ok {
		return mapped, nil
	}
	if mapped, ok := aliasMap[trimmed]; ok {
		return mapped, nil
	}
	for _, cat := range model.AssetCategoryOptions() {
		if strings.EqualFold(strings.TrimSpace(cat.Value), trimmed) || strings.TrimSpace(cat.Label) == trimmed {
			return strings.TrimSpace(cat.Value), nil
		}
	}
	return "", fmt.Errorf("不支持的类别: %s", value)
}

func mapStatus(value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", errors.New("不能为空")
	}
	if mapped, ok := statusAliasMap[strings.ToLower(trimmed)]; ok {
		return mapped, nil
	}
	if mapped, ok := statusAliasMap[trimmed]; ok {
		return mapped, nil
	}
	return "", fmt.Errorf("不支持的状态: %s", value)
}

func parseDateValue(value string) (*time.Time, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil, nil
	}
	formats := []string{
		"2006-01-02",
		"2006/01/02",
		"2006.01.02",
		// Excel/WPS 保存为日期单元格后，读取到的月、日可能不补零。
		"2006-1-2",
		"2006/1/2",
		"2006.1.2",
	}
	for _, layout := range formats {
		if t, err := time.Parse(layout, trimmed); err == nil {
			return &t, nil
		}
	}
	return nil, errors.New("日期格式必须为YYYY-MM-DD")
}

func findDepartmentByName(name string) (*model.Department, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return nil, nil
	}
	var dept model.Department
	if err := model.DB.Where("name = ?", trimmed).First(&dept).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("系统中不存在该部门: %s", trimmed)
		}
		return nil, err
	}
	return &dept, nil
}

func findDepartmentByID(id int64) (*model.Department, error) {
	var dept model.Department
	if err := model.DB.Where("id = ?", id).First(&dept).Error; err != nil {
		return nil, err
	}
	return &dept, nil
}

func safeUserName(user *model.User) string {
	if user == nil {
		return ""
	}
	if strings.TrimSpace(user.RealName) != "" {
		return user.RealName
	}
	return user.Username
}

func safeDeptName(dept *model.Department) string {
	if dept == nil {
		return ""
	}
	return dept.Name
}

// findUserByRealNameWithDept 在存在重名时要求提供部门
func findUserByRealNameWithDept(name string, dept *model.Department) (*model.User, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return nil, nil
	}

	var users []model.User
	if err := model.DB.Where("real_name = ?", trimmed).Find(&users).Error; err != nil {
		return nil, err
	}

	if len(users) == 0 {
		return nil, fmt.Errorf("系统中不存在该责任人: %s", trimmed)
	}
	if len(users) == 1 {
		return &users[0], nil
	}

	// 如果未提供部门且系统中存在重名人员，则强制要求填写部门
	if dept == nil {
		if len(users) > 1 {
			return nil, fmt.Errorf("存在同名人员，请在导入中填写所属部门")
		}
	}

	// 已提供部门：选择匹配部门的用户
	deptID := dept.ID
	for i := range users {
		u := users[i]
		if u.DepartmentID != nil && *u.DepartmentID == deptID {
			return &u, nil
		}
	}

	return nil, fmt.Errorf("存在同名人员，请填写与系统一致的部门")
}
