package model

import (
	"strings"
	"time"
)

// AssetSnapshot 资产快照/变更记录基线
type AssetSnapshot struct {
	ID                  int64      `gorm:"primaryKey" json:"id"`
	Period              string     `gorm:"size:20;index" json:"period"`
	AssetType           string     `gorm:"size:20;index;default:it" json:"asset_type"`
	GeneratedAt         time.Time  `gorm:"index" json:"generated_at"`
	AssetID             int64      `gorm:"index" json:"asset_id"`
	AssetNo             string     `gorm:"size:100;index" json:"asset_no"`
	Name                string     `gorm:"size:200" json:"name"`
	Model               string     `gorm:"size:200" json:"model"`
	Category            string     `gorm:"size:50" json:"category"`
	SN                  string     `gorm:"size:100" json:"sn"`
	Brand               string     `gorm:"size:100" json:"brand"`
	Location            string     `gorm:"size:200" json:"location"`
	Ownership           string     `gorm:"size:20" json:"ownership"`
	CPU                 string     `gorm:"size:200" json:"cpu"`
	Memory              string     `gorm:"size:200" json:"memory"`
	Storage             string     `gorm:"size:200" json:"storage"`
	GPU                 string     `gorm:"size:200" json:"gpu"`
	ContractNo          string     `gorm:"size:100" json:"contract_no"`
	Supplier            string     `gorm:"size:100" json:"supplier"`
	WarrantyYears       int        `json:"warranty_years"`
	WarrantyEndDate     *time.Time `json:"warranty_end_date"`
	PurchaseRequestNo   string     `gorm:"size:100" json:"purchase_request_no"`
	FinanceAssetNo      string     `gorm:"size:50" json:"finance_asset_no"`
	OriginalValue       float64    `gorm:"type:decimal(12,2)" json:"original_value"`
	NetValue            float64    `gorm:"type:decimal(12,2)" json:"net_value"`
	ResponsibleUserID   *int64     `gorm:"index" json:"responsible_user_id"`
	ResponsibleUserName string     `gorm:"size:200" json:"responsible_user_name"`
	ResponsibleDeptID   *int64     `gorm:"index" json:"responsible_department_id"`
	ResponsibleDeptName string     `gorm:"size:200" json:"responsible_department_name"`
	Status              string     `gorm:"size:50" json:"status"`
	StatusName          string     `gorm:"size:100" json:"status_name"`
}

// TableName 指定表名
func (AssetSnapshot) TableName() string {
	return "asset_snapshots"
}

// AssetChangeTemplate 资产变更表导出配置（表格模式）
// 兼容旧版仅字段列表的配置：Fields 仅用于兼容，优先使用 Grid/Page/Border。
type AssetChangeTemplate struct {
	Title    string           `json:"title"`
	Subtitle string           `json:"subtitle"`
	Page     LabelPageSetting `json:"page"`
	Border   string           `json:"border"`
	Grid     LabelGrid        `json:"grid"`
	Fields   []string         `json:"fields,omitempty"`
}

// SettingPrintAssetChangeTemplate 配置键
const SettingPrintAssetChangeTemplate = "print.asset.change.template"

// SettingPrintAssetChangeHistory 资产变更表导出历史
const SettingPrintAssetChangeHistory = "print.asset.change.history"

// SettingPrintAssetChangePending 资产变更表待打印开关
const SettingPrintAssetChangePending = "print.asset.change.pending"

// AssetChangeField 定义字段标签
type AssetChangeField struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// AssetChangeHistoryRecord 导出历史记录
type AssetChangeHistoryRecord struct {
	StartAt    time.Time `json:"start_at"`
	EndAt      time.Time `json:"end_at"`
	CreatedAt  time.Time `json:"created_at"`
	SnapshotAt time.Time `json:"snapshot_at"`
	PrintedBy  string    `json:"printed_by"`
	PrintedAt  time.Time `json:"printed_at"`
}

func LoadAssetChangeHistory() []AssetChangeHistoryRecord {
	var records []AssetChangeHistoryRecord
	if err := GetJSONSetting(SettingPrintAssetChangeHistory, &records); err != nil {
		return nil
	}
	return records
}

