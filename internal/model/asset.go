package model

import (
	"database/sql/driver"
	"encoding/json"
	"strings"
	"time"

	"gorm.io/gorm"
)

// 资产类别常量
const (
	CategorySVR = "SVR" // 服务器(机架式)
	CategorySVT = "SVT" // 服务器(塔式)
	CategoryPC  = "PC"  // 台式机
	CategoryNB  = "NB"  // 笔记本
	CategoryWST = "WST" // 工作站
	CategoryMON = "MON" // 显示器
	CategoryGPU = "GPU" // GPU
	CategoryMHD = "MHD" // 移动硬盘
	CategorySTO = "STO" // 存储设备
	CategorySW  = "SW"  // 交换机
	CategoryRT  = "RT"  // 路由器
	CategoryFW  = "FW"  // 防火墙
	CategoryAC  = "AC"  // AC (控制器)
	CategoryAP  = "AP"  // AP (接入点)
	CategoryPTR = "PTR" // 打印机
	CategoryPRJ = "PRJ" // 投影仪

	// 兼容历史值（统一映射到新编码）
	CategoryDesktop     = CategoryPC
	CategoryLaptop      = CategoryNB
	CategoryDisplay     = CategoryMON
	CategoryPrinter     = CategoryPTR
	CategoryProjector   = CategoryPRJ
	CategoryServer      = CategorySVR
	CategoryWorkstation = CategoryWST
	CategoryIndustrial  = CategoryWST
	CategoryOther       = CategoryWST
)

// AssetCategory represents selectable asset categories
type AssetCategory struct {
	ID               int64       `gorm:"primaryKey" json:"id"`
	Value            string      `gorm:"size:50;uniqueIndex;not null" json:"value"`
	Label            string      `gorm:"size:100;not null" json:"label"`
	Description      string      `gorm:"size:255" json:"description"`
	Scope            string      `gorm:"size:255" json:"scope"`
	AssetType        string      `gorm:"size:20;index;default:it" json:"asset_type"`
	TrackingMode     string      `gorm:"size:16;not null;default:bulk" json:"tracking_mode"`
	Returnable       bool        `gorm:"not null;default:true" json:"returnable"`
	Repairable       bool        `gorm:"not null;default:false" json:"repairable"`
	FinanceRequired  bool        `gorm:"not null;default:false" json:"finance_required"`
	FieldSchema      FieldSchema `gorm:"type:text" json:"field_schema"`
	IssueTargetTypes StringList  `gorm:"type:text" json:"issue_target_types"`
	BuiltIn          bool        `gorm:"default:false" json:"built_in"`
	SortOrder        int         `gorm:"default:0" json:"sort_order"`
	CreatedAt        time.Time   `json:"created_at"`
	UpdatedAt        time.Time   `json:"updated_at"`
}

// GetOwnershipName 返回归属中文名
func (a Asset) GetOwnershipName() string {
	switch strings.ToLower(strings.TrimSpace(a.Ownership)) {
	case OwnershipPersonal:
		return "个人资产"
	case OwnershipPublic:
		fallthrough
	default:
		return "公共资产"
	}
}

// TableName 指定资产类别表名
func (AssetCategory) TableName() string {
	return "asset_categories"
}

