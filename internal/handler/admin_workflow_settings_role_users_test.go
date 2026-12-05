package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 本文件复用 admin_workflow_settings_test.go 已定义的
// withWorkflowRoleUsersTestDB / seedUser / seedRoleAssignment 等 helper。

// doRoleUsersRequest 构造 GET /admin/api/workflow-role-users 请求并返回 (rec, 解码后的 util.Response)
func doRoleUsersRequest(t *testing.T, roleParam string) (*httptest.ResponseRecorder, util.Response) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	h := &AdminHandler{}
	engine := gin.New()
	engine.GET("/admin/api/workflow-role-users", h.WorkflowRoleUsers)

	target := "/admin/api/workflow-role-users"
	if roleParam != "" {
		target += "?role=" + url.QueryEscape(roleParam)
	}
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	var resp util.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v, body=%s", err, rec.Body.String())
	}
	return rec, resp
}

// decodeRoleUsers 将 Response.Data 解码为 RoleUserDTO 切片
func decodeRoleUsers(t *testing.T, raw interface{}) []RoleUserDTO {
	t.Helper()
	if raw == nil {
		return nil
	}
	data, ok := raw.([]interface{})
	if !ok {
		t.Fatalf("data 应为 []interface{}，实际类型 %T", raw)
	}
	out := make([]RoleUserDTO, 0, len(data))
	for i, item := range data {
		m, ok := item.(map[string]interface{})
		if !ok {
			t.Fatalf("第 %d 项应为 map，实际类型 %T", i, item)
		}
		idF, _ := m["id"].(float64)
		realName, _ := m["real_name"].(string)
		username, _ := m["username"].(string)
		out = append(out, RoleUserDTO{ID: int64(idF), RealName: realName, Username: username})
	}
	return out
}

// seedMultiRoleUsers 写入 4 个用户 + 角色分配：
//
//	u1 张三 purchase(active)
//	u2 李四 it_engineer(active)
//	u3 王五 purchase(active)
//	u4 赵六 purchase(inactive)
func seedMultiRoleUsers(t *testing.T, db *gorm.DB) (u1, u2, u3, u4 model.User) {
	t.Helper()
	u1 = seedUser(t, db, "u1", "张三")
	if err := db.Model(&u1).Update("role", model.RolePurchase).Error; err != nil {
		t.Fatalf("update u1 role: %v", err)
	}
	u2 = seedUser(t, db, "u2", "李四")
	if err := db.Model(&u2).Update("role", model.RoleITEngineer).Error; err != nil {
		t.Fatalf("update u2 role: %v", err)
	}
	u3 = seedUser(t, db, "u3", "王五")
	if err := db.Model(&u3).Update("role", model.RolePurchase).Error; err != nil {
		t.Fatalf("update u3 role: %v", err)
	}
	u4 = seedUser(t, db, "u4", "赵六")
	if err := db.Model(&u4).Updates(map[string]interface{}{
		"role":   model.RolePurchase,
		"status": model.UserStatusInactive,
	}).Error; err != nil {
		t.Fatalf("update u4: %v", err)
	}

	seedRoleAssignment(t, db, u1.ID, model.RolePurchase)
	seedRoleAssignment(t, db, u2.ID, model.RoleITEngineer)
	seedRoleAssignment(t, db, u3.ID, model.RolePurchase)
	seedRoleAssignment(t, db, u4.ID, model.RolePurchase)

	return u1, u2, u3, u4
}

func TestWorkflowRoleUsers_PurchaseReturnsMembers(t *testing.T) {
	db := withWorkflowRoleUsersTestDB(t)
	u1, _, u3, _ := seedMultiRoleUsers(t, db)

	rec, resp := doRoleUsersRequest(t, model.RolePurchase)
	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d，body=%s", rec.Code, rec.Body.String())
	}
	if resp.Code != 0 {
		t.Fatalf("业务码期望 0，实际 %d，msg=%s", resp.Code, resp.Message)
	}

	members := decodeRoleUsers(t, resp.Data)
	if len(members) != 2 {
		t.Fatalf("purchase 应返回 2 个成员，实际 %d，列表=%+v", len(members), members)
	}

	gotIDs := map[int64]RoleUserDTO{}
	for _, m := range members {
		gotIDs[m.ID] = m
	}
	for _, expectID := range []int64{u1.ID, u3.ID} {
		m, ok := gotIDs[expectID]
		if !ok {
			t.Fatalf("应包含 id=%d，实际=%+v", expectID, members)
		}
		if m.Username == "" || m.RealName == "" {
			t.Fatalf("username/real_name 不应为空：%+v", m)
		}
	}

	names := map[string]bool{}
	for _, m := range members {
		names[m.RealName] = true
	}
	if !names["张三"] || !names["王五"] {
		t.Fatalf("应包含张三、王五，实际 %v", names)
	}
	if names["赵六"] {
		t.Fatalf("inactive 用户赵六不应出现，实际 %v", names)
	}
}

