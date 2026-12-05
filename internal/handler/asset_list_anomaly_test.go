package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func withAssetListAnomalyTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	previousDB := model.DB
	dbName := filepath.Join(t.TempDir(), "asset-list-anomaly.db")
	db, err := gorm.Open(sqlite.Open(dbName), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		model.InvalidateDepartmentPathCache()
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		model.DB = previousDB
	})
	if err := db.AutoMigrate(
		&model.User{},
		&model.Department{},
		&model.UserDepartmentAssignment{},
		&model.DepartmentRoleAssignment{},
		&model.DepartmentITEngineerAssignment{},
		&model.ITAsset{},
		&model.AppSetting{},
		&model.AssetCategory{},
	); err != nil {
		t.Fatalf("migrate tables: %v", err)
	}
	model.DB = db
	model.InvalidateDepartmentPathCache()
	return db
}

func performAssetListRequest(t *testing.T, userID int64, role string, path string) (*httptest.ResponseRecorder, struct {
	Code    int    `json:"code"`
	Total   int64  `json:"total"`
	Message string `json:"message"`
	Data    []struct {
		AssetNo       string   `json:"asset_no"`
		HasAnomaly    bool     `json:"has_anomaly,omitempty"`
		AnomalyFlags  []string `json:"anomaly_flags,omitempty"`
		AnomalyLabels []string `json:"anomaly_labels,omitempty"`
	} `json:"data"`
}) {
	t.Helper()
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Set("user_id", userID)
	c.Set("role", role)
	c.Set("roles", []string{role})
	c.Request = httptest.NewRequest(http.MethodGet, path, nil)

	h := &AssetHandler{}
	h.List(c)

	var response struct {
		Code    int    `json:"code"`
		Total   int64  `json:"total"`
		Message string `json:"message"`
		Data    []struct {
			AssetNo       string   `json:"asset_no"`
			HasAnomaly    bool     `json:"has_anomaly,omitempty"`
			AnomalyFlags  []string `json:"anomaly_flags,omitempty"`
			AnomalyLabels []string `json:"anomaly_labels,omitempty"`
		} `json:"data"`
	}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatalf("unmarshal response: %v, body=%s", err, rec.Body.String())
		}
	}
	return rec, response
}

func TestAssetList_AnomalyOnlyRequiresPrivilegedRole(t *testing.T) {
	db := withAssetListAnomalyTestDB(t)

	dept := model.Department{Name: "研发部", Code: "RD"}
	if err := db.Create(&dept).Error; err != nil {
		t.Fatalf("create department: %v", err)
	}
	user := model.User{Username: "u-employee", PasswordHash: "x", RealName: "普通员工", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &dept.ID}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	asset := model.ITAsset{
		AssetNo:                 "TY-MON-403400270009",
		Name:                    "显示器",
		Category:                model.CategoryMON,
		Status:                  model.ITAssetStatusInUse,
		ResponsibleUserID:       &user.ID,
		ResponsibleDepartmentID: &dept.ID,
		Location:                "武汉",
	}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create asset: %v", err)
	}

	rec, response := performAssetListRequest(t, user.ID, model.RoleEmployee, "/api/assets?anomaly_only=1")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d body=%s", rec.Code, rec.Body.String())
	}
	if response.Message != "无权限查看异常资产" {
		t.Fatalf("expected forbidden anomaly message, got %q", response.Message)
	}
}