// DefaultAssetCategories 默认内置类别
func DefaultAssetCategories() []AssetCategory {
	return []AssetCategory{
		{Value: CategorySVR, Label: "服务器(机架式)", Scope: "采购入库、IT分配、资产列表筛选", AssetType: AssetTypeIT, BuiltIn: true, SortOrder: 10},
		{Value: CategorySVT, Label: "服务器(塔式)", Scope: "采购入库、IT分配、资产列表筛选", AssetType: AssetTypeIT, BuiltIn: true, SortOrder: 20},
		{Value: CategoryPC, Label: "台式机", Scope: "采购入库、IT分配、资产列表筛选", AssetType: AssetTypeIT, BuiltIn: true, SortOrder: 30},
		{Value: CategoryNB, Label: "笔记本", Scope: "采购入库、IT分配、资产列表筛选", AssetType: AssetTypeIT, BuiltIn: true, SortOrder: 40},
		{Value: CategoryWST, Label: "工作站", Scope: "采购入库、IT分配、资产列表筛选", AssetType: AssetTypeIT, BuiltIn: true, SortOrder: 50},
		{Value: CategoryMON, Label: "显示器", Scope: "采购入库、IT分配、资产列表筛选", AssetType: AssetTypeIT, BuiltIn: true, SortOrder: 60},
		{Value: CategoryGPU, Label: "GPU", Scope: "采购入库、IT分配、资产列表筛选", AssetType: AssetTypeIT, BuiltIn: true, SortOrder: 70},
		{Value: CategoryMHD, Label: "移动硬盘", Scope: "采购入库、IT分配、资产列表筛选", AssetType: AssetTypeIT, BuiltIn: true, SortOrder: 80},
		{Value: CategorySTO, Label: "存储设备", Scope: "采购入库、IT分配、资产列表筛选", AssetType: AssetTypeIT, BuiltIn: true, SortOrder: 90},
		{Value: CategorySW, Label: "交换机", Scope: "采购入库、IT分配、资产列表筛选", AssetType: AssetTypeIT, BuiltIn: true, SortOrder: 100},
		{Value: CategoryRT, Label: "路由器", Scope: "采购入库、IT分配、资产列表筛选", AssetType: AssetTypeIT, BuiltIn: true, SortOrder: 110},
		{Value: CategoryFW, Label: "防火墙", Scope: "采购入库、IT分配、资产列表筛选", AssetType: AssetTypeIT, BuiltIn: true, SortOrder: 120},
		{Value: CategoryAC, Label: "AC (控制器)", Scope: "采购入库、IT分配、资产列表筛选", AssetType: AssetTypeIT, BuiltIn: true, SortOrder: 130},
		{Value: CategoryAP, Label: "AP (接入点)", Scope: "采购入库、IT分配、资产列表筛选", AssetType: AssetTypeIT, BuiltIn: true, SortOrder: 140},
		{Value: CategoryPTR, Label: "打印机", Scope: "采购入库、IT分配、资产列表筛选", AssetType: AssetTypeIT, BuiltIn: true, SortOrder: 150},
		{Value: CategoryPRJ, Label: "投影仪", Scope: "采购入库、IT分配、资产列表筛选", AssetType: AssetTypeIT, BuiltIn: true, SortOrder: 160},
	}
}