func SaveAssetChangeHistory(records []AssetChangeHistoryRecord) error {
	return SetJSONSetting(SettingPrintAssetChangeHistory, records)
}

// LoadAssetChangePending 读取待打印开关
func LoadAssetChangePending() bool {
	var pending bool
	if err := GetJSONSetting(SettingPrintAssetChangePending, &pending); err != nil {
		return false
	}
	return pending
}

// SaveAssetChangePending 保存待打印开关
func SaveAssetChangePending(enabled bool) error {
	return SetJSONSetting(SettingPrintAssetChangePending, enabled)
}

// DefaultAssetChangeFields 默认字段
var DefaultAssetChangeFields = []AssetChangeField{
	{Key: "asset_no", Label: "资产编号"},
	{Key: "model", Label: "型号"},
	{Key: "category", Label: "类别"},
	{Key: "sn", Label: "序列号"},
	{Key: "brand", Label: "品牌"},
	{Key: "status", Label: "状态"},
	{Key: "responsible", Label: "责任人"},
	{Key: "department", Label: "领用部门"},
	{Key: "location", Label: "存放位置"},
	{Key: "ownership", Label: "资产归属"},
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
	{Key: "change_time", Label: "变更时间"},
	{Key: "remark", Label: "变更原因"},
}

// AssetChangeFieldMap 便捷映射
func AssetChangeFieldMap() map[string]string {
	mp := make(map[string]string, len(DefaultAssetChangeFields))
	for _, f := range DefaultAssetChangeFields {
		mp[f.Key] = f.Label
	}
	return mp
}

// AssetChangeFieldOptions 供前端显示的字段库
func AssetChangeFieldOptions() []LabelFieldSetting {
	opts := make([]LabelFieldSetting, 0, len(DefaultAssetChangeFields))
	for _, f := range DefaultAssetChangeFields {
		opts = append(opts, LabelFieldSetting{Label: f.Label, Key: f.Key})
	}
	return opts
}

// AssetChangeTemplateFields 按模板网格提取字段顺序
// 规则：
// 1) 优先使用 Grid：同列第1行文本作为表头，第2行 field 单元格的 key 作为数据字段；跳过隐藏单元格。
// 2) 如 Grid 无法提取，则回退 Fields 列表并映射标签。
func AssetChangeTemplateFields(tpl AssetChangeTemplate) []LabelFieldSetting {
	fields := make([]LabelFieldSetting, 0)
	if tpl.Grid.Rows > 1 && tpl.Grid.Cols > 0 && len(tpl.Grid.Cells) >= 2 {
		fm := AssetChangeFieldMap()
		for c := 0; c < tpl.Grid.Cols; c++ {
			if c >= len(tpl.Grid.Cells[0]) || c >= len(tpl.Grid.Cells[1]) {
				continue
			}
			head := tpl.Grid.Cells[0][c]
			fld := tpl.Grid.Cells[1][c]
			if fld.Hidden || fld.Type != "field" || fld.Key == "" {
				continue
			}
			label := strings.TrimSpace(head.Label)
			if label == "" {
				label = fm[fld.Key]
			}
			if label == "" {
				label = fld.Key
			}
			fields = append(fields, LabelFieldSetting{Label: label, Key: fld.Key})
		}
	}
	if len(fields) == 0 && len(tpl.Fields) > 0 {
		fm := AssetChangeFieldMap()
		for _, k := range tpl.Fields {
			label := fm[k]
			if label == "" {
				label = k
			}
			fields = append(fields, LabelFieldSetting{Label: label, Key: k})
		}
	}
	return fields
}

