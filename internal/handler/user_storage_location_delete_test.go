package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func storageLocationDeleteTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	previous := model.DB
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { model.DB = previous; _ = sqlDB.Close() })
	if err := db.AutoMigrate(&model.AppSetting{}, &model.ITAsset{}, &model.Asset{}, &model.AdminAsset{},
		&model.GeneralStockBatch{}, &model.GeneralAssetUnit{}, &model.GeneralAssetAllocation{},
		&model.IntangibleAsset{}, &model.IntangibleOutboundOrder{}, &model.IntangibleOutboundOrderItem{}, &model.ITOutboundOrder{},
		&model.AdminOutboundOrder{}, &model.GeneralOutboundOrder{}, &model.GeneralReturnOrder{}, &model.GeneralReturnOrderItem{}, &model.WorkflowInstance{}, &model.OperationLog{}); err != nil {
		t.Fatal(err)
	}
	model.DB = db
	return db
}

type storageLocationDeleteResponse struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func deleteStorageLocationRequest(t *testing.T, name, role string) (*httptest.ResponseRecorder, storageLocationDeleteResponse) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("role", role); c.Set("roles", []string{role}); c.Set("user_id", int64(1)) })
	r.DELETE("/api/storage-locations/:name", middleware.RoleAuth(model.RoleAdmin), NewUserHandler().DeleteStorageLocation)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/storage-locations/"+url.PathEscape(name), nil))
	var response storageLocationDeleteResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	return w, response
}

func seedDeletableLocation(t *testing.T, source string) {
	t.Helper()
	if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, []model.PersonnelStorageLocation{
		{Name: "待清理机房", Source: source, RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {1}}},
		{Name: "保留机房", Source: model.StorageLocationSourceManual},
	}); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteStorageLocation(t *testing.T) {
	for _, source := range []string{model.StorageLocationSourceManual, model.StorageLocationSourceBuiltin} {
		t.Run(source, func(t *testing.T) {
			db := storageLocationDeleteTestDB(t)
			seedDeletableLocation(t, source)
			w, response := deleteStorageLocationRequest(t, "待清理机房", model.RoleAdmin)
			if w.Code != http.StatusOK || response.Code != 0 {
				t.Fatalf("delete: %d %s", w.Code, w.Body.String())
			}
			for reload := 0; reload < 2; reload++ {
				locations, err := model.LoadPersonnelStorageLocations()
				if err != nil || len(locations) != 1 || locations[0].Name != "保留机房" {
					t.Fatalf("deleted location reappeared or sibling lost: %+v, %v", locations, err)
				}
			}
			var logs int64
			if err := db.Model(&model.OperationLog{}).Where("op_type = ?", "storage_location_delete").Count(&logs).Error; err != nil || logs != 1 {
				t.Fatalf("delete audit count=%d error=%v", logs, err)
			}
		})
	}
}

func TestDeleteStorageLocationRejectsReferences(t *testing.T) {
	for _, tc := range []struct {
		name string
		seed func(*gorm.DB) error
	}{
		{"IT asset", func(db *gorm.DB) error {
			return db.Create(&model.ITAsset{AssetNo: "IT-1", SN: "SN-1", Name: "电脑", Category: "NB", Location: " 待清理机房 "}).Error
		}},
		{"pending IT location", func(db *gorm.DB) error {
			return db.Create(&model.ITAsset{AssetNo: "IT-1", SN: "SN-1", Name: "电脑", Category: "NB", PendingLocation: "待清理机房"}).Error
		}},
		{"normalized built-in location", func(db *gorm.DB) error {
			return db.Create(&model.ITAsset{AssetNo: "IT-1", SN: "SN-1", Name: "电脑", Category: "NB", Location: "总部 / 待清理机房"}).Error
		}},
		{"admin asset", func(db *gorm.DB) error {
			return db.Create(&model.AdminAsset{AssetNo: "AD-1", Category: "desk", Name: "桌子", Location: "待清理机房"}).Error
		}},
		{"stock", func(db *gorm.DB) error {
			return db.Create(&model.GeneralStockBatch{ItemID: 1, BatchNo: "B-1", StorageLocation: "待清理机房", AvailableQuantity: 1}).Error
		}},
		{"allocation", func(db *gorm.DB) error {
			return db.Create(&model.GeneralAssetAllocation{ItemID: 1, TargetType: model.GeneralTargetStorageLocation, TargetStorageLocation: "待清理机房", Quantity: 1, Status: model.GeneralAllocationStatusActive}).Error
		}},
		{"license", func(db *gorm.DB) error {
			return db.Create(&model.IntangibleAsset{AssetNo: "IA-1", Name: "软件", Category: "software", ResponsibleStorageLocation: "待清理机房"}).Error
		}},
		{"pending outbound", func(db *gorm.DB) error {
			return db.Create(&model.ITOutboundOrder{OrderNo: "OUT-1", Status: model.WorkflowStatusPending, TargetLocation: "待清理机房"}).Error
		}},
		{"pending return", func(db *gorm.DB) error {
			return db.Create(&model.GeneralReturnOrder{OrderNo: "RET-1", Status: model.WorkflowStatusPending, Items: []model.GeneralReturnOrderItem{{ItemID: 1, Quantity: 1, TargetStorageLocation: "待清理机房"}}}).Error
		}},
		{"pending workflow nested location", func(db *gorm.DB) error {
			return db.Create(&model.WorkflowInstance{ID: "WF-1", BusinessType: model.BusinessTypePurchaseEntry, Status: model.WorkflowStatusPending, FormData: model.FormData{"assets": []interface{}{map[string]interface{}{"location": "待清理机房"}}}}).Error
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := storageLocationDeleteTestDB(t)
			seedDeletableLocation(t, model.StorageLocationSourceManual)
			if err := tc.seed(db); err != nil {
				t.Fatal(err)
			}
			name := "待清理机房"
			if tc.name == "normalized built-in location" {
				name = "总部-待清理机房"
			}
			w, response := deleteStorageLocationRequest(t, name, model.RoleAdmin)
			if w.Code != http.StatusBadRequest || !strings.Contains(response.Message, "使用") {
				t.Fatalf("referenced location deleted: %d %s", w.Code, w.Body.String())
			}
			var saved []model.PersonnelStorageLocation
			if err := model.GetJSONSetting(model.PersonnelStorageLocationSettingKey, &saved); err != nil || len(saved) != 2 || len(saved[0].RoleAssignments) != 1 {
				t.Fatalf("rejected deletion changed settings: %+v %v", saved, err)
			}
		})
	}
}