// DefaultGeneralAssetCategories returns built-in profiles for common office
// supplies and IT components. Field keys are stable historical identifiers;
// labels and ordering may change without invalidating posted order snapshots.
func DefaultGeneralAssetCategories() []AssetCategory {
	commonTargets := StringList{GeneralTargetUser, GeneralTargetDepartment, GeneralTargetStorageLocation}
	bindableTargets := StringList{GeneralTargetUser, GeneralTargetDepartment, GeneralTargetStorageLocation, GeneralTargetITAsset}
	return []AssetCategory{
		{
			Value: "general_disc", Label: "光盘", AssetType: AssetTypeGeneral, BuiltIn: true, SortOrder: 10,
			TrackingMode: GeneralTrackingBulk, Returnable: false, Repairable: false, IssueTargetTypes: commonTargets,
			FieldSchema: FieldSchema{
				{Key: "media_type", Label: "介质类型", Type: FieldTypeSelect, Required: true, Options: []string{"CD-R", "CD-RW", "DVD-R", "DVD+R", "DVD-RW", "DVD+RW"}, SortOrder: 10},
				{Key: "capacity", Label: "容量", Type: FieldTypeSelect, Required: true, Options: []string{"700M", "4.7G", "8.5G"}, SortOrder: 20},
				{Key: "rewritable", Label: "可擦写", Type: FieldTypeBoolean, SortOrder: 30},
				{Key: "write_speed", Label: "写入速度", Type: FieldTypeText, SortOrder: 40},
				{Key: "package_quantity", Label: "每包数量", Type: FieldTypeNumber, Min: float64Value(1), Unit: "片", SortOrder: 50},
			},
		},
		{
			Value: "general_battery", Label: "电池", AssetType: AssetTypeGeneral, BuiltIn: true, SortOrder: 20,
			TrackingMode: GeneralTrackingBulk, Returnable: false, Repairable: false, IssueTargetTypes: commonTargets,
			FieldSchema: FieldSchema{
				{Key: "specification", Label: "型号规格", Type: FieldTypeSelect, Required: true, Options: []string{"AA", "AAA", "C", "D", "9V", "CR2032", "其他"}, SortOrder: 10},
				{Key: "chemistry", Label: "化学类型", Type: FieldTypeSelect, Required: true, Options: []string{"碱性", "锂", "镍氢", "碳性", "其他"}, SortOrder: 20},
				{Key: "voltage", Label: "电压", Type: FieldTypeNumber, Min: float64Value(0), Unit: "V", SortOrder: 30},
				{Key: "capacity_mah", Label: "容量", Type: FieldTypeNumber, Min: float64Value(0), Unit: "mAh", SortOrder: 40},
				{Key: "rechargeable", Label: "可充电", Type: FieldTypeBoolean, SortOrder: 50},
				{Key: "production_date", Label: "生产日期", Type: FieldTypeDate, SortOrder: 60},
				{Key: "expiry_date", Label: "有效期", Type: FieldTypeDate, SortOrder: 70},
			},
		},
		{
			Value: "general_mouse", Label: "鼠标", AssetType: AssetTypeGeneral, BuiltIn: true, SortOrder: 30,
			TrackingMode: GeneralTrackingBulk, Returnable: true, Repairable: true, IssueTargetTypes: bindableTargets,
			FieldSchema: FieldSchema{
				{Key: "connection", Label: "连接方式", Type: FieldTypeSelect, Required: true, Options: []string{"有线", "无线", "蓝牙"}, SortOrder: 10},
				{Key: "interface", Label: "接口", Type: FieldTypeSelect, Options: []string{"USB", "USB-C", "蓝牙", "2.4G"}, SortOrder: 20},
				{Key: "dpi", Label: "DPI", Type: FieldTypeNumber, Min: float64Value(1), SortOrder: 30},
				{Key: "color", Label: "颜色", Type: FieldTypeText, SortOrder: 40},
				{Key: "receiver_number", Label: "接收器编号", Type: FieldTypeText, SortOrder: 50},
			},
		},
		{
			Value: "general_keyboard", Label: "键盘", AssetType: AssetTypeGeneral, BuiltIn: true, SortOrder: 40,
			TrackingMode: GeneralTrackingBulk, Returnable: true, Repairable: true, IssueTargetTypes: bindableTargets,
			FieldSchema: FieldSchema{
				{Key: "connection", Label: "连接方式", Type: FieldTypeSelect, Required: true, Options: []string{"有线", "无线", "蓝牙"}, SortOrder: 10},
				{Key: "interface", Label: "接口", Type: FieldTypeSelect, Options: []string{"USB", "USB-C", "蓝牙", "2.4G"}, SortOrder: 20},
				{Key: "layout", Label: "布局", Type: FieldTypeSelect, Options: []string{"ANSI", "ISO", "JIS", "其他"}, SortOrder: 30},
				{Key: "key_count", Label: "键数", Type: FieldTypeNumber, Min: float64Value(1), SortOrder: 40},
				{Key: "mechanical", Label: "机械键盘", Type: FieldTypeBoolean, SortOrder: 50},
				{Key: "switch", Label: "轴体", Type: FieldTypeText, SortOrder: 60},
			},
		},
		{
			Value: "general_memory", Label: "内存", AssetType: AssetTypeGeneral, BuiltIn: true, SortOrder: 50,
			TrackingMode: GeneralTrackingSerial, Returnable: true, Repairable: true, IssueTargetTypes: bindableTargets,
			FieldSchema: FieldSchema{
				{Key: "ddr_generation", Label: "DDR代际", Type: FieldTypeSelect, Required: true, Options: []string{"DDR3", "DDR4", "DDR5"}, SortOrder: 10},
				{Key: "capacity_gb", Label: "容量", Type: FieldTypeNumber, Required: true, Min: float64Value(1), Unit: "GB", SortOrder: 20},
				{Key: "frequency_mhz", Label: "频率", Type: FieldTypeNumber, Min: float64Value(1), Unit: "MHz", SortOrder: 30},
				{Key: "form_factor", Label: "外形规格", Type: FieldTypeSelect, Options: []string{"DIMM", "SO-DIMM", "其他"}, SortOrder: 40},
				{Key: "ecc", Label: "ECC", Type: FieldTypeBoolean, SortOrder: 50},
				{Key: "voltage", Label: "电压", Type: FieldTypeNumber, Min: float64Value(0), Unit: "V", SortOrder: 60},
				{Key: "serial_number", Label: "序列号", Type: FieldTypeText, Scope: FieldScopeUnit, Required: true, SortOrder: 70},
			},
		},
		{
			Value: "general_disk", Label: "硬盘", AssetType: AssetTypeGeneral, BuiltIn: true, SortOrder: 60,
			TrackingMode: GeneralTrackingSerial, Returnable: true, Repairable: true, IssueTargetTypes: bindableTargets,
			FieldSchema: FieldSchema{
				{Key: "disk_type", Label: "硬盘类型", Type: FieldTypeSelect, Required: true, Options: []string{"HDD", "SSD"}, SortOrder: 10},
				{Key: "capacity_gb", Label: "容量", Type: FieldTypeNumber, Required: true, Min: float64Value(1), Unit: "GB", SortOrder: 20},
				{Key: "interface", Label: "接口", Type: FieldTypeSelect, Required: true, Options: []string{"SATA", "SAS", "NVMe", "USB", "其他"}, SortOrder: 30},
				{Key: "form_factor", Label: "外形规格", Type: FieldTypeSelect, Options: []string{"2.5英寸", "3.5英寸", "M.2", "其他"}, SortOrder: 40},
				{Key: "rpm", Label: "转速", Type: FieldTypeNumber, Min: float64Value(0), Unit: "RPM", SortOrder: 50},
				{Key: "health_percent", Label: "健康度", Type: FieldTypeNumber, Min: float64Value(0), Max: float64Value(100), Unit: "%", SortOrder: 60},
				{Key: "serial_number", Label: "序列号", Type: FieldTypeText, Scope: FieldScopeUnit, Required: true, SortOrder: 70},
				{Key: "sensitive_data", Label: "含敏感数据", Type: FieldTypeBoolean, SortOrder: 80},
				{Key: "erase_status", Label: "数据擦除状态", Type: FieldTypeSelect, Options: []string{"无需擦除", "待擦除", "已擦除", "擦除失败"}, SortOrder: 90},
			},
		},
	}
}