func TestAssetList_IncludesAnomaliesForPrivilegedRoles(t *testing.T) {
	db := withAssetListAnomalyTestDB(t)

	wuhanDept := model.Department{Name: "武汉研发", Code: "WH"}
	westDept := model.Department{Name: "西部区域", Code: "WEST"}
	if err := db.Create(&wuhanDept).Error; err != nil {
		t.Fatalf("create wuhan dept: %v", err)
	}
	if err := db.Create(&westDept).Error; err != nil {
		t.Fatalf("create west dept: %v", err)
	}
	if err := model.SavePersonnelRegions([]model.PersonnelRegion{
		{Name: "武汉", CodePrefix: "0027", DepartmentID: westDept.ID},
	}); err != nil {
		t.Fatalf("save regions: %v", err)
	}

	admin := model.User{Username: "u-admin", PasswordHash: "x", RealName: "管理员", Role: model.RoleAdmin, Status: model.UserStatusActive}
	inactiveUser := model.User{Username: "u-inactive", PasswordHash: "x", RealName: "离职同事", Role: model.RoleEmployee, Status: model.UserStatusInactive, DepartmentID: &wuhanDept.ID}
	activeUser := model.User{Username: "u-active", PasswordHash: "x", RealName: "在职同事", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &wuhanDept.ID}
	for _, user := range []*model.User{&admin, &inactiveUser, &activeUser} {
		if err := db.Create(user).Error; err != nil {
			t.Fatalf("create user %s: %v", user.Username, err)
		}
	}

	anomalyAsset := model.ITAsset{
		AssetNo:                 "TY-MON-403400270009",
		Name:                    "异常显示器",
		Category:                model.CategoryMON,
		SN:                      "SN-ANOMALY-001",
		Status:                  model.ITAssetStatusInUse,
		ResponsibleUserID:       &inactiveUser.ID,
		ResponsibleDepartmentID: &wuhanDept.ID,
		Location:                "武汉",
	}
	normalAsset := model.ITAsset{
		AssetNo:                 "TY-MON-403400270010",
		Name:                    "正常显示器",
		Category:                model.CategoryMON,
		SN:                      "SN-NORMAL-001",
		Status:                  model.ITAssetStatusInUse,
		ResponsibleUserID:       &activeUser.ID,
		ResponsibleDepartmentID: &westDept.ID,
		Location:                "西安",
	}
	for _, asset := range []*model.ITAsset{&anomalyAsset, &normalAsset} {
		if err := db.Create(asset).Error; err != nil {
			t.Fatalf("create asset %s: %v", asset.AssetNo, err)
		}
	}

	rec, response := performAssetListRequest(t, admin.ID, model.RoleAdmin, "/api/assets?anomaly_only=1")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	if response.Code != 0 {
		t.Fatalf("expected response code 0, got %d", response.Code)
	}
	if response.Total != 1 {
		t.Fatalf("expected filtered total 1, got %d", response.Total)
	}
	if len(response.Data) != 1 {
		t.Fatalf("expected one anomaly asset, got %#v", response.Data)
	}
	got := response.Data[0]
	if got.AssetNo != anomalyAsset.AssetNo {
		t.Fatalf("expected asset %s, got %s", anomalyAsset.AssetNo, got.AssetNo)
	}
	if !got.HasAnomaly {
		t.Fatalf("expected has_anomaly=true, got %#v", got)
	}
	if len(got.AnomalyFlags) != 2 {
		t.Fatalf("expected two anomaly flags, got %#v", got.AnomalyFlags)
	}
	if !strings.Contains(strings.Join(got.AnomalyFlags, ","), "responsible_user_inactive") {
		t.Fatalf("expected responsible_user_inactive flag, got %#v", got.AnomalyFlags)
	}
	if !strings.Contains(strings.Join(got.AnomalyFlags, ","), "region_department_mismatch") {
		t.Fatalf("expected region_department_mismatch flag, got %#v", got.AnomalyFlags)
	}
}

func TestAssetList_HidesAnomaliesForUnprivilegedRoles(t *testing.T) {
	db := withAssetListAnomalyTestDB(t)

	localDept := model.Department{Name: "武汉研发", Code: "WH"}
	regionDept := model.Department{Name: "西部区域", Code: "WEST"}
	if err := db.Create(&localDept).Error; err != nil {
		t.Fatalf("create local dept: %v", err)
	}
	if err := db.Create(&regionDept).Error; err != nil {
		t.Fatalf("create region dept: %v", err)
	}
	if err := model.SavePersonnelRegions([]model.PersonnelRegion{
		{Name: "武汉", CodePrefix: "0027", DepartmentID: regionDept.ID},
	}); err != nil {
		t.Fatalf("save regions: %v", err)
	}

	user := model.User{Username: "u-finance", PasswordHash: "x", RealName: "财务", Role: model.RoleFinance, Status: model.UserStatusActive, DepartmentID: &localDept.ID}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	asset := model.ITAsset{
		AssetNo:                 "TY-MON-403400270099",
		Name:                    "隐式异常显示器",
		Category:                model.CategoryMON,
		SN:                      "SN-HIDDEN-001",
		Status:                  model.ITAssetStatusInUse,
		ResponsibleUserID:       &user.ID,
		ResponsibleDepartmentID: &localDept.ID,
		Location:                "武汉",
	}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create asset: %v", err)
	}

	rec, response := performAssetListRequest(t, user.ID, model.RoleFinance, "/api/assets")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	if len(response.Data) != 1 {
		t.Fatalf("expected one visible asset, got %#v", response.Data)
	}
	got := response.Data[0]
	if got.AssetNo != asset.AssetNo {
		t.Fatalf("expected asset %s, got %s", asset.AssetNo, got.AssetNo)
	}
	if got.HasAnomaly || len(got.AnomalyFlags) > 0 || len(got.AnomalyLabels) > 0 {
		t.Fatalf("expected anomaly fields hidden for unprivileged role, got %#v", got)
	}
}

