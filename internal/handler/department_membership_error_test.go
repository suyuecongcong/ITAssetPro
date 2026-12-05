package handler

import (
	"net/http"
	"strings"
	"testing"

	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
)

func TestDepartmentMembershipFailureResponses(t *testing.T) {
	for _, operation := range []string{"create", "update", "clear", "delete"} {
		t.Run(operation, func(t *testing.T) {
			db, users := withUserHandlerTestDB(t)
			if err := db.AutoMigrate(&model.UserDepartmentAssignment{}); err != nil {
				t.Fatal(err)
			}
			department := model.Department{ID: 1, Name: "Membership failure"}
			if err := db.Create(&department).Error; err != nil {
				t.Fatal(err)
			}
			user := model.User{ID: 42, Username: "existing-membership", RealName: "Original", Role: model.RoleEmployee, Status: model.UserStatusActive}
			if err := db.Create(&user).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Create(&model.UserDepartmentAssignment{UserID: user.ID, DepartmentID: department.ID}).Error; err != nil {
				t.Fatal(err)
			}
			// Fail the actual membership write while allowing reads and profile writes.
			statement := "CREATE TRIGGER fail_membership BEFORE DELETE ON user_department_assignments BEGIN SELECT RAISE(FAIL, 'membership unavailable'); END"
			if operation == "create" {
				statement = "CREATE TRIGGER fail_membership BEFORE INSERT ON user_department_assignments BEGIN SELECT RAISE(FAIL, 'membership unavailable'); END"
			}
			if operation == "delete" {
				secondUser := model.User{ID: 43, Username: "later-membership", Role: model.RoleEmployee, Status: model.UserStatusActive}
				if err := db.Create(&secondUser).Error; err != nil {
					t.Fatal(err)
				}
				if err := db.Create(&model.UserDepartmentAssignment{UserID: secondUser.ID, DepartmentID: department.ID}).Error; err != nil {
					t.Fatal(err)
				}
				statement = "CREATE TRIGGER fail_membership BEFORE DELETE ON user_department_assignments WHEN OLD.user_id = 43 BEGIN SELECT RAISE(FAIL, 'membership unavailable'); END"
			}
			if err := db.Exec(statement).Error; err != nil {
				t.Fatal(err)
			}
			body := map[string]interface{}{"real_name": "Changed", "department_id": 1}
			if operation == "clear" {
				body["department_id"] = 0
			}
			if operation == "create" {
				body = map[string]interface{}{"username": "new-membership", "password": "Abcdefg1", "role": model.RoleEmployee, "department_id": 1}
			}
			response := doRequest(func(c *gin.Context) {
				c.Params = gin.Params{{Key: "id", Value: "42"}}
				switch operation {
				case "create":
					users.Create(c)
				case "delete":
					c.Params[0].Value = "1"
					(&DepartmentHandler{}).Delete(c)
				default:
					users.Update(c)
				}
			}, http.MethodPost, "/membership", body)
			if operation == "create" {
				if response.Code != http.StatusOK {
					t.Fatalf("committed account creation must remain successful, got %d: %s", response.Code, response.Body.String())
				}
				var created model.User
				if err := db.Where("username = ?", "new-membership").First(&created).Error; err != nil {
					t.Fatalf("account was not created: %v", err)
				}
				var memberships int64
				if err := db.Model(&model.UserDepartmentAssignment{}).Where("user_id = ?", created.ID).Count(&memberships).Error; err != nil {
					t.Fatal(err)
				}
				if memberships != 0 {
					t.Fatal("expected injected membership failure")
				}
				return
			}
			if operation == "delete" {
				if response.Code != http.StatusOK {
					t.Fatalf("best-effort department deletion must remain successful, got %d: %s", response.Code, response.Body.String())
				}
				var count int64
				if err := db.Model(&model.Department{}).Where("id = ?", department.ID).Count(&count).Error; err != nil {
					t.Fatal(err)
				}
				if count != 0 {
					t.Fatal("department was not deleted after best-effort membership cleanup")
				}
				var remaining []model.UserDepartmentAssignment
				if err := db.Find(&remaining).Error; err != nil {
					t.Fatal(err)
				}
				if len(remaining) != 1 || remaining[0].UserID != 43 {
					t.Fatalf("expected earlier removal to commit and injected failure to remain, got %+v", remaining)
				}
				return
			}
			if response.Code != http.StatusInternalServerError || !strings.Contains(response.Body.String(), "membership unavailable") {
				t.Fatalf("expected membership failure, got %d: %s", response.Code, response.Body.String())
			}
			if operation == "update" || operation == "clear" {
				var current model.User
				if err := db.First(&current, user.ID).Error; err != nil {
					t.Fatal(err)
				}
				if current.RealName != "Original" {
					t.Fatal("profile updated after membership failure")
				}
			}
		})
	}
}