func float64Value(value float64) *float64 { return &value }

func defaultAssetCategoryDefinitions() []AssetCategory {
	categories := append([]AssetCategory{}, DefaultAssetCategories()...)
	return append(categories, DefaultGeneralAssetCategories()...)
}

// AssetCategoryLabelMap 返回类别值与显示名映射（含历史兼容值）
func AssetCategoryLabelMap() map[string]string {
	return map[string]string{
		CategorySVR: "服务器(机架式)",
		CategorySVT: "服务器(塔式)",
		CategoryPC:  "台式机",
		CategoryNB:  "笔记本",
		CategoryWST: "工作站",
		CategoryMON: "显示器",
		CategoryGPU: "GPU",
		CategoryMHD: "移动硬盘",
		CategorySTO: "存储设备",
		CategorySW:  "交换机",
		CategoryRT:  "路由器",
		CategoryFW:  "防火墙",
		CategoryAC:  "AC (控制器)",
		CategoryAP:  "AP (接入点)",
		CategoryPTR: "打印机",
		CategoryPRJ: "投影仪",

		// 历史值兼容
		"desktop":       "台式机",
		"laptop":        "笔记本",
		"display":       "显示器",
		"monitor":       "显示器",
		"printer":       "打印机",
		"projector":     "投影仪",
		"server":        "服务器(机架式)",
		"workstation":   "工作站",
		"industrial_pc": "工作站",
		"network":       "交换机",
		"other":         "工作站",
	}
}

