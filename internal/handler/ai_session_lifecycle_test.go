package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"ITAssetPro/config"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func openAISessionLifecycleTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "ai-session-lifecycle.db")), &gorm.Config{
		DisableForeignKeyConstraintWhenMigrating: true,
		Logger:                                   logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("open SQLite database: %v", err)
	}
	if err := db.AutoMigrate(
		&model.User{},
		&model.OperationLog{},
		&model.SessionToken{},
		&model.ChatSession{},
		&model.ChatHistory{},
		&model.ChatSessionMemory{},
		&model.AIActionProposal{},
		&model.AppSetting{},
		&model.Department{},
		&model.DepartmentRoleAssignment{},
		&model.DepartmentITEngineerAssignment{},
		&model.ToolDefinition{},
		&model.AIToolVersion{},
	); err != nil {
		t.Fatalf("migrate lifecycle fixtures: %v", err)
	}
	previousDB := model.DB
	previousConfig := config.AppConfig
	model.DB = db
	config.AppConfig = &config.Config{Server: config.ServerConfig{Mode: "test"}}
	t.Cleanup(func() {
		model.DB = previousDB
		config.AppConfig = previousConfig
		if sqlDB, sqlErr := db.DB(); sqlErr == nil {
			_ = sqlDB.Close()
		}
	})
	return db
}

func createLifecycleProposal(t *testing.T, db *gorm.DB, id string, userID, sessionID int64) {
	t.Helper()
	proposal := model.NewAIActionProposal(model.AIActionProposal{
		ID:               id,
		SessionID:        fmt.Sprintf("%d", sessionID),
		UserID:           userID,
		ToolVersionID:    1,
		Action:           "asset.assign",
		ResourceType:     "asset",
		ResourceID:       "501",
		NormalizedParams: `{"asset_id":"501","target_user_id":"11"}`,
		Summary:          `{"asset":"IT-00501"}`,
		ParamsHash:       "hash-" + id,
		ResourceVersion:  "v1",
	})
	if err := db.Create(&proposal).Error; err != nil {
		t.Fatalf("create proposal %s: %v", id, err)
	}
}

func seedLifecycleSession(t *testing.T, db *gorm.DB, userID, sessionID int64, proposalID string) {
	t.Helper()
	if err := db.Create(&model.ChatSession{ID: sessionID, UserID: userID, Title: "session"}).Error; err != nil {
		t.Fatalf("create session %d: %v", sessionID, err)
	}
	if err := db.Create(&model.ChatHistory{UserID: userID, SessionID: sessionID, Question: "q", Answer: "a"}).Error; err != nil {
		t.Fatalf("create history %d: %v", sessionID, err)
	}
	if err := db.Create(&model.ChatSessionMemory{
		SessionID: sessionString(sessionID), UserID: userID, Summary: "summary", SelectedEntities: `{}`, PendingProposalID: proposalID, MemoryVersion: 1,
	}).Error; err != nil {
		t.Fatalf("create memory %d: %v", sessionID, err)
	}
	createLifecycleProposal(t, db, proposalID, userID, sessionID)
}

func sessionString(sessionID int64) string { return fmt.Sprintf("%d", sessionID) }

func proposalStatus(t *testing.T, db *gorm.DB, id string) string {
	t.Helper()
	var proposal model.AIActionProposal
	if err := db.First(&proposal, "id = ?", id).Error; err != nil {
		t.Fatalf("load proposal %s: %v", id, err)
	}
	return proposal.Status
}

func countLifecycleRows(t *testing.T, db *gorm.DB, value any, query string, args ...any) int64 {
	t.Helper()
	var count int64
	if err := db.Model(value).Where(query, args...).Count(&count).Error; err != nil {
		t.Fatalf("count %T: %v", value, err)
	}
	return count
}

