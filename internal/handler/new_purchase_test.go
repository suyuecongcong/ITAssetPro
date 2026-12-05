package handler

import (
	"bytes"
	"encoding/json"
	"html/template"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ITAssetPro/internal/model"
	"ITAssetPro/web"

	"github.com/gin-gonic/gin"
)

func purchaseRequest(t *testing.T, fn gin.HandlerFunc, user int64, role, method, body string) *httptest.ResponseRecorder {
	t.Helper()
	c, w := newAuthenticatedContext(user, role)
	c.Request = httptest.NewRequest(method, "/", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	fn(c)
	return w
}

func TestNewPurchaseSubmissionWithoutAsset(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	dept := model.Department{ID: 9101, Name: "新购部门", Code: "NP"}
	if err := db.Create(&dept).Error; err != nil {
		t.Fatal(err)
	}
	user := model.User{ID: 9102, Username: "buyer", Role: model.RoleEmployee, DepartmentID: &dept.ID}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if err := model.EnsureWorkflowTemplateDefaults(); err != nil {
		t.Fatal(err)
	}
	w := purchaseRequest(t, NewNewPurchaseHandler().Create, user.ID, model.RoleEmployee, "POST", `{"description":"采购笔记本","attachment_ids":["9103"]}`)
	if w.Code == http.StatusOK {
		t.Fatal("must reject nonexistent attachment")
	}
	file := model.NewPurchaseAttachment{ID: 9103, OwnerID: user.ID, Name: "申请.docx", Data: []byte("completed application")}
	if err := db.Create(&file).Error; err != nil {
		t.Fatal(err)
	}
	w = purchaseRequest(t, NewNewPurchaseHandler().Create, user.ID, model.RoleEmployee, "POST", `{"description":"采购笔记本","attachment_ids":["9103"]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("create: %d %s", w.Code, w.Body.String())
	}
	var wf model.WorkflowInstance
	if err := db.Where("business_type = ?", "new_purchase").First(&wf).Error; err != nil {
		t.Fatal(err)
	}
	if wf.BusinessID != 0 || wf.CurrentStep != 2 || wf.CurrentRole != model.RoleITEngineer || wf.Status != model.WorkflowStatusPending {
		t.Fatalf("unexpected workflow: %#v", wf)
	}
	if canHandleWorkflowStep(&wf, model.RoleAssetAdmin) {
		t.Fatal("asset admin cannot confirm new purchase")
	}
	if !canHandleWorkflowStep(&wf, model.RoleITEngineer) {
		t.Fatal("IT engineer must confirm")
	}
	if err := db.First(&file, file.ID).Error; err != nil || file.WorkflowID != wf.ID {
		t.Fatalf("attachment association: %v %#v", err, file)
	}
	c, out := newAuthenticatedContext(9999, model.RoleEmployee)
	c.Params = gin.Params{{Key: "id", Value: "9103"}}
	c.Request = httptest.NewRequest("GET", "/", nil)
	NewNewPurchaseHandler().Download(c)
	if out.Code != http.StatusForbidden {
		t.Fatalf("outsider download: %d", out.Code)
	}
	c, out = newAuthenticatedContext(user.ID, model.RoleEmployee)
	c.Params = gin.Params{{Key: "id", Value: "9103"}}
	c.Request = httptest.NewRequest("GET", "/", nil)
	NewNewPurchaseHandler().Download(c)
	if out.Code != 200 || out.Body.String() != "completed application" {
		t.Fatal("applicant download failed")
	}
	w = purchaseRequest(t, NewNewPurchaseHandler().Create, user.ID, model.RoleEmployee, "POST", `{"description":"重复使用附件","attachment_ids":["9103"]}`)
	if w.Code == http.StatusOK {
		t.Fatal("must reject already submitted attachment")
	}
}

func TestNewPurchaseTemplateUploadPermissions(t *testing.T) {
	withAssetLifecycleTestDB(t)
	for _, role := range []string{model.RoleEmployee, model.RoleAdmin, model.RoleITEngineer} {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		f, _ := mw.CreateFormFile("file", "新购模板.xlsx")
		f.Write([]byte("template data"))
		mw.WriteField("kind", "template")
		mw.Close()
		c, w := newAuthenticatedContext(9201, role)
		c.Request = httptest.NewRequest("POST", "/", &body)
		c.Request.Header.Set("Content-Type", mw.FormDataContentType())
		NewNewPurchaseHandler().Upload(c)
		if role == model.RoleEmployee {
			if w.Code != 403 {
				t.Fatalf("employee upload: %d", w.Code)
			}
			continue
		}
		if w.Code != 200 {
			t.Fatalf("%s upload: %d %s", role, w.Code, w.Body.String())
		}
	}
	w := purchaseRequest(t, NewNewPurchaseHandler().Templates, 9202, model.RoleEmployee, "GET", "")
	var response struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || len(response.Data) != 2 {
		t.Fatalf("templates: %v %s", err, w.Body.String())
	}
	for _, file := range response.Data {
		if _, ok := file["data"]; ok {
			t.Fatal("list must not include file bytes")
		}
	}
}

func TestNewPurchasePageRendersAttachmentsAndConfirmation(t *testing.T) {
	tmpl, err := template.New("purchase-page-stubs").Parse(`{{define "_nav"}}{{end}}{{define "_scripts"}}{{end}}`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tmpl.ParseFS(web.FS, "templates/workflow/workflow_new_purchase.html"); err != nil {
		t.Fatal(err)
	}
	wf := model.WorkflowInstance{ID: "WF-PURCHASE", Status: model.WorkflowStatusPending, FormData: model.FormData{"description": "采购笔记本<script>alert(1)</script>"}, Initiator: &model.User{RealName: "申请用户"}}
	for _, canConfirm := range []bool{true, false} {
		var out bytes.Buffer
		err := tmpl.ExecuteTemplate(&out, "workflow_new_purchase.html", map[string]any{"workflow": &wf, "attachments": []model.NewPurchaseAttachment{{ID: 1234, Name: "填写完成.xlsx"}}, "can_confirm": canConfirm})
		if err != nil {
			t.Fatal(err)
		}
		page := out.String()
		for _, expected := range []string{"新购申请", "申请用户", "填写完成.xlsx", "/api/new-purchases/attachments/1234", "&lt;script&gt;"} {
			if !strings.Contains(page, expected) {
				t.Fatalf("missing %s", expected)
			}
		}
		if strings.Contains(page, `id="newPurchaseApprove"`) != canConfirm {
			t.Fatal("confirmation form visibility must follow authorization")
		}
	}
}