// AssetCategoryAliasMap 返回类别别名到标准编码的映射
func AssetCategoryAliasMap() map[string]string {
	return map[string]string{
		"svr": CategorySVR, "服务器(机架式)": CategorySVR, "机架式服务器": CategorySVR, "服务器": CategorySVR,
		"svt": CategorySVT, "服务器(塔式)": CategorySVT, "塔式服务器": CategorySVT,
		"pc": CategoryPC, "desktop": CategoryPC, "台式机": CategoryPC, "台式电脑": CategoryPC,
		"nb": CategoryNB, "laptop": CategoryNB, "notebook": CategoryNB, "笔记本": CategoryNB, "手提电脑": CategoryNB,
		"wst": CategoryWST, "workstation": CategoryWST, "工作站": CategoryWST, "industrial_pc": CategoryWST, "工控机": CategoryWST,
		"mon": CategoryMON, "monitor": CategoryMON, "display": CategoryMON, "显示器": CategoryMON, "显示屏": CategoryMON,
		"gpu": CategoryGPU,
		"mhd": CategoryMHD, "移动硬盘": CategoryMHD,
		"sto": CategorySTO, "storage": CategorySTO, "存储": CategorySTO, "存储设备": CategorySTO,
		"sw": CategorySW, "switch": CategorySW, "交换机": CategorySW, "network": CategorySW, "网络设备": CategorySW,
		"rt": CategoryRT, "router": CategoryRT, "路由器": CategoryRT,
		"fw": CategoryFW, "firewall": CategoryFW, "防火墙": CategoryFW,
		"ac": CategoryAC, "ac(控制器)": CategoryAC, "ac (控制器)": CategoryAC, "控制器": CategoryAC,
		"ap": CategoryAP, "ap(接入点)": CategoryAP, "ap (接入点)": CategoryAP, "接入点": CategoryAP,
		"ptr": CategoryPTR, "printer": CategoryPTR, "打印机": CategoryPTR,
		"prj": CategoryPRJ, "projector": CategoryPRJ, "投影仪": CategoryPRJ, "投影机": CategoryPRJ,
	}
}

// AssetCategoryOptions returns all supported asset categories with labels
func AssetCategoryOptions() []AssetCategory {
	if DB != nil {
		var categories []AssetCategory
		if err := DB.Order("sort_order ASC, id ASC").Find(&categories).Error; err == nil && len(categories) > 0 {
			return categories
		}
	}
	return DefaultAssetCategories()
}

// 资产状态常量
const (
	AssetStatusIdle          = "idle"           // 闲置
	AssetStatusPendingAccept = "pending_accept" // 待接受
	AssetStatusPendingReturn = "pending_return" // 待归还确认
	AssetStatusInUse         = "in_use"         // 在用
	AssetStatusMaintenance   = "maintenance"    // 维修中
	AssetStatusScrapped      = "scrapped"       // 已报废（历史值）
	AssetStatusDisposed      = "disposed"       // 已处置
)

// 资产归属常量
const (
	OwnershipPublic   = "public"   // 公共资产（部门名下）
	OwnershipPersonal = "personal" // 个人资产（个人名下）
)

// Specifications 资产规格（JSON字段）
type Specifications struct {
	CPU     string `json:"cpu,omitempty"`
	Memory  string `json:"memory,omitempty"`
	Storage string `json:"storage,omitempty"`
	GPU     string `json:"gpu,omitempty"`
	Screen  string `json:"screen,omitempty"`
	Other   string `json:"other,omitempty"`
}

// Value 实现 driver.Valuer 接口
func (s Specifications) Value() (driver.Value, error) {
	return json.Marshal(s)
}

