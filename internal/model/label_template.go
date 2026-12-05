package model

import (
	"strings"
)

// SettingPrintLabelTemplate 资产标签打印模板键名
const SettingPrintLabelTemplate = "print.label.template"

// SettingPrintAcceptanceCapitalizationTemplate 验收转固打印模板键名
const SettingPrintAcceptanceCapitalizationTemplate = "print.acceptance_capitalization.template"

// SettingPrintAssetOutboundTemplate 固定资产出库打印模板键名
const SettingPrintAssetOutboundTemplate = "print.asset.outbound.template"

// LabelFieldSetting 标签字段配置（兼容旧版）
type LabelFieldSetting struct {
	Label string `json:"label"`
	Key   string `json:"key"`
}

// AcceptanceCapitalizationFieldOptions 验收转固打印字段
var AcceptanceCapitalizationFieldOptions = []LabelFieldSetting{
	{Label: "验收转固流程号", Key: "workflow_no"},
	{Label: "入库流程编号", Key: "accept_workflow_no"},
	{Label: "采购申请单", Key: "purchase_request_no"},
	{Label: "合同编号", Key: "contract_no"},
	{Label: "发票号码", Key: "invoice_no"},
	{Label: "财务卡片号码", Key: "finance_asset_no"},
	{Label: "供应商名称", Key: "supplier"},
	{Label: "供应商地址", Key: "supplier_address"},
	{Label: "供应商联系人", Key: "supplier_contact"},
	{Label: "供应商电话", Key: "supplier_phone"},
	{Label: "验收-外观检查", Key: "check_appearance"},
	{Label: "验收-附件和文档检查", Key: "check_attachment"},
	{Label: "验收-型号和配置检查", Key: "check_config"},
	{Label: "验收-安全性检查", Key: "check_safety"},
	{Label: "验收-售后维护", Key: "check_aftersale"},
	{Label: "验收-功能测试", Key: "check_function"},
	{Label: "验收-性能测试", Key: "check_performance"},
	{Label: "验收-兼容性测试", Key: "check_compatibility"},
	{Label: "验收-其他检查", Key: "check_other"},
	{Label: "验收检查人", Key: "accept_handler"},
	{Label: "验收检查时间", Key: "accept_handled_at"},
	{Label: "采购处理人", Key: "purchase_handler"},
	{Label: "采购处理时间", Key: "purchase_handled_at"},
	{Label: "资产管理员处理人", Key: "asset_admin_handler"},
	{Label: "资产管理员处理时间", Key: "asset_admin_handled_at"},
	{Label: "IT工程师处理人", Key: "it_handler"},
	{Label: "IT处理时间", Key: "it_handled_at"},
	{Label: "财务处理人", Key: "finance_handler"},
	{Label: "财务处理时间", Key: "finance_handled_at"},
	{Label: "资产编码", Key: "asset_no"},
	{Label: "设备类别", Key: "category_label"},
	{Label: "设备型号", Key: "model"},
	{Label: "出厂编号", Key: "sn"},
	{Label: "品牌", Key: "brand"},
	{Label: "保修到期", Key: "warranty_end_date"},
	{Label: "资产信息行", Key: "asset_info_line"},
	{Label: "备注", Key: "remark"},
}

