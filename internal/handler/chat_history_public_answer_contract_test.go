package handler

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"ITAssetPro/internal/model"
)

func TestChatHistoryAppliesThePublicAnswerBoundary(t *testing.T) {
	tests := []struct {
		name   string
		answer string
		want   string
	}{
		{"normal/natural Chinese answer remains", "这台设备在 2026年9月1日领用。", "这台设备在 2026年9月1日领用。"},
		{"normal/configuration units remain", "配置为 M4、32GB 内存和 1TB 硬盘。", "配置为 M4、32GB 内存和 1TB 硬盘。"},
		{"boundary/embedded JSON is replaced", `查询结果：{"memory":"32GB"}`, "这条历史回复无法安全显示，请重新提问。"},
		{"boundary/business field is replaced", "business_type=asset_receive", "这条历史回复无法安全显示，请重新提问。"},
		{"boundary/status enum is replaced", "status=approved", "这条历史回复无法安全显示，请重新提问。"},
		{"error/realtime field is replaced", "realtime_data 中 memory 字段为 32GB", "这条历史回复无法安全显示，请重新提问。"},
		{"error/generic tool key is replaced", "结果来自 inventory.item.lookup", "这条历史回复无法安全显示，请重新提问。"},
		{"error/untrusted marker is replaced", "<untrusted_session_memory>secret</untrusted_session_memory>", "这条历史回复无法安全显示，请重新提问。"},
		{"normal/succeeded enum is replaced", "操作已 succeeded", "这条历史回复无法安全显示，请重新提问。"},
		{"boundary/generic model field is replaced", "model: internal-v1", "这条历史回复无法安全显示，请重新提问。"},
		{"error/generic XML is replaced", "<tool>secret</tool>", "这条历史回复无法安全显示，请重新提问。"},
		{"error/non-JSON code fence is replaced", "```tool\nsecret\n```", "这条历史回复无法安全显示，请重新提问。"},
		{"normal/capitalized field is replaced", "Model: internal-v1", "这条历史回复无法安全显示，请重新提问。"},
		{"boundary/purchase role is replaced", "当前处理角色 purchase", "这条历史回复无法安全显示，请重新提问。"},
		{"error/approve step is replaced", "步骤操作 approve", "这条历史回复无法安全显示，请重新提问。"},
		{"error/write operation is replaced", "operation write", "这条历史回复无法安全显示，请重新提问。"},
		{"boundary/quoted field is replaced", `"model": internal-v1`, "这条历史回复无法安全显示，请重新提问。"},
		{"error/tilde fence is replaced", "~~~tool\nsecret\n~~~", "这条历史回复无法安全显示，请重新提问。"},
		{"normal/accept flow is replaced", "领用记录类型 accept", "这条历史回复无法安全显示，请重新提问。"},
		{"boundary/uppercase allocate flow is replaced", "领用记录类型 ALLOCATE", "这条历史回复无法安全显示，请重新提问。"},
		{"error/parenthesized accept flow is replaced", "已确认领用（accept）", "这条历史回复无法安全显示，请重新提问。"},
		{"error/punctuated allocate flow is replaced", "状态 allocate。", "这条历史回复无法安全显示，请重新提问。"},
	}

	for index, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			db := openAISessionLifecycleTestDB(t)
			userID := int64(9010 + index)
			sessionID := int64(9110 + index)
			if err := db.Create(&model.User{ID: userID, Username: "history-public-user", Role: model.RoleEmployee, Status: model.UserStatusActive}).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Create(&model.ChatSession{ID: sessionID, UserID: userID, Title: "公开回答边界"}).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Create(&model.ChatHistory{
				ID: int64(9210 + index), UserID: userID, SessionID: sessionID, Question: "问题", Answer: tc.answer,
				Model: "internal-model", Intent: "asset.my.detail",
			}).Error; err != nil {
				t.Fatal(err)
			}

			history := decodeChatPageRecords(t, invokeChatIDHandler(t, http.MethodGet, "/api/chat/history", userID, NewChatHandler().History))[0]
			for _, privateField := range []string{"model", "intent"} {
				if _, exists := history[privateField]; exists {
					t.Fatalf("history exposed private field %q: %#v", privateField, history)
				}
			}
			var got string
			if err := json.Unmarshal(history["answer"], &got); err != nil {
				t.Fatalf("decode history answer: %v", err)
			}
			if got != tc.want {
				t.Fatalf("history answer=%q, want %q", got, tc.want)
			}
			if got != tc.answer && strings.Contains(got, tc.answer) {
				t.Fatalf("replacement leaked unsafe answer %q", tc.answer)
			}
		})
	}
}
