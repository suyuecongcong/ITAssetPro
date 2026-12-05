package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	chatIDContractUserID    = int64(9007199254740901)
	chatIDContractSessionID = int64(9007199254740993)
	chatIDContractHistoryID = int64(9007199254740995)
	chatIDContractTargetID  = int64(9007199254740902)
)

func invokeChatIDHandler(t *testing.T, method, path string, userID int64, invoke func(*gin.Context)) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(method, path, nil)
	c.Set("user_id", userID)
	c.Set("role", model.RoleEmployee)
	invoke(c)
	if recorder.Code != http.StatusOK {
		t.Fatalf("%s %s status=%d body=%s", method, path, recorder.Code, recorder.Body.String())
	}
	return recorder
}

func decodeChatPageRecords(t *testing.T, recorder *httptest.ResponseRecorder) []map[string]json.RawMessage {
	t.Helper()
	var response struct {
		Data []map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode chat page response: %v; body=%s", err, recorder.Body.String())
	}
	if len(response.Data) != 1 {
		t.Fatalf("chat page record count=%d body=%s", len(response.Data), recorder.Body.String())
	}
	return response.Data
}

func requireJSONStringID(t *testing.T, record map[string]json.RawMessage, field, expected string) {
	t.Helper()
	var value string
	if err := json.Unmarshal(record[field], &value); err != nil {
		t.Fatalf("field %s is not a JSON string: %s", field, record[field])
	}
	if value != expected {
		t.Fatalf("field %s=%q, want %q", field, value, expected)
	}
}

func TestChatListResponsesEncodeEveryIdentifierAsAString(t *testing.T) {
	db := openAISessionLifecycleTestDB(t)
	users := []model.User{
		{ID: chatIDContractUserID, Username: "id-contract-owner", Role: model.RoleEmployee, Status: model.UserStatusActive},
		{ID: chatIDContractTargetID, Username: "id-contract-target", Role: model.RoleEmployee, Status: model.UserStatusActive},
	}
	if err := db.Create(&users).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ChatSession{ID: chatIDContractSessionID, UserID: chatIDContractUserID, Title: "大整数会话"}).Error; err != nil {
		t.Fatal(err)
	}
	targetID := chatIDContractTargetID
	if err := db.Create(&model.ChatHistory{
		ID: chatIDContractHistoryID, UserID: chatIDContractUserID, SessionID: chatIDContractSessionID,
		TargetUserID: &targetID, Question: "问题", Answer: "回答", CreatedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatal(err)
	}

	handler := NewChatHandler()
	sessions := decodeChatPageRecords(t, invokeChatIDHandler(t, http.MethodGet, "/api/chat/sessions", chatIDContractUserID, handler.Sessions))[0]
	history := decodeChatPageRecords(t, invokeChatIDHandler(t, http.MethodGet, "/api/chat/history?session_id="+strconv.FormatInt(chatIDContractSessionID, 10), chatIDContractUserID, handler.History))[0]

	cases := []struct {
		name     string
		record   map[string]json.RawMessage
		field    string
		expected int64
	}{
		{name: "normal/session id is a string", record: sessions, field: "id", expected: chatIDContractSessionID},
		{name: "normal/history id is a string", record: history, field: "id", expected: chatIDContractHistoryID},
		{name: "boundary/session owner id is a string", record: sessions, field: "user_id", expected: chatIDContractUserID},
		{name: "boundary/history session id is a string", record: history, field: "session_id", expected: chatIDContractSessionID},
		{name: "boundary/history owner id is a string", record: history, field: "user_id", expected: chatIDContractUserID},
		{name: "error/optional history target id is a string", record: history, field: "target_user_id", expected: chatIDContractTargetID},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requireJSONStringID(t, tc.record, tc.field, strconv.FormatInt(tc.expected, 10))
		})
	}

	t.Run("error/session JSON contains no unsafe numeric identifier", func(t *testing.T) {
		encoded, _ := json.Marshal(sessions)
		if string(sessions["id"]) == strconv.FormatInt(chatIDContractSessionID, 10) || string(sessions["user_id"]) == strconv.FormatInt(chatIDContractUserID, 10) {
			t.Fatalf("session leaked a bare integer identifier: %s", encoded)
		}
	})
	t.Run("error/history JSON contains no unsafe numeric identifier", func(t *testing.T) {
		encoded, _ := json.Marshal(history)
		for _, field := range []string{"id", "user_id", "session_id", "target_user_id"} {
			if len(history[field]) > 0 && history[field][0] != '"' {
				t.Fatalf("history field %s leaked a bare integer: %s", field, encoded)
			}
		}
	})
}

func TestChatDeleteResponseReturnsTheLargeSessionIDAsAString(t *testing.T) {
	db := openAISessionLifecycleTestDB(t)
	user := model.User{ID: chatIDContractUserID, Username: "id-delete-owner", Role: model.RoleEmployee, Status: model.UserStatusActive}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ChatSession{ID: chatIDContractSessionID, UserID: user.ID, Title: "待删除"}).Error; err != nil {
		t.Fatal(err)
	}

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodDelete, "/api/chat/session/"+strconv.FormatInt(chatIDContractSessionID, 10), nil)
	c.Params = gin.Params{{Key: "id", Value: strconv.FormatInt(chatIDContractSessionID, 10)}}
	c.Set("user_id", user.ID)
	NewChatHandler().DeleteSession(c)
	if recorder.Code != http.StatusOK {
		t.Fatalf("delete status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var response struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	requireJSONStringID(t, response.Data, "id", strconv.FormatInt(chatIDContractSessionID, 10))

	var count int64
	if err := db.Model(&model.ChatSession{}).Where("id = ?", chatIDContractSessionID).Count(&count).Error; err != nil && err != gorm.ErrRecordNotFound {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("deleted session count=%d", count)
	}
}