// AssetOutboundFieldOptions 固定资产出库打印字段
var AssetOutboundFieldOptions = []LabelFieldSetting{
	{Label: "出库单号", Key: "workflow_no"},
	{Label: "出库时间", Key: "outbound_time"},
	{Label: "领用流程号", Key: "receive_workflow_no"},
	{Label: "资产编号", Key: "asset_no"},
	{Label: "资产名称", Key: "name"},
	{Label: "类别", Key: "category"},
	{Label: "型号", Key: "model"},
	{Label: "品牌", Key: "brand"},
	{Label: "序列号", Key: "sn"},
	{Label: "数量", Key: "quantity"},
	{Label: "使用部门", Key: "responsible_department"},
	{Label: "领用人", Key: "responsible_user"},
	{Label: "存放地点", Key: "location"},
	{Label: "分配人角色", Key: "assigner_role"},
	{Label: "分配人", Key: "assigner_user"},
	{Label: "领用时间", Key: "received_at"},
	{Label: "发起处理人", Key: "initiator_handler"},
	{Label: "发起处理时间", Key: "initiator_handled_at"},
	{Label: "领用处理人", Key: "receive_handler"},
	{Label: "领用处理时间", Key: "receive_handled_at"},
	{Label: "领用确认方式", Key: "confirm_method"},
	{Label: "采购单", Key: "purchase_order_no"},
	{Label: "入库单", Key: "acceptance_order_no"},
	{Label: "用途/备注", Key: "remark"},
	// 处理人信息
	{Label: "资产管理员处理人", Key: "asset_admin_handler"},
	{Label: "资产管理员处理时间", Key: "asset_admin_handled_at"},
	{Label: "资产管理员处理结果", Key: "asset_admin_comment"},
	{Label: "IT工程师处理人", Key: "it_handler"},
	{Label: "IT处理时间", Key: "it_handled_at"},
	{Label: "IT处理结果", Key: "it_comment"},
	{Label: "领用人确认", Key: "receiver_confirm"},
	{Label: "领用人确认时间", Key: "receiver_confirmed_at"},
}

// LabelCell 单元格配置（表格模式）
type LabelCell struct {
	// 类型：field(资产字段)、text(自定义文本)、qr(二维码模块)、empty(留白)
	Type string `json:"type"`
	// 显示文本（text/field 的标题）
	Label string `json:"label"`
	// 资产字段 key（type=field 时）
	Key string `json:"key,omitempty"`
	// 对齐方式：left/center/right
	Align string `json:"align,omitempty"`
	// 字体大小（pt）
	FontSize float64 `json:"font_size,omitempty"`
	// 是否加粗
	Bold bool `json:"bold,omitempty"`
	// 单元格跨度（行/列）
	RowSpan int `json:"row_span,omitempty"`
	ColSpan int `json:"col_span,omitempty"`
	// 合并遮罩标记：被其他单元格覆盖时设置 hidden=true，并记录根单元格坐标
	Hidden  bool `json:"hidden,omitempty"`
	RootRow int  `json:"root_row,omitempty"`
	RootCol int  `json:"root_col,omitempty"`
}

// LabelGrid 表格布局
type LabelGrid struct {
	Rows  int           `json:"rows"`
	Cols  int           `json:"cols"`
	Cells [][]LabelCell `json:"cells"`
}