func TestWorkflowRoleUsers_ITEngineerReturnsMember(t *testing.T) {
	db := withWorkflowRoleUsersTestDB(t)
	_, u2, _, _ := seedMultiRoleUsers(t, db)

	rec, resp := doRoleUsersRequest(t, model.RoleITEngineer)
	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d，body=%s", rec.Code, rec.Body.String())
	}
	if resp.Code != 0 {
		t.Fatalf("业务码期望 0，实际 %d", resp.Code)
	}

	members := decodeRoleUsers(t, resp.Data)
	if len(members) != 1 {
		t.Fatalf("it_engineer 应仅返回 1 个成员，实际 %d", len(members))
	}
	if members[0].ID != u2.ID {
		t.Fatalf("期望 id=%d，实际 id=%d", u2.ID, members[0].ID)
	}
	if members[0].RealName != "李四" {
		t.Fatalf("期望 RealName=李四，实际 %q", members[0].RealName)
	}
	if members[0].Username != "u2" {
		t.Fatalf("期望 Username=u2，实际 %q", members[0].Username)
	}
}

func TestWorkflowRoleUsers_NonexistentRoleReturnsEmpty(t *testing.T) {
	withWorkflowRoleUsersTestDB(t)

	rec, resp := doRoleUsersRequest(t, "nonexistent_role")
	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d", rec.Code)
	}
	if resp.Code != 0 {
		t.Fatalf("业务码期望 0，实际 %d", resp.Code)
	}

	// 必须保证 JSON 编码为 `[]` 而不是 `null`
	if !strings.Contains(rec.Body.String(), `"data":[]`) {
		t.Fatalf("data 字段应为 []，实际 body=%s", rec.Body.String())
	}
	members := decodeRoleUsers(t, resp.Data)
	if len(members) != 0 {
		t.Fatalf("空角色应返回空切片，实际 %d 项", len(members))
	}
}

func TestWorkflowRoleUsers_DifferentRolesReturnDifferentMembers(t *testing.T) {
	db := withWorkflowRoleUsersTestDB(t)
	seedMultiRoleUsers(t, db)

	_, purchaseResp := doRoleUsersRequest(t, model.RolePurchase)
	_, itResp := doRoleUsersRequest(t, model.RoleITEngineer)

	purchase := decodeRoleUsers(t, purchaseResp.Data)
	its := decodeRoleUsers(t, itResp.Data)

	purchaseSet := map[int64]struct{}{}
	for _, m := range purchase {
		purchaseSet[m.ID] = struct{}{}
	}
	for _, m := range its {
		if _, exists := purchaseSet[m.ID]; exists {
			t.Fatalf("purchase 与 it_engineer 不应重叠，但 id=%d 同时出现", m.ID)
		}
	}
}

func TestWorkflowRoleUsers_MissingRoleParam(t *testing.T) {
	withWorkflowRoleUsersTestDB(t)

	rec, resp := doRoleUsersRequest(t, "")

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("缺 role 参数期望 400，实际 %d，body=%s", rec.Code, rec.Body.String())
	}
	if resp.Code != 400 {
		t.Fatalf("业务码期望 400，实际 %d", resp.Code)
	}
}

func TestWorkflowRoleUsers_EmptyRoleParam(t *testing.T) {
	withWorkflowRoleUsersTestDB(t)

	rec, resp := doRoleUsersRequest(t, "   ")

	// 空字符串 / 纯空白 trim 后为空 → BadRequest
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("role 空白期望 400，实际 %d，body=%s", rec.Code, rec.Body.String())
	}
	if resp.Code != 400 {
		t.Fatalf("业务码期望 400，实际 %d", resp.Code)
	}
}

func TestWorkflowRoleUsers_DoesNotLeakPasswordHash(t *testing.T) {
	db := withWorkflowRoleUsersTestDB(t)
	u1 := seedUser(t, db, "u1", "张三")
	// 即便 user 表里写了 password_hash，DTO 也不得泄露
	if err := db.Model(&u1).Updates(map[string]interface{}{
		"role":          model.RolePurchase,
		"password_hash": "secret-hash-value",
	}).Error; err != nil {
		t.Fatalf("set password hash: %v", err)
	}
	seedRoleAssignment(t, db, u1.ID, model.RolePurchase)

	rec, resp := doRoleUsersRequest(t, model.RolePurchase)
	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d", rec.Code)
	}
	if resp.Code != 0 {
		t.Fatalf("业务码期望 0，实际 %d", resp.Code)
	}

	body := rec.Body.String()
	if strings.Contains(strings.ToLower(body), "password_hash") {
		t.Fatalf("响应不应包含 password_hash 字段，body=%s", body)
	}
	if strings.Contains(body, "secret-hash-value") {
		t.Fatalf("响应不应泄露 password_hash 内容，body=%s", body)
	}
}

func TestWorkflowRoleUsers_TrimsWhitespace(t *testing.T) {
	db := withWorkflowRoleUsersTestDB(t)
	u1, _, u3, _ := seedMultiRoleUsers(t, db)

	rec, resp := doRoleUsersRequest(t, "  purchase  ")
	if rec.Code != http.StatusOK {
		t.Fatalf("期望 200，实际 %d，body=%s", rec.Code, rec.Body.String())
	}
	if resp.Code != 0 {
		t.Fatalf("业务码期望 0，实际 %d", resp.Code)
	}

	members := decodeRoleUsers(t, resp.Data)
	if len(members) != 2 {
		t.Fatalf("trim 后应返回 2 个 purchase 成员，实际 %d, %+v", len(members), members)
	}
	for _, m := range members {
		if m.RealName != "张三" && m.RealName != "王五" {
			t.Fatalf("trim 后成员名应仅含张三/王五，实际 %+v", members)
		}
		if m.ID != u1.ID && m.ID != u3.ID {
			t.Fatalf("trim 后 ID 应仅含 u1/u3 的 ID，实际 %+v", members)
		}
	}
}