func TestAssetList_DepartureAnomaliesPaginateAfterFiltering(t *testing.T) {
	db := withAssetListAnomalyTestDB(t)
	now := time.Now()
	admin := model.User{Username: "departure-admin", Status: model.UserStatusActive, Role: model.RoleAdmin}
	departed := model.User{Username: "departure-owner", Status: model.UserStatusActive, WeComDepartedAt: &now}
	if err := db.Create(&admin).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&departed).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 52; i++ {
		asset := model.ITAsset{AssetNo: fmt.Sprintf("DEPARTED-%03d", i), SN: fmt.Sprintf("DEPARTED-SN-%03d", i), Category: model.CategoryNB, Status: model.ITAssetStatusInUse, ResponsibleUserID: &departed.ID}
		if err := db.Create(&asset).Error; err != nil {
			t.Fatal(err)
		}
	}
	for page, wantLen := range map[int]int{1: 50, 2: 2, 3: 0} {
		rec, response := performAssetListRequest(t, admin.ID, model.RoleAdmin, fmt.Sprintf("/api/assets?anomaly_only=1&page=%d&page_size=50", page))
		if rec.Code != 200 || response.Total != 52 || len(response.Data) != wantLen {
			t.Fatalf("page %d: status=%d total=%d rows=%d", page, rec.Code, response.Total, len(response.Data))
		}
		for _, asset := range response.Data {
			if !asset.HasAnomaly || !slices.Contains(asset.AnomalyFlags, "responsible_user_departed") || !slices.Contains(asset.AnomalyLabels, "责任人已离职 · 设备待交接") {
				t.Fatalf("missing departure warning: %#v", asset)
			}
		}
	}
}

func TestAssetDetail_DepartureWarningVisibilityAndResolution(t *testing.T) {
	db := withAssetListAnomalyTestDB(t)
	now := time.Now()
	admin := model.User{Username: "detail-admin", RealName: "管理员", Status: model.UserStatusActive, Role: model.RoleAdmin}
	owner := model.User{Username: "detail-owner", RealName: "离职同事", Status: model.UserStatusActive, WeComDepartedAt: &now}
	for _, user := range []*model.User{&admin, &owner} {
		if err := db.Create(user).Error; err != nil {
			t.Fatal(err)
		}
	}
	asset := model.ITAsset{AssetNo: "DEPARTURE-DETAIL", Name: "笔记本", Status: model.ITAssetStatusInUse, ResponsibleUserID: &owner.ID}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.AppSetting{Key: "server.base_url", Value: "http://localhost:8888"}).Error; err != nil {
		t.Fatal(err)
	}
	// Include related tables queried by the actual detail handler.
	if err := db.AutoMigrate(&model.ITAssetFlow{}, &model.ITRepairOrder{}, &model.WorkflowInstance{}, &model.OperationLog{}); err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	engine.SetHTMLTemplate(testHTMLTemplate(t))
	engine.GET("/assets/:id", func(c *gin.Context) {
		c.Set("user_id", admin.ID)
		role := c.Query("role")
		if role == "" {
			role = model.RoleAdmin
		}
		c.Set("role", role)
		c.Set("roles", []string{role})
		NewAssetHandler().DetailPage(c)
	})
	render := func(role string) string {
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, httptest.NewRequest("GET", "/assets/"+asset.AssetNo+"?role="+role, nil))
		if rec.Code != 200 {
			t.Fatalf("detail status=%d: %s", rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	body := render(model.RoleAdmin)
	if !strings.Contains(body, "责任人已离职 · 设备待交接") || !strings.Contains(body, "离职同事") || !strings.Contains(body, "重新分配") {
		t.Fatal("detail missing actionable departure warning")
	}
	if strings.Contains(render(model.RoleFinance), "责任人已离职 · 设备待交接") {
		t.Fatal("departure warning leaked to unprivileged role")
	}
	if err := db.Model(&asset).Updates(map[string]interface{}{"responsible_user_id": nil, "status": model.ITAssetStatusIdle}).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(render(model.RoleAdmin), "责任人已离职 · 设备待交接") {
		t.Fatal("returned asset retains departure warning")
	}
}
