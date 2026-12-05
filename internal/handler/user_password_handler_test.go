package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// Regression tests: password complexity must be enforced wherever a new
// password is set: User Create, User ResetPassword, Admin bulk reset.
//
// The password validation function already had tests
// (password_validation_test.go). These tests prove the *handlers* invoke it
// before bcrypt-hashing the password.

func withUserHandlerTestDB(t *testing.T) (*gorm.DB, *UserHandler) {
	t.Helper()
	previousDB := model.DB
	dbPath := filepath.Join(t.TempDir(), "user-create.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&model.User{}, &model.Department{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	model.DB = db
	t.Cleanup(func() {
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		model.DB = previousDB
	})
	return db, &UserHandler{}
}

func doRequest(handler gin.HandlerFunc, method, url string, body interface{}) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	var req *http.Request
	if body != nil {
		raw, _ := json.Marshal(body)
		req = httptest.NewRequest(method, url, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
	} else {
		req = httptest.NewRequest(method, url, nil)
	}
	c.Request = req
	handler(c)
	return w
}

func TestUserCreate_RejectsWeakPassword(t *testing.T) {
	withUserHandlerTestDB(t)

	cases := []struct {
		name string
		pwd  string
	}{
		{"too short", "Ab1"},
		{"no upper", "abcdefg1"},
		{"no lower", "ABCDEFG1"},
		{"no digit", "Abcdefgh"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := doRequest(func(c *gin.Context) {
				// Mock middleware: simulate admin caller
				c.Set("user_id", int64(100))
				c.Set("username", "admin")
				c.Set("role", model.RoleAdmin)
				c.Set("roles", []string{model.RoleAdmin})
				(&UserHandler{}).Create(c)
			}, "POST", "/api/users", map[string]string{
				"username":  "newuser_" + strings.ReplaceAll(tc.name, " ", "_"),
				"password":  tc.pwd,
				"real_name": "Test User",
				"role":      model.RoleEmployee,
			})

			if w.Code != http.StatusBadRequest {
				t.Fatalf("expected 400 for weak password %q, got %d (body: %s)", tc.pwd, w.Code, w.Body.String())
			}
			body := w.Body.String()
			if !strings.Contains(body, "密码") && !strings.Contains(body, "password") {
				t.Fatalf("expected password-related error message, got: %s", body)
			}
		})
	}
}

func TestUserCreate_AcceptsStrongPassword(t *testing.T) {
	withUserHandlerTestDB(t)

	w := doRequest(func(c *gin.Context) {
		c.Set("user_id", int64(100))
		c.Set("username", "admin")
		c.Set("role", model.RoleAdmin)
		c.Set("roles", []string{model.RoleAdmin})
		(&UserHandler{}).Create(c)
	}, "POST", "/api/users", map[string]string{
		"username":  "gooduser",
		"password":  "Abcdefg1",
		"real_name": "Test User",
		"role":      model.RoleEmployee,
	})

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d (body: %s)", w.Code, w.Body.String())
	}

	// Verify password is bcrypt-hashed (not stored as plaintext)
	var user model.User
	if err := model.DB.Where("username = ?", "gooduser").First(&user).Error; err != nil {
		t.Fatalf("user not created: %v", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte("Abcdefg1")); err != nil {
		t.Fatalf("password not hashed correctly: %v", err)
	}
}

func TestUserResetPassword_RejectsWeakPassword(t *testing.T) {
	db, _ := withUserHandlerTestDB(t)

	// seed a user
	if err := db.Create(&model.User{ID: 1, Username: "alice", PasswordHash: "x", RealName: "Alice", Role: model.RoleEmployee, Status: model.UserStatusActive}).Error; err != nil {
		t.Fatalf("seed: %v", err)
	}

	w := doRequest(func(c *gin.Context) {
		c.Params = gin.Params{{Key: "id", Value: "1"}}
		c.Set("user_id", int64(100))
		c.Set("username", "admin")
		c.Set("role", model.RoleAdmin)
		c.Set("roles", []string{model.RoleAdmin})
		(&UserHandler{}).ResetPassword(c)
	}, "POST", "/api/users/1/reset-password", map[string]string{
		"password": "weak",
	})

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for weak reset password, got %d (body: %s)", w.Code, w.Body.String())
	}
}

// Make sure middleware is loaded (it is in another test file) - sanity.
func TestMiddlewarePackageReferenced(t *testing.T) {
	_ = middleware.LoginRateLimiter
	if middleware.LoginRateLimiter == nil {
		t.Fatal("middleware.LoginRateLimiter not wired")
	}
}