// Scan 实现 sql.Scanner 接口
func (s *Specifications) Scan(value interface{}) error {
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
	return json.Unmarshal(bytes, s)
}

// Asset 资产模型
type Asset struct {
	ID                      int64          `gorm:"primaryKey" json:"id"`
	AssetNo                 string         `gorm:"uniqueIndex;size:50;not null" json:"asset_no"`
	Category                string         `gorm:"size:20;not null" json:"category"`
	Ownership               string         `gorm:"size:20;not null;default:public" json:"ownership"`
	Name                    string         `gorm:"size:100;not null" json:"name"`
	Brand                   string         `gorm:"size:50" json:"brand"`
	Model                   string         `gorm:"size:100" json:"model"`
	SN                      string         `gorm:"uniqueIndex;size:100" json:"sn"`
	Specifications          Specifications `gorm:"type:text" json:"specifications"`
	PurchaseDate            *time.Time     `json:"purchase_date"`
	PurchasePrice           float64        `gorm:"type:decimal(12,2)" json:"purchase_price"`
	Supplier                string         `gorm:"size:100" json:"supplier"`
	WarrantyYears           int            `json:"warranty_years"`
	WarrantyEndDate         *time.Time     `json:"warranty_end_date"`
	Status                  string         `gorm:"size:20;not null;default:idle" json:"status"`
	Location                string         `gorm:"size:200" json:"location"`
	ResponsibleUserID       *int64         `gorm:"index" json:"responsible_user_id"`
	ResponsibleUser         *User          `gorm:"foreignKey:ResponsibleUserID" json:"responsible_user,omitempty"`
	ResponsibleDepartmentID *int64         `gorm:"index" json:"responsible_department_id"`
	ResponsibleDepartment   *Department    `gorm:"foreignKey:ResponsibleDepartmentID" json:"responsible_department,omitempty"`
	PendingUserID           *int64         `gorm:"index" json:"pending_user_id"`
	PendingUser             *User          `gorm:"foreignKey:PendingUserID" json:"pending_user,omitempty"`
	PendingDepartmentID     *int64         `gorm:"index" json:"pending_department_id"`
	PendingDepartment       *Department    `gorm:"foreignKey:PendingDepartmentID" json:"pending_department,omitempty"`
	PendingLocation         string         `gorm:"size:200" json:"pending_location"`
	ReturnRequestedByID     *int64         `gorm:"index" json:"return_requested_by_id"`
	ReturnRequestedBy       *User          `gorm:"foreignKey:ReturnRequestedByID" json:"return_requested_by,omitempty"`
	ReturnRequestRemark     string         `gorm:"size:500" json:"return_request_remark"`
	ReturnRequestedAt       *time.Time     `json:"return_requested_at"`
	PhotoURL                string         `gorm:"size:255" json:"photo_url"`
	QRCodeURL               string         `gorm:"size:255" json:"qr_code_url"`
	// 财务信息
	FinanceAssetNo    string  `gorm:"size:50" json:"finance_asset_no"`
	OriginalValue     float64 `gorm:"type:decimal(12,2)" json:"original_value"`
	DepreciationYears int     `json:"depreciation_years"`
	NetValue          float64 `gorm:"type:decimal(12,2)" json:"net_value"`
	InvoiceNo         string  `gorm:"size:100" json:"invoice_no"`
	// 采购信息
	ContractNo        string `gorm:"size:100" json:"contract_no"`
	PurchaseOrderNo   string `gorm:"size:100" json:"purchase_order_no"`
	PurchaseRequestNo string `gorm:"size:100" json:"purchase_request_no"`
	// 时间戳
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}

// TableName 指定表名
func (Asset) TableName() string {
	return "assets"
}

// IsIdle 检查资产是否闲置
func (a *Asset) IsIdle() bool {
	return a.Status == AssetStatusIdle
}

// IsInUse 检查资产是否在用
func (a *Asset) IsInUse() bool {
	return a.Status == AssetStatusInUse
}