func TestDeleteStorageLocationLegacyAndHistoricalRecords(t *testing.T) {
	db := storageLocationDeleteTestDB(t)
	if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, []string{"Old Room", "Keep Room"}); err != nil {
		t.Fatal(err)
	}
	asset := model.ITAsset{AssetNo: "OLD-IT", SN: "OLD-SN", Name: "电脑", Category: "NB", Location: "Old Room"}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&asset).Error; err != nil {
		t.Fatal(err)
	}
	w, _ := deleteStorageLocationRequest(t, " old room ", model.RoleAdmin)
	if w.Code != http.StatusOK {
		t.Fatalf("legacy delete: %d %s", w.Code, w.Body.String())
	}
	locations, err := model.LoadPersonnelStorageLocations()
	if err != nil || len(locations) != 1 || locations[0].Name != "Keep Room" {
		t.Fatalf("legacy locations: %+v %v", locations, err)
	}
	var historical model.ITAsset
	if err := db.Unscoped().First(&historical, asset.ID).Error; err != nil || historical.Location != "Old Room" {
		t.Fatalf("history changed: %+v %v", historical, err)
	}
}

func TestDeleteStorageLocationQueryFailurePreservesSettings(t *testing.T) {
	db := storageLocationDeleteTestDB(t)
	seedDeletableLocation(t, model.StorageLocationSourceManual)
	if err := db.Migrator().DropTable(&model.GeneralStockBatch{}); err != nil {
		t.Fatal(err)
	}
	w, _ := deleteStorageLocationRequest(t, "待清理机房", model.RoleAdmin)
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("query failure ignored: %d %s", w.Code, w.Body.String())
	}
	var saved []model.PersonnelStorageLocation
	if err := model.GetJSONSetting(model.PersonnelStorageLocationSettingKey, &saved); err != nil || len(saved) != 2 {
		t.Fatalf("settings changed: %+v %v", saved, err)
	}
}

func TestDeleteStorageLocationRejectsChildrenAndUnauthorizedRequests(t *testing.T) {
	storageLocationDeleteTestDB(t)
	if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, []model.PersonnelStorageLocation{
		{Name: "总部", Source: model.StorageLocationSourceManual}, {Name: "总部-机房", ParentName: "总部", Source: model.StorageLocationSourceManual},
	}); err != nil {
		t.Fatal(err)
	}
	w, response := deleteStorageLocationRequest(t, "总部", model.RoleAdmin)
	if w.Code != http.StatusBadRequest || !strings.Contains(response.Message, "子位置") {
		t.Fatalf("parent deleted: %s", w.Body.String())
	}
	w, _ = deleteStorageLocationRequest(t, "总部-机房", model.RoleEmployee)
	if w.Code != http.StatusForbidden {
		t.Fatalf("unauthorized deletion: %d %s", w.Code, w.Body.String())
	}
	w, _ = deleteStorageLocationRequest(t, "不存在", model.RoleAdmin)
	if w.Code != http.StatusNotFound {
		t.Fatalf("missing location: %d %s", w.Code, w.Body.String())
	}
}
