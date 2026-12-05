package model

import "testing"

func TestITAsset_TableName(t *testing.T) {
	a := ITAsset{}
	if a.TableName() != "it_assets" {
		t.Errorf("expected it_assets, got %s", a.TableName())
	}
}

func TestITAsset_StatusMethods(t *testing.T) {
	tests := []struct {
		status  string
		isIdle  bool
		isInUse bool
	}{
		{ITAssetStatusIdle, true, false},
		{ITAssetStatusInUse, false, true},
		{ITAssetStatusPendingAccept, false, false},
		{ITAssetStatusMaintenance, false, false},
	}
	for _, tt := range tests {
		a := ITAsset{Status: tt.status}
		if a.IsIdle() != tt.isIdle {
			t.Errorf("status=%s IsIdle()=%v want=%v", tt.status, a.IsIdle(), tt.isIdle)
		}
		if a.IsInUse() != tt.isInUse {
			t.Errorf("status=%s IsInUse()=%v want=%v", tt.status, a.IsInUse(), tt.isInUse)
		}
	}
}

func TestITAsset_GetStatusName(t *testing.T) {
	names := map[string]string{
		ITAssetStatusIdle:          "闲置",
		ITAssetStatusInUse:         "在用",
		ITAssetStatusPendingAccept: "待接受",
		ITAssetStatusPendingReturn: "待归还确认",
		ITAssetStatusMaintenance:   "维修中",
		ITAssetStatusScrapped:      "已报废",
		ITAssetStatusDisposed:      "已处置",
	}
	for status, expected := range names {
		a := ITAsset{Status: status}
		if got := a.GetStatusName(); got != expected {
			t.Errorf("status=%s got=%q want=%q", status, got, expected)
		}
	}
}

func TestITAsset_GetCategoryName(t *testing.T) {
	a := ITAsset{Category: "PC"}
	if a.GetCategoryName() != "台式机" {
		t.Errorf("expected 台式机, got %s", a.GetCategoryName())
	}
	a2 := ITAsset{Category: "NB"}
	if a2.GetCategoryName() != "笔记本" {
		t.Errorf("expected 笔记本, got %s", a2.GetCategoryName())
	}
}

func TestITAsset_GetOwnershipName(t *testing.T) {
	a := ITAsset{Ownership: ITAssetOwnershipPublic}
	if a.GetOwnershipName() != "公共资产" {
		t.Errorf("expected 公共资产, got %s", a.GetOwnershipName())
	}
	a2 := ITAsset{Ownership: ITAssetOwnershipPersonal}
	if a2.GetOwnershipName() != "个人资产" {
		t.Errorf("expected 个人资产, got %s", a2.GetOwnershipName())
	}
}

func TestITAssetFromAsset_Conversion(t *testing.T) {
	a := &Asset{ID: 1, AssetNo: "ZC-001", Name: "Test", Status: ITAssetStatusIdle}
	ita := ITAssetFromAsset(a)
	if ita.ID != 1 || ita.AssetNo != "ZC-001" || ita.Name != "Test" {
		t.Errorf("conversion failed: %+v", ita)
	}
}

func TestITAssetFromAsset_Nil(t *testing.T) {
	if ITAssetFromAsset(nil) != nil {
		t.Error("expected nil")
	}
}

func TestITOrder_TableNames(t *testing.T) {
	tables := map[string]string{
		(&ITInboundOrder{}).TableName():      "it_inbound_orders",
		(&ITInboundOrderItem{}).TableName():  "it_inbound_order_items",
		(&ITOutboundOrder{}).TableName():     "it_outbound_orders",
		(&ITOutboundOrderItem{}).TableName(): "it_outbound_order_items",
		(&ITReturnOrder{}).TableName():       "it_return_orders",
		(&ITReturnOrderItem{}).TableName():   "it_return_order_items",
		(&ITRepairOrder{}).TableName():       "it_repair_orders",
		(&ITScrapOrder{}).TableName():        "it_scrap_orders",
		(&ITScrapOrderItem{}).TableName():    "it_scrap_order_items",
		(&ITAssetFlow{}).TableName():         "it_asset_flows",
	}
	for got, want := range tables {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestITRepairOrder_GetStatusName(t *testing.T) {
	names := map[string]string{
		ITOrderStatusPending:   "待处理",
		ITOrderStatusApproved:  "处理中",
		ITOrderStatusRejected:  "已拒绝",
		ITOrderStatusCompleted: "已完成",
	}
	for status, expected := range names {
		r := ITRepairOrder{Status: status}
		if got := r.GetStatusName(); got != expected {
			t.Errorf("status=%s got=%q want=%q", status, got, expected)
		}
	}
}

func TestITRepairOrder_GetRequestCategoryName(t *testing.T) {
	r := ITRepairOrder{RequestCategory: ITRepairCategoryRepair}
	if r.GetRequestCategoryName() != "维修" {
		t.Errorf("expected 维修, got %s", r.GetRequestCategoryName())
	}
	r2 := ITRepairOrder{RequestCategory: ITRepairCategoryUpgrade}
	if r2.GetRequestCategoryName() != "扩容" {
		t.Errorf("expected 扩容, got %s", r2.GetRequestCategoryName())
	}
}

func TestITRepairOrder_GetRequestTypeName(t *testing.T) {
	r := ITRepairOrder{RepairType: ITRepairTypeManual}
	if r.GetRequestTypeName() != "手动申请" {
		t.Errorf("expected 手动申请, got %s", r.GetRequestTypeName())
	}
	r2 := ITRepairOrder{RepairType: ITRepairTypeAuto}
	if r2.GetRequestTypeName() != "系统自动" {
		t.Errorf("expected 系统自动, got %s", r2.GetRequestTypeName())
	}
}

func TestITAssetFlow_GetFlowTypeName(t *testing.T) {
	names := map[string]string{
		ITFlowTypeInbound:  "入库",
		ITFlowTypeOutbound: "出库",
		ITFlowTypeReturn:   "归还",
		ITFlowTypeRepair:   "维修",
		ITFlowTypeScrap:    "报废",
		ITFlowTypeTransfer: "调拨",
		ITFlowTypeUpdate:   "信息更新",
	}
	for flowType, expected := range names {
		f := ITAssetFlow{FlowType: flowType}
		if got := f.GetFlowTypeName(); got != expected {
			t.Errorf("flowType=%s got=%q want=%q", flowType, got, expected)
		}
	}
}