// GetCategoryName 获取类别中文名
func (a *Asset) GetCategoryName() string {
	if name, ok := AssetCategoryLabelMap()[strings.TrimSpace(a.Category)]; ok {
		return name
	}
	return a.Category
}

// GetStatusName 获取状态中文名
func (a *Asset) GetStatusName() string {
	names := map[string]string{
		AssetStatusIdle:          "闲置",
		AssetStatusPendingAccept: "待接受",
		AssetStatusPendingReturn: "待归还确认",
		AssetStatusInUse:         "在用",
		AssetStatusMaintenance:   "维修中",
		AssetStatusScrapped:      "已报废",
		AssetStatusDisposed:      "已处置",
	}

	if name, ok := names[a.Status]; ok {
		return name
	}
	return a.Status
}

// AcceptanceCapitalizationPrint represents a print record for acceptance capitalization form
type AcceptanceCapitalizationPrint struct {
	ID                  string     `gorm:"primaryKey;size:50" json:"id"`
	WorkflowID          string     `gorm:"size:50;not null;index" json:"workflow_id"`
	WorkflowNo          string     `gorm:"size:100;not null" json:"workflow_no"`
	AssetID             int64      `gorm:"not null;index" json:"asset_id"`
	AssetNo             string     `gorm:"size:100;not null" json:"asset_no"`
	PurchaseRequestNo   string     `gorm:"size:100" json:"purchase_request_no"`
	AcceptWorkflowNo    string     `gorm:"size:100;not null" json:"accept_workflow_no"`
	Supplier            string     `gorm:"size:255" json:"supplier"`
	SupplierAddress     string     `gorm:"size:500" json:"supplier_address"`
	SupplierContact     string     `gorm:"size:100" json:"supplier_contact"`
	SupplierPhone       string     `gorm:"size:50" json:"supplier_phone"`
	CheckAppearance     string     `gorm:"size:500" json:"check_appearance"`
	CheckAttachment     string     `gorm:"size:500" json:"check_attachment"`
	CheckConfig         string     `gorm:"size:500" json:"check_config"`
	CheckSafety         string     `gorm:"size:500" json:"check_safety"`
	CheckAftersale      string     `gorm:"size:500" json:"check_aftersale"`
	CheckFunction       string     `gorm:"size:500" json:"check_function"`
	CheckPerformance    string     `gorm:"size:500" json:"check_performance"`
	CheckCompatibility  string     `gorm:"size:500" json:"check_compatibility"`
	CheckOther          string     `gorm:"size:500" json:"check_other"`
	AcceptHandler       string     `gorm:"size:100" json:"accept_handler"`
	AcceptHandledAt     string     `gorm:"size:50" json:"accept_handled_at"`
	PurchaseHandler     string     `gorm:"size:100" json:"purchase_handler"`
	PurchaseHandledAt   string     `gorm:"size:50" json:"purchase_handled_at"`
	AssetAdminHandler   string     `gorm:"size:100" json:"asset_admin_handler"`
	AssetAdminHandledAt string     `gorm:"size:50" json:"asset_admin_handled_at"`
	ITHandler           string     `gorm:"size:100" json:"it_handler"`
	ITHandledAt         string     `gorm:"size:50" json:"it_handled_at"`
	CategoryLabel       string     `gorm:"size:100" json:"category_label"`
	Model               string     `gorm:"size:100" json:"model"`
	SN                  string     `gorm:"size:100" json:"sn"`
	Brand               string     `gorm:"size:100" json:"brand"`
	WarrantyEndDate     string     `gorm:"size:50" json:"warranty_end_date"`
	AssetInfoLine       string     `gorm:"type:text" json:"asset_info_line"`
	Remark              string     `gorm:"type:text" json:"remark"`
	PrintedAt           *time.Time `json:"printed_at"`
	CreatedAt           time.Time  `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt           time.Time  `gorm:"autoUpdateTime" json:"updated_at"`
}

// TableName specifies the table name for AcceptanceCapitalizationPrint
func (AcceptanceCapitalizationPrint) TableName() string {
	return "acceptance_capitalization_prints"
}
