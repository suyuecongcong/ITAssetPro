package router

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func newAIChatProtocolRouter(t *testing.T) (*gin.Engine, string, string) {
	t.Helper()
	previousDB := model.DB
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "chat-action-rate-limit.db")), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatal(err)
	}
	if migrateErr := db.AutoMigrate(
		&model.AppSetting{}, &model.Department{}, &model.User{}, &model.SessionToken{},
		&model.DepartmentRoleAssignment{}, &model.DepartmentITEngineerAssignment{},
		&model.ITAsset{}, &model.AIActionProposal{},
	); migrateErr != nil {
		t.Fatalf("migrate live router rate-limit fixture: %v", migrateErr)
	}
	model.DB = db
	t.Cleanup(func() {
		model.DB = previousDB
		if sqlDB, sqlErr := db.DB(); sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
	user := model.User{ID: 9701, Username: "chat-action-rate-user", Role: model.RoleEmployee, Status: model.UserStatusActive}
	if createErr := db.Create(&user).Error; createErr != nil {
		t.Fatal(createErr)
	}
	util.InitJWT("chat-action-rate-limit-test-secret")
	token, err := util.GenerateToken(user.ID, user.Username, user.Role, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.SessionToken{Token: token, UserID: user.ID, ExpiresAt: time.Now().Add(time.Hour)}).Error; err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(middleware.CSRF())
	SetupRouter(engine)
	return engine, token, "chat-protocol-csrf-token"
}

func TestChatActionRoutesUseTypedRateLimitProtocol(t *testing.T) {
	tests := []struct {
		name        string
		action      string
		sessionID   string
		wantSession string
	}{
		{"normal/confirm sixth request is typed", "confirm", "9801", "9801"},
		{"normal/cancel sixth request is typed", "cancel", "9802", "9802"},
		{"boundary/confirm preserves maximum int64 session", "confirm", "9223372036854775807", "9223372036854775807"},
		{"boundary/cancel trims session whitespace", "cancel", " 9804 ", "9804"},
		{"boundary/non numeric session is omitted", "confirm", "not-a-session", ""},
		{"error/missing session is omitted", "cancel", "", ""},
		{"error/zero session is omitted", "confirm", "0", ""},
		{"error/negative session is omitted", "cancel", "-9808", ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			engine, token, csrfToken := newAIChatProtocolRouter(t)
			for attempt := 1; attempt <= 6; attempt++ {
				recorder := httptest.NewRecorder()
				request := httptest.NewRequest(http.MethodPost, "/api/chat/actions/missing-proposal/"+tc.action, nil)
				request.RemoteAddr = "198.51.100.77:43210"
				request.Header.Set("Authorization", "Bearer "+token)
				request.Header.Set("X-Chat-Session-ID", tc.sessionID)
				request.Header.Set("X-CSRF-Token", csrfToken)
				request.AddCookie(&http.Cookie{Name: "csrf_token", Value: csrfToken})
				engine.ServeHTTP(recorder, request)
				if attempt <= 5 && recorder.Code == http.StatusTooManyRequests {
					t.Fatalf("%s attempt %d was limited before threshold: body=%s", tc.action, attempt, recorder.Body.String())
				}
				if attempt == 6 {
					var response service.ChatResponse
					if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
						t.Fatalf("decode typed rate limit response: %v body=%s", err, recorder.Body.String())
					}
					if recorder.Code != http.StatusTooManyRequests || response.Type != service.ChatResponseTypeError || response.Error == nil || response.Error.Code != service.AIErrorCodeRateLimited || response.Error.Message != "操作过于频繁，请稍后再试。" || response.SessionID != tc.wantSession {
						t.Fatalf("%s sixth response status=%d response=%#v body=%s", tc.action, recorder.Code, response, recorder.Body.String())
					}
				}
			}
		})
	}
}

func TestOrdinaryRateLimitedRouteKeepsLegacyResponseContract(t *testing.T) {
	engine, _, _ := newAIChatProtocolRouter(t)
	for attempt := 1; attempt <= 6; attempt++ {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, "/asset-receive/ROUTER-RATE/EVENT-RATE/confirm", strings.NewReader(""))
		request.RemoteAddr = "198.51.100.88:43210"
		engine.ServeHTTP(recorder, request)
		if attempt == 6 && (recorder.Code != http.StatusTooManyRequests || recorder.Body.String() != `{"code":429,"message":"请求过于频繁，请稍后再试"}`) {
			t.Fatalf("ordinary route status=%d body=%s", recorder.Code, recorder.Body.String())
		}
	}
}
