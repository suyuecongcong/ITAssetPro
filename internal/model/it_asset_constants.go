package model

// IT 资产状态常量
const (
	ITAssetStatusIdle          = "idle"           // 闲置
	ITAssetStatusPendingAccept = "pending_accept" // 待接受
	ITAssetStatusPendingReturn = "pending_return" // 待归还确认
	ITAssetStatusInUse         = "in_use"         // 在用
	ITAssetStatusMaintenance   = "maintenance"    // 维修中
	ITAssetStatusInTransit     = "in_transit"     // 寄回中（区域邮寄总部途中）
	ITAssetStatusScrapped      = "scrapped"       // 已报废
	ITAssetStatusDisposed      = "disposed"       // 已处置
)

// IT 资产归属常量
const (
	ITAssetOwnershipPublic   = "public"   // 公共资产
	ITAssetOwnershipPersonal = "personal" // 个人资产
)

// IT 资产流转类型常量
const (
	ITFlowTypeInbound  = "inbound"  // 入库
	ITFlowTypeOutbound = "outbound" // 出库
	ITFlowTypeReturn   = "return"   // 归还
	ITFlowTypeRepair   = "repair"   // 维修
	ITFlowTypeScrap    = "scrap"    // 报废
	ITFlowTypeTransfer = "transfer" // 调拨
	ITFlowTypeUpdate   = "update"   // 信息更新
)

// IT 操作单状态常量
const (
	ITOrderStatusPending   = "pending"   // 待处理
	ITOrderStatusApproved  = "approved"  // 已审批
	ITOrderStatusCompleted = "completed" // 已完成
	ITOrderStatusRejected  = "rejected"  // 已拒绝
)

// IT 入库来源常量
const (
	ITInboundSourcePurchase = "purchase" // 采购
	ITInboundSourceTransfer = "transfer" // 调拨
	ITInboundSourceDonation = "donation" // 捐赠
)

// IT 维修申请类型
const (
	ITRepairTypeManual = "manual" // 手动申请
	ITRepairTypeAuto   = "auto"   // 自动申请
)

// IT 维修请求类别
const (
	ITRepairCategoryRepair  = "repair"  // 维修
	ITRepairCategoryUpgrade = "upgrade" // 扩容
)

// 资产类型标识（用于工作流模板）
const (
	AssetTypeIT              = "it"
	AssetTypeGeneral         = "general"
	AssetTypeAdmin           = "admin"
	AssetTypeAdminConsumable = "admin_consumable"
	AssetTypeIntangible      = "intangible"
)