func TestLogoutInvalidatesUserProposalsButRetainsChatMemoryAndHistory(t *testing.T) {
	db := openAISessionLifecycleTestDB(t)
	user := model.User{ID: 31, Username: "logout-user", Role: model.RoleEmployee, Status: model.UserStatusActive}
	other := model.User{ID: 32, Username: "other-user", Role: model.RoleEmployee, Status: model.UserStatusActive}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create logout user: %v", err)
	}
	if err := db.Create(&other).Error; err != nil {
		t.Fatalf("create other user: %v", err)
	}
	seedLifecycleSession(t, db, user.ID, 301, "proposal-301")
	seedLifecycleSession(t, db, user.ID, 302, "proposal-302")
	seedLifecycleSession(t, db, other.ID, 303, "proposal-303")
	if err := db.Create(&model.SessionToken{Token: "logout-token", UserID: user.ID, ExpiresAt: time.Now().Add(time.Hour)}).Error; err != nil {
		t.Fatalf("create session token: %v", err)
	}

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/logout", nil)
	c.Request.AddCookie(&http.Cookie{Name: "token", Value: "logout-token"})
	c.Set("user_id", user.ID)
	c.Set("role", model.RoleEmployee)
	NewAuthHandler().Logout(c)

	if proposalStatus(t, db, "proposal-301") != model.AIActionProposalInvalidated || proposalStatus(t, db, "proposal-302") != model.AIActionProposalInvalidated {
		t.Fatal("logout did not invalidate every pending proposal for the authenticated user")
	}
	if proposalStatus(t, db, "proposal-303") != model.AIActionProposalPendingConfirmation {
		t.Fatal("logout invalidated another user's proposal")
	}
	if countLifecycleRows(t, db, &model.ChatSessionMemory{}, "user_id = ?", user.ID) != 2 || countLifecycleRows(t, db, &model.ChatHistory{}, "user_id = ?", user.ID) != 2 {
		t.Fatal("logout erased persisted chat memory or history")
	}
	var retainedMemories []model.ChatSessionMemory
	if err := db.Where("user_id = ?", user.ID).Order("session_id").Find(&retainedMemories).Error; err != nil {
		t.Fatalf("load retained memories: %v", err)
	}
	for _, memory := range retainedMemories {
		if memory.Summary != "summary" || memory.SelectedEntities != `{}` || memory.PendingProposalID != "" || memory.MemoryVersion != 2 {
			t.Fatalf("logout retained unsafe or altered memory: %#v", memory)
		}
	}
	var token model.SessionToken
	if err := db.First(&token, "token = ?", "logout-token").Error; err != nil || !token.Revoked {
		t.Fatalf("logout token not revoked: %#v err=%v", token, err)
	}
}

func TestLogoutInvalidationFailureFailsClosed(t *testing.T) {
	db := openAISessionLifecycleTestDB(t)
	user := model.User{ID: 33, Username: "logout-failure-user", Role: model.RoleEmployee, Status: model.UserStatusActive}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create logout failure user: %v", err)
	}
	if err := db.Create(&model.SessionToken{Token: "logout-failure-token", UserID: user.ID, ExpiresAt: time.Now().Add(time.Hour)}).Error; err != nil {
		t.Fatalf("create logout failure token: %v", err)
	}
	if err := db.Migrator().DropTable(&model.AIActionProposal{}); err != nil {
		t.Fatalf("drop proposal table: %v", err)
	}

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/logout", nil)
	c.Request.AddCookie(&http.Cookie{Name: "token", Value: "logout-failure-token"})
	c.Set("user_id", user.ID)
	c.Set("role", model.RoleEmployee)
	NewAuthHandler().Logout(c)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("logout invalidation failure status = %d body=%s, want 500", recorder.Code, recorder.Body.String())
	}
	if recorder.Header().Get("Location") != "" || recorder.Header().Get("Set-Cookie") != "" {
		t.Fatalf("failed logout reported success headers: %#v", recorder.Header())
	}
	var token model.SessionToken
	if err := db.First(&token, "token = ?", "logout-failure-token").Error; err != nil {
		t.Fatalf("reload logout failure token: %v", err)
	}
	if token.Revoked {
		t.Fatal("proposal invalidation failure partially revoked the login token")
	}
	if countLifecycleRows(t, db, &model.OperationLog{}, "user_id = ? AND op_type = ?", user.ID, model.OpTypeLogout) != 0 {
		t.Fatal("proposal invalidation failure recorded a successful logout audit")
	}
}

