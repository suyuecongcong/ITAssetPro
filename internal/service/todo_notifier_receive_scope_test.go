package service

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"ITAssetPro/internal/model"
)

func TestAssetReceiveResultNotificationUsesLocationBeforeDepartment(t *testing.T) {
	const (
		localAdminID int64 = 8101
		localITID    int64 = 8102
		deptAdminID  int64 = 8103
		deptITID     int64 = 8104
		otherAdminID int64 = 8105
		otherITID    int64 = 8106
		inactiveID   int64 = 8107
		assetID      int64 = 8199
		deptID       int64 = 8110
		otherDeptID  int64 = 8120
	)
	tests := []struct {
		name      string
		trigger   string
		location  string
		assetDept bool
		locations []model.PersonnelStorageLocation
		want      map[string]int
	}{
		{
			name: "normal/direct position routes confirmation only to local role owners", trigger: model.TodoTriggerAssetReceiveConfirmed,
			location: "苏州", assetDept: true,
			locations: []model.PersonnelStorageLocation{{Name: "苏州", Source: model.StorageLocationSourceManual,
				RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {localAdminID}, model.RoleITEngineer: {localITID}}}},
			want: map[string]int{"local-admin": 1, "local-it": 1},
		},
		{
			name: "normal/cancel routes to position owner rather than global role", trigger: model.TodoTriggerAssetReceiveCanceled,
			location: "苏州", assetDept: true,
			locations: []model.PersonnelStorageLocation{{Name: "苏州", Source: model.StorageLocationSourceManual,
				RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {localAdminID}, model.RoleITEngineer: {localITID}}}},
			want: map[string]int{"local-admin": 1, "local-it": 1},
		},
		{
			name: "boundary/same person in both position roles receives once", trigger: model.TodoTriggerAssetReceiveConfirmed,
			location: "苏州", assetDept: true,
			locations: []model.PersonnelStorageLocation{{Name: "苏州", Source: model.StorageLocationSourceManual,
				RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {localAdminID}, model.RoleITEngineer: {localAdminID}}}},
			want: map[string]int{"local-admin": 1},
		},
		{
			name: "boundary/child position inherits nearest parent owners", trigger: model.TodoTriggerAssetReceiveConfirmed,
			location: "成都综合管理部", assetDept: true,
			locations: []model.PersonnelStorageLocation{
				{Name: "成都", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {localAdminID}, model.RoleITEngineer: {localITID}}},
				{Name: "成都综合管理部", ParentName: "成都", Source: model.StorageLocationSourceManual},
			},
			want: map[string]int{"local-admin": 1, "local-it": 1},
		},
		{
			name: "boundary/one configured position role suppresses department for other role", trigger: model.TodoTriggerAssetReceiveConfirmed,
			location: "苏州", assetDept: true,
			locations: []model.PersonnelStorageLocation{{Name: "苏州", Source: model.StorageLocationSourceManual,
				RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {localAdminID}}}},
			want: map[string]int{"local-admin": 1},
		},
		{
			name: "error/unknown position falls back to asset department", trigger: model.TodoTriggerAssetReceiveConfirmed,
			location: "未配置库位", assetDept: true,
			want: map[string]int{"dept-admin": 1, "dept-it": 1},
		},
		{
			name: "error/inactive position owner falls back to asset department", trigger: model.TodoTriggerAssetReceiveConfirmed,
			location: "苏州", assetDept: true,
			locations: []model.PersonnelStorageLocation{{Name: "苏州", Source: model.StorageLocationSourceManual,
				RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {inactiveID}}}},
			want: map[string]int{"dept-admin": 1, "dept-it": 1},
		},
		{
			name: "error/no position and no asset department sends to nobody", trigger: model.TodoTriggerAssetReceiveConfirmed,
			location: "未配置库位", want: map[string]int{},
		},
		{
			name: "normal/return request routes only to Suzhou position managers", trigger: model.TodoTriggerAssetReturnCreated,
			location: "苏州", assetDept: true,
			locations: []model.PersonnelStorageLocation{{Name: "苏州", Source: model.StorageLocationSourceManual,
				RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {localAdminID}, model.RoleITEngineer: {localITID}}}},
			want: map[string]int{"local-admin": 1, "local-it": 1},
		},
		{
			name: "normal/return request inherits Chengdu parent managers", trigger: model.TodoTriggerAssetReturnCreated,
			location: "成都综合管理部", assetDept: true,
			locations: []model.PersonnelStorageLocation{
				{Name: "成都", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {localAdminID}, model.RoleITEngineer: {localITID}}},
				{Name: "成都综合管理部", ParentName: "成都", Source: model.StorageLocationSourceManual},
			},
			want: map[string]int{"local-admin": 1, "local-it": 1},
		},
		{
			name: "boundary/return request with a single position role does not fall back for the other", trigger: model.TodoTriggerAssetReturnCreated,
			location: "苏州", assetDept: true,
			locations: []model.PersonnelStorageLocation{{Name: "苏州", Source: model.StorageLocationSourceManual,
				RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {localAdminID}}}},
			want: map[string]int{"local-admin": 1},
		},
		{
			name: "boundary/return request deduplicates same person in both position roles", trigger: model.TodoTriggerAssetReturnCreated,
			location: "苏州", assetDept: true,
			locations: []model.PersonnelStorageLocation{{Name: "苏州", Source: model.StorageLocationSourceManual,
				RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {localAdminID}, model.RoleITEngineer: {localAdminID}}}},
			want: map[string]int{"local-admin": 1},
		},
		{
			name: "boundary/return request location route works without asset department", trigger: model.TodoTriggerAssetReturnCreated,
			location: "苏州",
			locations: []model.PersonnelStorageLocation{{Name: "苏州", Source: model.StorageLocationSourceManual,
				RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {localAdminID}}}},
			want: map[string]int{"local-admin": 1},
		},
		{
			name: "error/return request unknown position falls back to asset department", trigger: model.TodoTriggerAssetReturnCreated,
			location: "未配置库位", assetDept: true,
			want: map[string]int{"dept-admin": 1, "dept-it": 1},
		},
		{
			name: "error/return request inactive position manager falls back to department", trigger: model.TodoTriggerAssetReturnCreated,
			location: "苏州", assetDept: true,
			locations: []model.PersonnelStorageLocation{{Name: "苏州", Source: model.StorageLocationSourceManual,
				RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {inactiveID}}}},
			want: map[string]int{"dept-admin": 1, "dept-it": 1},
		},
		{
			name: "error/return request without position or department has no recipients", trigger: model.TodoTriggerAssetReturnCreated,
			location: "未配置库位", want: map[string]int{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setupInventoryTaskServiceTestDB(t)
			if err := model.DB.AutoMigrate(&model.AppSetting{}, &model.WxUser{}, &model.TodoNotificationSetting{}, &model.NotificationLog{}); err != nil {
				t.Fatalf("migrate notification tables: %v", err)
			}
			if err := model.DB.Create(&[]model.Department{
				{ID: deptID, Name: "资产部门", Code: "receive-dept"},
				{ID: otherDeptID, Name: "其他部门", Code: "other-dept"},
			}).Error; err != nil {
				t.Fatal(err)
			}
			users := []model.User{
				{ID: localAdminID, Username: "local-admin", WxUserID: "local-admin", Status: model.UserStatusActive},
				{ID: localITID, Username: "local-it", WxUserID: "local-it", Status: model.UserStatusActive},
				{ID: deptAdminID, Username: "dept-admin", WxUserID: "dept-admin", Status: model.UserStatusActive},
				{ID: deptITID, Username: "dept-it", WxUserID: "dept-it", Status: model.UserStatusActive},
				{ID: otherAdminID, Username: "other-admin", WxUserID: "other-admin", Status: model.UserStatusActive},
				{ID: otherITID, Username: "other-it", WxUserID: "other-it", Status: model.UserStatusActive},
				{ID: inactiveID, Username: "inactive", WxUserID: "inactive", Status: model.UserStatusInactive},
			}
			if err := model.DB.Create(&users).Error; err != nil {
				t.Fatal(err)
			}
			roles := []model.DepartmentRoleAssignment{
				{DepartmentID: deptID, UserID: deptAdminID, Role: model.RoleAssetAdmin},
				{DepartmentID: deptID, UserID: deptITID, Role: model.RoleITEngineer},
				{DepartmentID: otherDeptID, UserID: otherAdminID, Role: model.RoleAssetAdmin},
				{DepartmentID: otherDeptID, UserID: otherITID, Role: model.RoleITEngineer},
			}
			if err := model.DB.Create(&roles).Error; err != nil {
				t.Fatal(err)
			}
			if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, tt.locations); err != nil {
				t.Fatal(err)
			}
			setting := model.TodoNotificationSetting{
				TriggerType: tt.trigger, Enabled: true,
				TargetRoles: model.StringList{model.RoleAssetAdmin, model.RoleITEngineer},
			}
			if err := model.DB.Create(&setting).Error; err != nil {
				t.Fatal(err)
			}
			asset := model.ITAsset{ID: assetID, AssetNo: "RECEIVE-8199", Category: model.CategoryPC,
				Name: "领用通知测试", Status: model.ITAssetStatusInUse, Location: tt.location}
			if tt.assetDept {
				asset.ResponsibleDepartmentID = int64PointerForServiceTest(deptID)
			}
			if err := model.DB.Create(&asset).Error; err != nil {
				t.Fatal(err)
			}

			n := &TodoNotifier{baseURL: "http://example.test"}
			if tt.trigger == model.TodoTriggerAssetReturnCreated {
				n.NotifyAssetReturnRequest(context.Background(), &asset, nil)
			} else if tt.trigger == model.TodoTriggerAssetReceiveCanceled {
				n.NotifyAssetReceiveCanceled(context.Background(), assetID, 0)
			} else {
				n.NotifyAssetReceiveConfirmed(context.Background(), assetID, 0)
			}
			var logs []model.NotificationLog
			if err := model.DB.Where("trigger_type = ? AND channel = ?", tt.trigger, model.NotificationChannelWeChat).Find(&logs).Error; err != nil {
				t.Fatal(err)
			}
			got := map[string]int{}
			for _, log := range logs {
				for _, recipient := range strings.Split(log.Recipients, "|") {
					if recipient != "" {
						got[recipient]++
					}
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("notification recipients = %v, want %v (logs=%+v)", got, tt.want, logs)
			}
		})
	}
}