// DefaultAssetChangeTemplate 默认模板（表格模式，兼容列表）
func DefaultAssetChangeTemplate() AssetChangeTemplate {
	fields := DefaultAssetChangeFields
	// 默认按字段数量生成表头与数据行
	cols := len(fields)
	if cols < 8 {
		cols = 8
	}
	if cols > 24 {
		cols = 24
	}
	grid := LabelGrid{Rows: 12, Cols: cols}
	grid.Cells = make([][]LabelCell, grid.Rows)
	for r := 0; r < grid.Rows; r++ {
		grid.Cells[r] = make([]LabelCell, grid.Cols)
		for c := 0; c < grid.Cols; c++ {
			grid.Cells[r][c] = LabelCell{Type: "empty", Align: "left", RowSpan: 1, ColSpan: 1}
		}
	}
	// 使用默认字段生成表头与数据行（前两行）
	for idx, f := range fields {
		if idx >= grid.Cols {
			break
		}
		grid.Cells[0][idx] = LabelCell{Type: "text", Label: f.Label, Align: "center", RowSpan: 1, ColSpan: 1}
		grid.Cells[1][idx] = LabelCell{Type: "field", Label: f.Label, Key: f.Key, Align: "left", RowSpan: 1, ColSpan: 1}
	}
	return AssetChangeTemplate{
		Title:  "资产变更表",
		Border: "all",
		Page:   AcceptanceDefaultPage,
		Grid:   grid,
		Fields: func() []string {
			arr := make([]string, 0, len(fields))
			for _, f := range fields {
				arr = append(arr, f.Key)
			}
			return arr
		}(),
	}
}

// NormalizeAssetChangeTemplate 规范化：优先使用 Grid
func NormalizeAssetChangeTemplate(tpl AssetChangeTemplate) AssetChangeTemplate {
	// 若 Grid 缺失但旧版 Fields 存在，则生成简单网格
	if (tpl.Grid.Rows == 0 || tpl.Grid.Cols == 0 || len(tpl.Grid.Cells) == 0) && len(tpl.Fields) > 0 {
		// 用字段生成 2 行 grid
		cols := len(tpl.Fields)
		if cols < 4 {
			cols = 4
		} else if cols > 12 {
			cols = 12
		}
		grid := LabelGrid{Rows: 8, Cols: cols}
		grid.Cells = make([][]LabelCell, grid.Rows)
		for r := 0; r < grid.Rows; r++ {
			grid.Cells[r] = make([]LabelCell, grid.Cols)
			for c := 0; c < grid.Cols; c++ {
				grid.Cells[r][c] = LabelCell{Type: "empty", Align: "left", RowSpan: 1, ColSpan: 1}
			}
		}
		fieldMap := AssetChangeFieldMap()
		for i, key := range tpl.Fields {
			if i >= cols {
				break
			}
			label := fieldMap[key]
			if label == "" {
				label = key
			}
			grid.Cells[0][i] = LabelCell{Type: "text", Label: label, Align: "center", RowSpan: 1, ColSpan: 1}
			grid.Cells[1][i] = LabelCell{Type: "field", Label: label, Key: key, Align: "left", RowSpan: 1, ColSpan: 1}
		}
		tpl.Grid = grid
	}

	// 若仍无 Grid，使用默认
	if tpl.Grid.Rows == 0 || tpl.Grid.Cols == 0 || len(tpl.Grid.Cells) == 0 {
		return DefaultAssetChangeTemplate()
	}

	// 规范化边框/页面/网格
	lt := NormalizeLabelTemplateWithDefaults(LabelTemplateSetting{
		Title:    tpl.Title,
		Subtitle: tpl.Subtitle,
		Page:     tpl.Page,
		Border:   tpl.Border,
		Grid:     tpl.Grid,
	}, AcceptanceDefaultPage)

	return AssetChangeTemplate{
		Title:    lt.Title,
		Subtitle: lt.Subtitle,
		Page:     lt.Page,
		Border:   lt.Border,
		Grid:     lt.Grid,
	}
}

// LoadAssetChangeTemplate 读取模板设置（带默认）
func LoadAssetChangeTemplate() AssetChangeTemplate {
	var tpl AssetChangeTemplate
	if err := GetJSONSetting(SettingPrintAssetChangeTemplate, &tpl); err != nil {
		return DefaultAssetChangeTemplate()
	}
	return NormalizeAssetChangeTemplate(tpl)
}

// SaveAssetChangeTemplate 保存模板
func SaveAssetChangeTemplate(tpl AssetChangeTemplate) error {
	return SetJSONSetting(SettingPrintAssetChangeTemplate, NormalizeAssetChangeTemplate(tpl))
}