func TestAskHandlerPreservesValidatedQuestionVerbatim(t *testing.T) {
	db := openAISessionLifecycleTestDB(t)
	user := model.User{ID: 34, Username: "verbatim-user", PasswordHash: "x", Role: model.RoleEmployee, Status: model.UserStatusActive}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create verbatim user: %v", err)
	}
	if err := db.Create(&model.ChatSession{ID: 304, UserID: user.ID, Title: "verbatim"}).Error; err != nil {
		t.Fatalf("create verbatim session: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"handler answer"}}]}`))
	}))
	defer server.Close()
	config.AppConfig.AI = config.AIConfig{
		LLM:            config.OpenAIEndpoint{BaseURL: server.URL, Model: "handler-test"},
		TimeoutSeconds: 2,
		MaxPromptChars: 100000,
	}
	question := "  handler leading space\nand trailing space  "
	sessionID := util.FlexInt64(304)
	body, err := json.Marshal(AskChatRequest{Question: question, SessionID: &sessionID})
	if err != nil {
		t.Fatalf("encode ask request: %v", err)
	}

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/chat/ask", bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("user_id", user.ID)
	c.Set("role", model.RoleEmployee)
	NewChatHandler().Ask(c)

	if recorder.Code != http.StatusOK {
		t.Fatalf("ask handler status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var history model.ChatHistory
	if err := db.Where("session_id = ?", 304).Order("id DESC").First(&history).Error; err != nil {
		t.Fatalf("load handler history: %v", err)
	}
	if history.Question != question {
		t.Fatalf("handler stored question = %q, want verbatim %q", history.Question, question)
	}
}

func TestDeleteSessionDeletesOnlyThatMemoryAndInvalidatesOnlyThatProposal(t *testing.T) {
	db := openAISessionLifecycleTestDB(t)
	user := model.User{ID: 41, Username: "delete-user", Role: model.RoleEmployee, Status: model.UserStatusActive}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create delete user: %v", err)
	}
	seedLifecycleSession(t, db, user.ID, 401, "proposal-401")
	seedLifecycleSession(t, db, user.ID, 402, "proposal-402")

	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodDelete, "/api/chat/session/401", nil).WithContext(context.Background())
	c.Params = gin.Params{{Key: "id", Value: "401"}}
	c.Set("user_id", user.ID)
	NewChatHandler().DeleteSession(c)

	if recorder.Code != http.StatusOK {
		t.Fatalf("delete session status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if countLifecycleRows(t, db, &model.ChatSession{}, "id = ?", 401) != 0 ||
		countLifecycleRows(t, db, &model.ChatHistory{}, "session_id = ?", 401) != 0 ||
		countLifecycleRows(t, db, &model.ChatSessionMemory{}, "session_id = ?", "401") != 0 {
		t.Fatal("deleted conversation retained session, history, or memory")
	}
	if proposalStatus(t, db, "proposal-401") != model.AIActionProposalInvalidated {
		t.Fatal("deleted conversation proposal was not invalidated")
	}
	if countLifecycleRows(t, db, &model.ChatSession{}, "id = ?", 402) != 1 ||
		countLifecycleRows(t, db, &model.ChatHistory{}, "session_id = ?", 402) != 1 ||
		countLifecycleRows(t, db, &model.ChatSessionMemory{}, "session_id = ?", "402") != 1 {
		t.Fatal("deleting one conversation changed another conversation")
	}
	if proposalStatus(t, db, "proposal-402") != model.AIActionProposalPendingConfirmation {
		t.Fatal("deleting one conversation invalidated another conversation's proposal")
	}
}
