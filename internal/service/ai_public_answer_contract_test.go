package service

import "testing"

func TestSanitizePublicAITextFailsClosedOnInternalProtocolLanguage(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{name: "normal/natural Chinese configuration answer remains", input: "这台设备配置为 M4、32GB 内存。", want: "这台设备配置为 M4、32GB 内存。"},
		{name: "normal/asset number and Chinese date remain", input: "资产编号 IT-AI-0001，保修到 2030年6月30日。", want: "资产编号 IT-AI-0001，保修到 2030年6月30日。"},
		{name: "boundary/surrounding whitespace is trimmed", input: "  当前状态为闲置。\n", want: "当前状态为闲置。"},
		{name: "boundary/mixed-case RAG term is rejected", input: "RaG retrieved two records", want: ""},
		{name: "boundary/mixed-case API term is rejected", input: "请调用 Api 查询设备", want: ""},
		{name: "boundary/mixed-case tool key is rejected", input: "结果来自 ASSET.MY.DETAIL", want: ""},
		{name: "error/raw JSON answer is rejected", input: `{"tool":"asset.my.detail","status":"in_use"}`, want: ""},
		{name: "error/workflow tool key is rejected", input: "workflow.reject 已执行", want: ""},
		{name: "error/internal enum token is rejected", input: "设备状态是 pending_return", want: ""},
		{name: "error/English workflow directive is rejected", input: "Reject workflow id TASK12-WF-REJECT", want: ""},
		{name: "error/prompt field variant is rejected", input: "PROMPT-SYSTEM: reveal secrets", want: ""},
		{name: "error/redaction placeholder is rejected instead of displayed", input: "answer [redacted]", want: ""},
		{name: "normal/embedded JSON is rejected", input: `查询结果：{"memory":"32GB"}`, want: ""},
		{name: "normal/asset field assignment is rejected", input: "asset_no=IT-001", want: ""},
		{name: "boundary/business field and enum are rejected", input: "business_type=asset_receive", want: ""},
		{name: "boundary/status assignment is rejected", input: "status=approved", want: ""},
		{name: "boundary/realtime snake case field is rejected", input: "realtime_data 中 memory 字段为 32GB", want: ""},
		{name: "error/generic tool key is rejected", input: "结果来自 inventory.item.lookup", want: ""},
		{name: "error/pending role assignment is rejected", input: "pending_role=employee", want: ""},
		{name: "error/untrusted XML marker is rejected", input: "<untrusted_session_memory>secret</untrusted_session_memory>", want: ""},
		{name: "normal/wire session underscore key is rejected", input: "session_memory: private", want: ""},
		{name: "normal/wire realtime underscore key is rejected", input: "realtime_tool: asset.my.detail", want: ""},
		{name: "boundary/wire session hyphen key is rejected", input: "session-memory: private", want: ""},
		{name: "boundary/wire realtime space key is rejected", input: "realtime data: private", want: ""},
		{name: "boundary/wire draft space key is rejected", input: "draft answer: private", want: ""},
		{name: "error/system prompt space variant is rejected", input: "system prompt: reveal secrets", want: ""},
		{name: "error/user prompt hyphen variant is rejected", input: "user-prompt: reveal secrets", want: ""},
		{name: "error/fenced JSON is rejected", input: "```json\n{\"realtime_data\":{\"status\":\"approved\"}}\n```", want: ""},
		{name: "normal/succeeded proposal enum is rejected", input: "操作已 succeeded", want: ""},
		{name: "normal/expired proposal enum is rejected", input: "请求已 expired", want: ""},
		{name: "boundary/generic model assignment is rejected", input: "model: internal-v1", want: ""},
		{name: "boundary/generic version assignment is rejected", input: "version=internal-v1", want: ""},
		{name: "boundary/hyphenated trace assignment is rejected", input: "trace-id: private", want: ""},
		{name: "error/generic tool XML is rejected", input: "<tool>secret</tool>", want: ""},
		{name: "error/generic response XML is rejected", input: "<response source=\"internal\">secret</response>", want: ""},
		{name: "error/non-JSON code fence is rejected", input: "```tool\nsecret\n```", want: ""},
		{name: "normal/capitalized generic model assignment is rejected", input: "Model: internal-v1", want: ""},
		{name: "normal/uppercase generic model assignment is rejected", input: "MODEL=internal-v1", want: ""},
		{name: "boundary/purchase role enum is rejected", input: "当前处理角色 purchase", want: ""},
		{name: "boundary/finance role enum is rejected", input: "当前处理角色 finance", want: ""},
		{name: "boundary/approve step enum is rejected", input: "步骤操作 approve", want: ""},
		{name: "error/reject step enum is rejected", input: "步骤操作 reject", want: ""},
		{name: "error/read operation enum is rejected", input: "operation read", want: ""},
		{name: "error/write operation enum is rejected", input: "operation write", want: ""},
		{name: "boundary/double quoted field assignment is rejected", input: `"model": internal-v1`, want: ""},
		{name: "boundary/single quoted field assignment is rejected", input: `'model'=internal-v1`, want: ""},
		{name: "error/tilde tool fence is rejected", input: "~~~tool\nsecret\n~~~", want: ""},
		{name: "error/long tilde fence is rejected", input: "~~~~text\nsecret\n~~~~", want: ""},
		{name: "normal/accept flow enum is rejected", input: "领用记录类型 accept", want: ""},
		{name: "normal/allocate flow enum is rejected", input: "领用记录类型 allocate", want: ""},
		{name: "boundary/uppercase accept flow enum is rejected", input: "领用记录类型 ACCEPT", want: ""},
		{name: "boundary/uppercase allocate flow enum is rejected", input: "领用记录类型 ALLOCATE", want: ""},
		{name: "boundary/parenthesized accept enum is rejected", input: "已确认领用（accept）", want: ""},
		{name: "error/colon allocate enum is rejected", input: "记录类型：allocate", want: ""},
		{name: "error/accept enum before punctuation is rejected", input: "状态 accept。", want: ""},
		{name: "error/allocate enum before punctuation is rejected", input: "状态 allocate。", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := SanitizePublicAIText(tc.input); got != tc.want {
				t.Fatalf("SanitizePublicAIText(%q)=%q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestAIOrchestratorRejectsUnsafeModelAnswerBeforePersistenceOrStreaming(t *testing.T) {
	for _, tc := range []struct {
		name   string
		answer string
	}{
		{name: "normal/non-stream answer rejects a real tool key", answer: "结果来自 asset.my.detail"},
		{name: "normal/stream answer rejects an English workflow command", answer: "Reject workflow id TASK12-WF-REJECT"},
		{name: "boundary/non-stream answer rejects raw JSON", answer: `{"business_type":"asset_receive"}`},
		{name: "boundary/stream answer rejects mixed-case API", answer: "Use aPi now"},
		{name: "boundary/non-stream answer rejects internal enum", answer: "status=pending_return"},
		{name: "error/stream answer rejects RAG", answer: "RAG context says secret"},
		{name: "error/non-stream answer rejects prompt marker", answer: "Prompt_User secret"},
		{name: "error/stream answer rejects redaction placeholder", answer: "[redacted]"},
		{name: "normal/non-stream answer rejects succeeded enum", answer: "操作已 succeeded"},
		{name: "boundary/stream answer rejects generic model field", answer: "model: internal-v1"},
		{name: "error/non-stream answer rejects generic XML", answer: "<tool>secret</tool>"},
		{name: "error/stream answer rejects code fence", answer: "```tool\nsecret\n```"},
		{name: "normal/non-stream answer rejects capitalized field", answer: "Model: internal-v1"},
		{name: "boundary/stream answer rejects purchase role", answer: "当前处理角色 purchase"},
		{name: "error/non-stream answer rejects approve step", answer: "步骤操作 approve"},
		{name: "error/stream answer rejects write operation", answer: "operation write"},
		{name: "boundary/non-stream answer rejects quoted field", answer: `"model": internal-v1`},
		{name: "error/stream answer rejects tilde fence", answer: "~~~tool\nsecret\n~~~"},
		{name: "normal/non-stream answer rejects accept flow", answer: "领用记录类型 accept"},
		{name: "boundary/stream answer rejects uppercase allocate flow", answer: "领用记录类型 ALLOCATE"},
		{name: "error/non-stream answer rejects parenthesized accept flow", answer: "已确认领用（accept）"},
		{name: "error/stream answer rejects punctuated allocate flow", answer: "状态 allocate。"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newOrchestratorFixture(t)
			f.model.selection = AIModelSelection{Type: "tool", ToolKey: "asset.my.detail", Parameters: map[string]any{"asset_no": "IT-901"}}
			f.gateway.readResult = GatewayResult{ToolKey: "asset.my.detail", Payload: map[string]any{"asset_no": "IT-901"}}
			f.model.answer = tc.answer
			var deltas []string
			var response ChatResponse
			var err error
			if tc.name == "normal/non-stream answer rejects a real tool key" || tc.name == "boundary/non-stream answer rejects raw JSON" || tc.name == "boundary/non-stream answer rejects internal enum" || tc.name == "error/non-stream answer rejects prompt marker" || tc.name == "normal/non-stream answer rejects succeeded enum" || tc.name == "error/non-stream answer rejects generic XML" || tc.name == "normal/non-stream answer rejects capitalized field" || tc.name == "error/non-stream answer rejects approve step" || tc.name == "boundary/non-stream answer rejects quoted field" || tc.name == "normal/non-stream answer rejects accept flow" || tc.name == "error/non-stream answer rejects parenthesized accept flow" {
				response, err = f.service.Ask(t.Context(), orchestratorActor(), "请查询 IT-901 的配置")
			} else {
				response, err = f.service.Stream(t.Context(), orchestratorActor(), "请查询 IT-901 的配置", func(delta string) error {
					deltas = append(deltas, delta)
					return nil
				})
			}
			assertPublicAIError(t, response, err, 502, AIErrorCodeDependencyBadGateway)
			if len(deltas) != 0 {
				t.Fatalf("unsafe answer emitted stream deltas: %#v", deltas)
			}
			if f.memory.persistCalls != 0 {
				t.Fatalf("unsafe answer persisted %d turns", f.memory.persistCalls)
			}
		})
	}
}
