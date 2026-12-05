package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
)

func TestConfirmReturnClearsResponsibleUser(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	deptID := int64(4101)
	requesterID := int64(4102)
	operatorID := int64(4103)
	createLifecycleDeptAndUsers(t, db, deptID, "归还回归测试部",
		lifecycleUser(requesterID, "return_requester", model.RoleEmployee, deptID),
		lifecycleUser(operatorID, "return_operator", model.RoleAssetAdmin, deptID),
	)
	asset := model.ITAsset{ID: 4104, AssetNo: "IT-RETURN-REGRESSION-1", Category: model.CategoryPC, Name: "归还测试资产", Status: model.ITAssetStatusPendingReturn, ResponsibleUserID: &requesterID, ReturnRequestedByID: &requesterID}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(asset.ID, 10)}}
	c.Request = httptest.NewRequest(http.MethodPost, "/api/assets/4104/confirm-return", jsonReader(map[string]string{"location": "仓库A"}))
	c.Request.Header.Set("Content-Type", "application/json")
	setLifecycleUserContext(operatorID, model.RoleAssetAdmin)(c)
	NewAssetHandler().ConfirmReturn(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var got model.ITAsset
	if err := db.First(&got, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.ResponsibleUserID != nil {
		t.Fatalf("responsible_user_id=%v, want nil", got.ResponsibleUserID)
	}
}

func TestRequestReturnDisabledTemplateDoesNotPersistPendingStateOrFlow(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	deptID := int64(4111)
	userID := int64(4112)
	createLifecycleDeptAndUsers(t, db, deptID, "归还模板测试部", lifecycleUser(userID, "return_disabled", model.RoleEmployee, deptID))
	asset := model.ITAsset{ID: 4113, AssetNo: "IT-RETURN-REGRESSION-2", Category: model.CategoryPC, Name: "模板禁用测试资产", Status: model.ITAssetStatusInUse, ResponsibleUserID: &userID}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.WorkflowTemplate{}).Where("asset_type = ? AND business_type = ?", model.AssetTypeIT, model.BusinessTypeReturn).Update("enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	model.InvalidateWorkflowTemplateCache(model.AssetTypeIT, model.BusinessTypeReturn)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(asset.ID, 10)}}
	c.Request = httptest.NewRequest(http.MethodPost, "/api/assets/4113/request-return", jsonReader(map[string]string{"remark": "模板禁用"}))
	c.Request.Header.Set("Content-Type", "application/json")
	setLifecycleUserContext(userID, model.RoleEmployee)(c)
	NewAssetHandler().RequestReturn(c)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var got model.ITAsset
	if err := db.First(&got, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != model.ITAssetStatusInUse || got.ReturnRequestedByID != nil {
		t.Fatalf("asset mutated after disabled template: status=%s requester=%v", got.Status, got.ReturnRequestedByID)
	}
	var flowCount, workflowCount int64
	db.Model(&model.ITAssetFlow{}).Where("asset_id = ? AND flow_type = ?", asset.ID, model.ITFlowTypeReturn).Count(&flowCount)
	db.Model(&model.WorkflowInstance{}).Where("business_type = ? AND business_id = ?", model.BusinessTypeReturn, asset.ID).Count(&workflowCount)
	if flowCount != 0 || workflowCount != 0 {
		t.Fatalf("persisted return records: flows=%d workflows=%d", flowCount, workflowCount)
	}
}

func TestRequestReturnResponsePreloadsResponsibleUser(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	deptID := int64(4121)
	userID := int64(4122)
	createLifecycleDeptAndUsers(t, db, deptID, "归还响应测试部", lifecycleUser(userID, "return_response_user", model.RoleEmployee, deptID))
	asset := model.ITAsset{ID: 4123, AssetNo: "IT-RETURN-REGRESSION-3", Category: model.CategoryPC, Name: "响应关联测试资产", Status: model.ITAssetStatusInUse, ResponsibleUserID: &userID, ResponsibleDepartmentID: &deptID}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(asset.ID, 10)}}
	c.Request = httptest.NewRequest(http.MethodPost, "/api/assets/4123/request-return", jsonReader(map[string]string{"remark": "响应测试"}))
	c.Request.Header.Set("Content-Type", "application/json")
	setLifecycleUserContext(userID, model.RoleEmployee)(c)
	NewAssetHandler().RequestReturn(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response struct {
		Code int           `json:"code"`
		Data model.ITAsset `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Code != 0 || response.Data.ResponsibleUser == nil || response.Data.ResponsibleUser.ID != userID || response.Data.ResponsibleUser.Username != "return_response_user" {
		t.Fatalf("response body missing responsible user: %s", rec.Body.String())
	}
}

func jsonReader(value interface{}) *jsonReaderType {
	b, _ := json.Marshal(value)
	return &jsonReaderType{data: b}
}

type jsonReaderType struct{ data []byte }

func (r *jsonReaderType) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, nil
}