// LabelPageSetting 页面尺寸（毫米）
type LabelPageSetting struct {
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// LabelTemplateSetting 打印模板配置（表格模式）
type LabelTemplateSetting struct {
	Title    string           `json:"title"`
	Subtitle string           `json:"subtitle"`
	Page     LabelPageSetting `json:"page"`
	// 表格边框：all(所有框线)/outer(仅外框)/none(无框线)
	Border string    `json:"border,omitempty"`
	Grid   LabelGrid `json:"grid"`
	// 兼容旧版字段配置（仅读取，仅用于迁移一次）
	Fields []LabelFieldSetting `json:"fields,omitempty"`
}

// 默认页面尺寸
var (
	LabelDefaultPage      = LabelPageSetting{Width: 60, Height: 40}
	AcceptanceDefaultPage = LabelPageSetting{Width: 210, Height: 297}
)

// LabelFieldOptions 可选字段列表
var LabelFieldOptions = []LabelFieldSetting{
	{Label: "资产编号", Key: "asset_no"},
	{Label: "资产名称", Key: "name"},
	{Label: "品牌", Key: "brand"},
	{Label: "型号", Key: "model"},
	{Label: "序列号", Key: "sn"},
	{Label: "类别", Key: "category"},
	{Label: "状态", Key: "status"},
	{Label: "资产归属", Key: "ownership"},
	{Label: "使用部门", Key: "responsible_department"},
	{Label: "保管人", Key: "responsible_user"},
	{Label: "待领用人", Key: "pending_user"},
	{Label: "待领用部门", Key: "pending_department"},
	{Label: "存放地点", Key: "location"},
	{Label: "待存放地点", Key: "pending_location"},
	{Label: "采购日期", Key: "purchase_date"},
	{Label: "采购价格", Key: "purchase_price"},
	{Label: "供应商", Key: "supplier"},
	{Label: "质保年限", Key: "warranty_years"},
	{Label: "质保到期", Key: "warranty_end_date"},
	{Label: "财务资产编号", Key: "finance_asset_no"},
	{Label: "原值", Key: "original_value"},
	{Label: "折旧年限", Key: "depreciation_years"},
	{Label: "净值", Key: "net_value"},
	{Label: "合同编号", Key: "contract_no"},
	{Label: "采购订单号", Key: "purchase_order_no"},
	{Label: "采购申请号", Key: "purchase_request_no"},
	{Label: "创建时间", Key: "created_at"},
	{Label: "更新时间", Key: "updated_at"},
}

// LabelFieldOptionMap 键->显示文本
func LabelFieldOptionMap() map[string]string {
	mp := make(map[string]string, len(LabelFieldOptions))
	for _, f := range LabelFieldOptions {
		mp[f.Key] = f.Label
	}
	return mp
}

// AcceptanceCapitalizationFieldOptionMap 验收转固打印字段键->显示文本
func AcceptanceCapitalizationFieldOptionMap() map[string]string {
	mp := make(map[string]string, len(AcceptanceCapitalizationFieldOptions))
	for _, f := range AcceptanceCapitalizationFieldOptions {
		mp[f.Key] = f.Label
	}
	return mp
}

// DefaultLabelTemplate 默认资产标签模板（60x40，左文右码）
func DefaultLabelTemplate() LabelTemplateSetting {
	grid := LabelGrid{
		Rows: 6,
		Cols: 4,
	}
	grid.Cells = make([][]LabelCell, grid.Rows)
	for r := 0; r < grid.Rows; r++ {
		grid.Cells[r] = make([]LabelCell, grid.Cols)
		for c := 0; c < grid.Cols; c++ {
			grid.Cells[r][c] = LabelCell{Type: "empty", Align: "left", RowSpan: 1, ColSpan: 1}
		}
	}

	grid.Cells[0][0] = LabelCell{Type: "text", Label: "固定资产标签", Align: "left", Bold: true, RowSpan: 1, ColSpan: 3}
	grid.Cells[1][0] = LabelCell{Type: "field", Label: "资产编号", Key: "asset_no", Align: "left", RowSpan: 1, ColSpan: 3}
	grid.Cells[2][0] = LabelCell{Type: "field", Label: "资产名称", Key: "name", Align: "left", RowSpan: 1, ColSpan: 3}
	grid.Cells[3][0] = LabelCell{Type: "field", Label: "型号", Key: "model", Align: "left", RowSpan: 1, ColSpan: 3}
	grid.Cells[4][0] = LabelCell{Type: "field", Label: "序列号", Key: "sn", Align: "left", RowSpan: 1, ColSpan: 3}
	grid.Cells[5][0] = LabelCell{Type: "field", Label: "类别", Key: "category", Align: "left", RowSpan: 1, ColSpan: 3}

	grid.Cells[0][3] = LabelCell{Type: "qr", Label: "", Align: "right", RowSpan: 6, ColSpan: 1}

	return LabelTemplateSetting{
		Title:    "",
		Subtitle: "",
		Border:   "outer",
		Page:     LabelDefaultPage,
		Grid:     grid,
	}
}

// IsLegacyLabelTemplate 判断是否为旧版资产标签模板（用于自动迁移到左文右码默认布局）
func IsLegacyLabelTemplate(tpl LabelTemplateSetting) bool {
	if tpl.Grid.Rows <= 0 || tpl.Grid.Cols <= 0 || len(tpl.Grid.Cells) == 0 {
		return true
	}

	if (tpl.Grid.Rows == 10 && tpl.Grid.Cols == 8) || (tpl.Grid.Rows == 6 && tpl.Grid.Cols == 3) {
		return true
	}

	return false
}

// DefaultAcceptanceCapitalizationTemplate 默认验收入库转固单模板
func DefaultAcceptanceCapitalizationTemplate() LabelTemplateSetting {
	grid := LabelGrid{Rows: 27, Cols: 4}
	grid.Cells = make([][]LabelCell, grid.Rows)
	for r := 0; r < grid.Rows; r++ {
		grid.Cells[r] = make([]LabelCell, grid.Cols)
		for c := 0; c < grid.Cols; c++ {
			grid.Cells[r][c] = LabelCell{Type: "empty", Align: "left", RowSpan: 1, ColSpan: 1}
		}
	}
	set := func(r, c int, cell LabelCell) {
		if r < 0 || r >= grid.Rows || c < 0 || c >= grid.Cols {
			return
		}
		if cell.RowSpan <= 0 {
			cell.RowSpan = 1
		}
		if cell.ColSpan <= 0 {
			cell.ColSpan = 1
		}
		if strings.TrimSpace(cell.Align) == "" {
			cell.Align = "left"
		}
		grid.Cells[r][c] = cell
	}

	set(0, 0, LabelCell{Type: "text", Label: "验收转固单", Align: "center", ColSpan: 4, Bold: true})

	set(1, 0, LabelCell{Type: "text", Label: "模块一：采购信息", Align: "center", ColSpan: 4, Bold: true})
	set(2, 0, LabelCell{Type: "field", Label: "采购申请单", Key: "purchase_request_no", ColSpan: 2})
	set(2, 2, LabelCell{Type: "field", Label: "入库流程编号", Key: "accept_workflow_no", ColSpan: 2})
	set(3, 0, LabelCell{Type: "field", Label: "合同编号", Key: "contract_no", ColSpan: 2})
	set(3, 2, LabelCell{Type: "field", Label: "发票号码", Key: "invoice_no", ColSpan: 2})
	set(4, 0, LabelCell{Type: "field", Label: "财务卡片号码", Key: "finance_asset_no", ColSpan: 2})

	set(5, 0, LabelCell{Type: "text", Label: "模块二：供应商信息", Align: "center", ColSpan: 4, Bold: true})
	set(6, 0, LabelCell{Type: "field", Label: "名称", Key: "supplier", ColSpan: 2})
	set(6, 2, LabelCell{Type: "field", Label: "联系人", Key: "supplier_contact", ColSpan: 2})
	set(7, 0, LabelCell{Type: "field", Label: "地址", Key: "supplier_address", ColSpan: 2})
	set(7, 2, LabelCell{Type: "field", Label: "电话", Key: "supplier_phone", ColSpan: 2})

	set(8, 0, LabelCell{Type: "text", Label: "模块三：验收检查", Align: "center", ColSpan: 4, Bold: true})
	set(9, 0, LabelCell{Type: "field", Label: "外观检查", Key: "check_appearance", ColSpan: 2})
	set(9, 2, LabelCell{Type: "field", Label: "附件和文档检查", Key: "check_attachment", ColSpan: 2})
	set(10, 0, LabelCell{Type: "field", Label: "型号和配置检查", Key: "check_config", ColSpan: 2})
	set(10, 2, LabelCell{Type: "field", Label: "安全性检查", Key: "check_safety", ColSpan: 2})
	set(11, 0, LabelCell{Type: "field", Label: "售后维护", Key: "check_aftersale", ColSpan: 2})
	set(11, 2, LabelCell{Type: "field", Label: "功能测试", Key: "check_function", ColSpan: 2})
	set(12, 0, LabelCell{Type: "field", Label: "性能测试", Key: "check_performance", ColSpan: 2})
	set(12, 2, LabelCell{Type: "field", Label: "兼容性测试", Key: "check_compatibility", ColSpan: 2})
	set(13, 0, LabelCell{Type: "field", Label: "其他检查", Key: "check_other", ColSpan: 2})
	set(13, 2, LabelCell{Type: "field", Label: "检查人", Key: "accept_handler", ColSpan: 1})
	set(13, 3, LabelCell{Type: "field", Label: "检查时间", Key: "accept_handled_at", ColSpan: 1})

	set(14, 0, LabelCell{Type: "text", Label: "模块四：处理人信息（入库流程）", Align: "center", ColSpan: 4, Bold: true})
	set(15, 0, LabelCell{Type: "field", Label: "采购处理人", Key: "purchase_handler", ColSpan: 2})
	set(15, 2, LabelCell{Type: "field", Label: "采购处理时间", Key: "purchase_handled_at", ColSpan: 2})
	set(16, 0, LabelCell{Type: "field", Label: "资产管理员处理人", Key: "asset_admin_handler", ColSpan: 2})
	set(16, 2, LabelCell{Type: "field", Label: "资产管理员处理时间", Key: "asset_admin_handled_at", ColSpan: 2})
	set(17, 0, LabelCell{Type: "field", Label: "IT处理人", Key: "it_handler", ColSpan: 2})
	set(17, 2, LabelCell{Type: "field", Label: "IT处理时间", Key: "it_handled_at", ColSpan: 2})

	set(18, 0, LabelCell{Type: "text", Label: "模块五：财务信息", Align: "center", ColSpan: 4, Bold: true})
	set(19, 0, LabelCell{Type: "field", Label: "财务处理人", Key: "finance_handler", ColSpan: 2})
	set(19, 2, LabelCell{Type: "field", Label: "财务处理时间", Key: "finance_handled_at", ColSpan: 2})

	set(20, 0, LabelCell{Type: "text", Label: "模块六：资产信息", Align: "center", ColSpan: 4, Bold: true})
	set(21, 0, LabelCell{Type: "text", Label: "资产编码 - 资产类别 - 资产型号 - 序列号 - 品牌 - 保修日期", Align: "left", ColSpan: 4, Bold: true})
	set(22, 0, LabelCell{Type: "field", Label: "", Key: "asset_info_line", Align: "left", RowSpan: 5, ColSpan: 4})

	return LabelTemplateSetting{Title: "", Subtitle: "", Border: "all", Page: AcceptanceDefaultPage, Grid: grid}
}

// IsLegacyAcceptanceCapitalizationTemplate 判断是否为旧版验收转固模板（用于自动迁移）
func IsLegacyAcceptanceCapitalizationTemplate(tpl LabelTemplateSetting) bool {
	if tpl.Grid.Rows <= 0 || tpl.Grid.Cols <= 0 || len(tpl.Grid.Cells) == 0 {
		return true
	}
	return false
}

// DefaultAssetOutboundTemplate 默认固定资产出库模板（包含四角色处理信息）
func DefaultAssetOutboundTemplate() LabelTemplateSetting {
	grid := LabelGrid{Rows: 11, Cols: 4}
	grid.Cells = make([][]LabelCell, grid.Rows)
	for r := 0; r < grid.Rows; r++ {
		grid.Cells[r] = make([]LabelCell, grid.Cols)
		for c := 0; c < grid.Cols; c++ {
			grid.Cells[r][c] = LabelCell{Type: "empty", Align: "left", RowSpan: 1, ColSpan: 1}
		}
	}
	set := func(r, c int, cell LabelCell) {
		if r < 0 || r >= grid.Rows || c < 0 || c >= grid.Cols {
			return
		}
		if cell.RowSpan <= 0 {
			cell.RowSpan = 1
		}
		if cell.ColSpan <= 0 {
			cell.ColSpan = 1
		}
		if strings.TrimSpace(cell.Align) == "" {
			cell.Align = "left"
		}
		grid.Cells[r][c] = cell
	}

	set(0, 0, LabelCell{Type: "text", Label: "固定资产出库单", Align: "center", ColSpan: 4, Bold: true})
	set(1, 0, LabelCell{Type: "field", Label: "出库单号", Key: "workflow_no", ColSpan: 2})
	set(1, 2, LabelCell{Type: "field", Label: "领用流程号", Key: "receive_workflow_no", ColSpan: 2})

	set(2, 0, LabelCell{Type: "field", Label: "出库时间", Key: "outbound_time", ColSpan: 2})
	set(2, 2, LabelCell{Type: "field", Label: "资产名称", Key: "name", ColSpan: 2})

	set(3, 0, LabelCell{Type: "field", Label: "资产编号", Key: "asset_no", ColSpan: 2})
	set(3, 2, LabelCell{Type: "field", Label: "领用人", Key: "responsible_user", ColSpan: 2})

	set(4, 0, LabelCell{Type: "field", Label: "领用部门", Key: "responsible_department", ColSpan: 2})
	set(4, 2, LabelCell{Type: "field", Label: "存放地点", Key: "location", ColSpan: 2})

	set(5, 0, LabelCell{Type: "text", Label: "处理节点（四角色）", Align: "center", ColSpan: 4, Bold: true})
	set(6, 0, LabelCell{Type: "field", Label: "发起处理人", Key: "initiator_handler", ColSpan: 2})
	set(6, 2, LabelCell{Type: "field", Label: "发起处理时间", Key: "initiator_handled_at", ColSpan: 2})

	set(7, 0, LabelCell{Type: "field", Label: "资产管理员处理人", Key: "asset_admin_handler", ColSpan: 2})
	set(7, 2, LabelCell{Type: "field", Label: "资产管理员处理时间", Key: "asset_admin_handled_at", ColSpan: 2})

	set(8, 0, LabelCell{Type: "field", Label: "IT处理人", Key: "it_handler", ColSpan: 2})
	set(8, 2, LabelCell{Type: "field", Label: "IT处理时间", Key: "it_handled_at", ColSpan: 2})

	set(9, 0, LabelCell{Type: "field", Label: "领用处理人", Key: "receive_handler", ColSpan: 2})
	set(9, 2, LabelCell{Type: "field", Label: "领用处理时间", Key: "receive_handled_at", ColSpan: 2})

	set(10, 0, LabelCell{Type: "text", Label: "同一资产按流程顺序：验收入库 → 资产转固 → 固定资产出库", Align: "left", ColSpan: 4})

	return LabelTemplateSetting{Title: "", Subtitle: "", Border: "all", Page: AcceptanceDefaultPage, Grid: grid}
}

// IsLegacyAssetOutboundTemplate 判断是否为旧版固定资产出库模板（用于自动迁移）
func IsLegacyAssetOutboundTemplate(tpl LabelTemplateSetting) bool {
	if tpl.Grid.Rows == 11 && tpl.Grid.Cols == 4 {
		return false
	}
	if tpl.Grid.Rows == 9 && tpl.Grid.Cols == 4 {
		if len(tpl.Grid.Cells) > 0 && len(tpl.Grid.Cells[0]) > 0 {
			titleCell := tpl.Grid.Cells[0][0]
			return strings.Contains(titleCell.Label, "固定资产出库单")
		}
		return true
	}
	if tpl.Grid.Rows == 8 && tpl.Grid.Cols == 4 {
		if len(tpl.Grid.Cells) > 0 && len(tpl.Grid.Cells[0]) > 0 {
			titleCell := tpl.Grid.Cells[0][0]
			return strings.Contains(titleCell.Label, "固定资产出库单")
		}
		return true
	}
	if tpl.Grid.Rows == 20 && tpl.Grid.Cols == 5 && len(tpl.Grid.Cells) > 7 && len(tpl.Grid.Cells[7]) > 0 {
		titleCell := tpl.Grid.Cells[0][0]
		sectionCell := tpl.Grid.Cells[7][0]
		return strings.Contains(titleCell.Label, "固定资产出库单") && strings.Contains(sectionCell.Label, "资产信息")
	}
	return false
}

// NormalizeLabelTemplate 规范化模板：补全默认值、裁剪越界的合并单元格
func NormalizeLabelTemplate(tpl LabelTemplateSetting) LabelTemplateSetting {
	return NormalizeLabelTemplateWithDefaults(tpl, LabelDefaultPage)
}

// NormalizeLabelTemplateWithDefaults 规范化模板并注入页面默认值
func NormalizeLabelTemplateWithDefaults(tpl LabelTemplateSetting, defaultPage LabelPageSetting) LabelTemplateSetting {
	tpl.Title = strings.TrimSpace(tpl.Title)
	tpl.Subtitle = strings.TrimSpace(tpl.Subtitle)

	// 边框模式：默认 all
	tpl.Border = strings.TrimSpace(strings.ToLower(tpl.Border))
	switch tpl.Border {
	case "all", "outer", "none":
		// ok
	default:
		tpl.Border = "all"
	}

	// 页面尺寸：若缺失则应用默认
	if tpl.Page.Width <= 0 {
		tpl.Page.Width = defaultPage.Width
	}
	if tpl.Page.Height <= 0 {
		tpl.Page.Height = defaultPage.Height
	}
	// 基础约束，避免过大或过小
	if tpl.Page.Width < 10 {
		tpl.Page.Width = 10
	}
	if tpl.Page.Height < 10 {
		tpl.Page.Height = 10
	}
	if tpl.Page.Width > 2000 {
		tpl.Page.Width = 2000
	}
	if tpl.Page.Height > 2000 {
		tpl.Page.Height = 2000
	}

	// 若 grid 缺失则提供默认
	if tpl.Grid.Rows <= 0 || tpl.Grid.Cols <= 0 || len(tpl.Grid.Cells) == 0 {
		// 返回默认模板但保留页面尺寸
		def := DefaultLabelTemplate()
		def.Page = tpl.Page
		if strings.TrimSpace(tpl.Border) != "" {
			def.Border = tpl.Border
		}
		return def
	}

	// 纠正行列数量
	if tpl.Grid.Rows > len(tpl.Grid.Cells) {
		// 补齐缺失行
		for len(tpl.Grid.Cells) < tpl.Grid.Rows {
			row := make([]LabelCell, tpl.Grid.Cols)
			for c := 0; c < tpl.Grid.Cols; c++ {
				row[c] = LabelCell{Type: "empty", RowSpan: 1, ColSpan: 1}
			}
			tpl.Grid.Cells = append(tpl.Grid.Cells, row)
		}
	} else if tpl.Grid.Rows < len(tpl.Grid.Cells) {
		tpl.Grid.Cells = tpl.Grid.Cells[:tpl.Grid.Rows]
	}
	// 确保每行列数一致
	for r := 0; r < tpl.Grid.Rows; r++ {
		if len(tpl.Grid.Cells[r]) < tpl.Grid.Cols {
			need := tpl.Grid.Cols - len(tpl.Grid.Cells[r])
			for i := 0; i < need; i++ {
				tpl.Grid.Cells[r] = append(tpl.Grid.Cells[r], LabelCell{Type: "empty", Align: "left", RowSpan: 1, ColSpan: 1})
			}
		} else if len(tpl.Grid.Cells[r]) > tpl.Grid.Cols {
			tpl.Grid.Cells[r] = tpl.Grid.Cells[r][:tpl.Grid.Cols]
		}
	}

	// 清洗单元格
	for r := 0; r < tpl.Grid.Rows; r++ {
		for c := 0; c < tpl.Grid.Cols; c++ {
			cell := tpl.Grid.Cells[r][c]
			cell.Type = strings.TrimSpace(strings.ToLower(cell.Type))
			cell.Label = strings.TrimSpace(cell.Label)
			cell.Key = strings.TrimSpace(cell.Key)
			cell.Align = strings.TrimSpace(strings.ToLower(cell.Align))
			if cell.Align != "center" && cell.Align != "right" {
				cell.Align = "left"
			}
			if cell.FontSize < 0 {
				cell.FontSize = 0
			}
			if cell.FontSize > 24 {
				cell.FontSize = 24
			}
			if cell.RowSpan <= 0 {
				cell.RowSpan = 1
			}
			if cell.ColSpan <= 0 {
				cell.ColSpan = 1
			}
			// 如果合并越界则裁剪
			if r+cell.RowSpan > tpl.Grid.Rows {
				cell.RowSpan = tpl.Grid.Rows - r
			}
			if c+cell.ColSpan > tpl.Grid.Cols {
				cell.ColSpan = tpl.Grid.Cols - c
			}
			// 基础类型校正
			switch cell.Type {
			case "field":
				if cell.Key == "" {
					cell.Type = "empty"
					cell.Label = ""
				}
			case "text", "qr", "empty":
				// 保留
			default:
				cell.Type = "empty"
				cell.Label = ""
				cell.Key = ""
			}
			tpl.Grid.Cells[r][c] = cell
		}
	}

	// 再次标记合并覆盖的单元格
	for r := 0; r < tpl.Grid.Rows; r++ {
		for c := 0; c < tpl.Grid.Cols; c++ {
			cell := tpl.Grid.Cells[r][c]
			if cell.RowSpan <= 1 && cell.ColSpan <= 1 {
				cell.Hidden = false
				cell.RootRow = 0
				cell.RootCol = 0
				tpl.Grid.Cells[r][c] = cell
				continue
			}
			for rr := r; rr < r+cell.RowSpan && rr < tpl.Grid.Rows; rr++ {
				for cc := c; cc < c+cell.ColSpan && cc < tpl.Grid.Cols; cc++ {
					if rr == r && cc == c {
						continue
					}
					tpl.Grid.Cells[rr][cc] = LabelCell{Type: "empty", Hidden: true, RootRow: r, RootCol: c}
				}
			}
		}
	}

	return tpl
}
