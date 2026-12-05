package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"ITAssetPro/internal/model"
)

func TestAIOrchestratorPublicSourceWireContract(t *testing.T) {
	t.Run("normal governed data exposes only the stable business source", func(t *testing.T) {
		response := askSourceContractRead(t, "asset.my.detail", nil)

		assertSourceWireJSON(t, response, `[{"type":"tool","name":"实时业务数据"}]`)
	})

	t.Run("normal retrieved knowledge exposes only the natural knowledge source", func(t *testing.T) {
		f := newOrchestratorFixture(t)
		f.model.selection = AIModelSelection{Type: "answer", Answer: "资料说明"}
		f.model.answer = "资料说明"
		f.rag.snippets = []string{"知识片段"}

		response, err := f.service.Ask(context.Background(), orchestratorActor(), "请解释资产折旧")
		if err != nil {
			t.Fatalf("Ask: %v", err)
		}
		assertSourceWireJSON(t, response, `[{"type":"knowledge","name":"知识库资料"}]`)
	})

	t.Run("boundary mixed sources remain ordered and deduplicate repeated knowledge", func(t *testing.T) {
		response := askSourceContractRead(t, "asset.my.detail", []string{"知识一", "知识二", "知识一"})

		assertSourceWireJSON(t, response, `[{"type":"tool","name":"实时业务数据"},{"type":"knowledge","name":"知识库资料"}]`)
	})

	t.Run("boundary response without data sources omits the sources field", func(t *testing.T) {
		f := newOrchestratorFixture(t)
		f.model.selection = AIModelSelection{Type: "answer", Answer: "普通回答"}
		f.model.answer = "普通回答"

		response, err := f.service.Ask(context.Background(), orchestratorActor(), "你好")
		if err != nil {
			t.Fatalf("Ask: %v", err)
		}
		assertSourceWireJSON(t, response, "")
	})

	t.Run("boundary blank knowledge snippets do not create a source", func(t *testing.T) {
		f := newOrchestratorFixture(t)
		f.model.selection = AIModelSelection{Type: "answer", Answer: "普通回答"}
		f.model.answer = "普通回答"
		f.rag.snippets = []string{"", " \t\n "}

		response, err := f.service.Ask(context.Background(), orchestratorActor(), "你好")
		if err != nil {
			t.Fatalf("Ask: %v", err)
		}
		assertSourceWireJSON(t, response, "")
	})

	for _, toolKey := range []string{"asset.scoped.detail", "private.inventory.raw", "realtime", "knowledge_base"} {
		toolKey := toolKey
		t.Run("error private implementation name is replaced for "+toolKey, func(t *testing.T) {
			response := askSourceContractRead(t, toolKey, nil)

			assertSourceWireJSON(t, response, `[{"type":"tool","name":"实时业务数据"}]`)
		})
	}

	t.Run("error knowledge retrieval failure does not claim a knowledge source", func(t *testing.T) {
		f := newOrchestratorFixture(t)
		f.model.selection = AIModelSelection{Type: "answer", Answer: "普通回答"}
		f.model.answer = "普通回答"
		f.rag.err = errors.New("private knowledge backend failure")

		response, err := f.service.Ask(context.Background(), orchestratorActor(), "你好")
		if err != nil {
			t.Fatalf("Ask: %v", err)
		}
		assertSourceWireJSON(t, response, "")
	})

	t.Run("error undiscovered tool response contains no source metadata", func(t *testing.T) {
		f := newOrchestratorFixture(t)
		f.model.selection = AIModelSelection{Type: "tool", ToolKey: "private.unknown.tool", Parameters: map[string]any{}}

		response, err := f.service.Ask(context.Background(), orchestratorActor(), "查询设备")
		if err == nil || response.Type != ChatResponseTypeError {
			t.Fatalf("response=%#v err=%v", response, err)
		}
		assertSourceWireJSON(t, response, "")
	})

	t.Run("error compose failure response contains no source metadata", func(t *testing.T) {
		f := newOrchestratorFixture(t)
		f.model.selection = AIModelSelection{Type: "answer", Answer: "普通回答"}
		f.model.composeErr = errors.New("private compose failure")

		response, err := f.service.Ask(context.Background(), orchestratorActor(), "你好")
		if err == nil || response.Type != ChatResponseTypeError {
			t.Fatalf("response=%#v err=%v", response, err)
		}
		assertSourceWireJSON(t, response, "")
	})
}

func askSourceContractRead(t *testing.T, toolKey string, snippets []string) ChatResponse {
	t.Helper()
	f := newOrchestratorFixture(t)
	if _, exists := findDiscoveredTool(f.discovery.tools, toolKey); !exists {
		f.discovery.tools = append(f.discovery.tools, orchestratorTool(toolKey, model.AIToolOperationRead))
	}
	params := map[string]any{}
	question := "查询业务数据"
	if toolKey == "asset.my.detail" || toolKey == "asset.scoped.detail" {
		params["asset_no"] = "IT-SOURCE-1"
		question = "查询 IT-SOURCE-1 的设备配置"
	}
	f.model.selection = AIModelSelection{Type: "tool", ToolKey: toolKey, Parameters: params}
	f.model.answer = "公开业务答案"
	f.gateway.readResult = GatewayResult{ToolKey: toolKey, Payload: map[string]any{"status": "ok"}}
	f.rag.snippets = snippets

	response, err := f.service.Ask(context.Background(), orchestratorActor(), question)
	if err != nil {
		t.Fatalf("Ask with tool %q: %v", toolKey, err)
	}
	return response
}

func assertSourceWireJSON(t *testing.T, response ChatResponse, want string) {
	t.Helper()
	encoded, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("marshal chat response: %v", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatalf("decode chat response wire JSON: %v", err)
	}
	raw, exists := fields["sources"]
	if want == "" {
		if exists {
			t.Fatalf("sources field=%s, want omitted (response=%s)", raw, encoded)
		}
		return
	}
	if !exists || string(raw) != want {
		t.Fatalf("sources field=%s, want %s (response=%s)", raw, want, encoded)
	}
	for _, forbidden := range []string{"asset.my.detail", "asset.scoped.detail", "private.inventory.raw", "knowledge_base", "realtime"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatalf("sources field leaked private token %q: %s", forbidden, raw)
		}
	}
}
