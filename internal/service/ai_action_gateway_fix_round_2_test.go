package service

import (
	"context"
	"reflect"
	"testing"

	"ITAssetPro/internal/model"
)

func seedFixRound2Assets(t *testing.T, actorID, otherID int64) {
	t.Helper()
	assets := []model.Asset{
		{ID: 6101, AssetNo: "FIX2-OWN", SN: "FIX2-SN-OWN", Name: "Actor owned", Category: model.CategoryNB, Status: model.AssetStatusInUse, ResponsibleUserID: &actorID},
		{ID: 6102, AssetNo: "FIX2-PENDING", SN: "FIX2-SN-PENDING", Name: "Actor pending", Category: model.CategoryWST, Status: model.AssetStatusPendingAccept, ResponsibleUserID: &otherID, PendingUserID: &actorID},
		{ID: 6103, AssetNo: "FIX2-OTHER", SN: "FIX2-SN-OTHER", Name: "Other owned", Category: model.CategoryNB, Status: model.AssetStatusInUse, ResponsibleUserID: &otherID},
	}
	if err := model.DB.Create(&assets).Error; err != nil {
		t.Fatalf("seed Fix Round 2 assets: %v", err)
	}
}

func fixRound2AssetNumbers(t *testing.T, params map[string]any, actorID int64) []string {
	t.Helper()
	var assets []model.Asset
	if err := buildAssetQuery(context.Background(), params, actorID, []string{model.RoleEmployee}).Order("id ASC").Find(&assets).Error; err != nil {
		t.Fatalf("run governed legacy asset query: %v", err)
	}
	numbers := make([]string, 0, len(assets))
	for _, asset := range assets {
		numbers = append(numbers, asset.AssetNo)
	}
	return numbers
}

func TestAIActionGatewayFixRound2ActorScopeIgnoresIdentityParameters(t *testing.T) {
	db := openAIGatewayTestDB(t)
	if err := db.AutoMigrate(&model.Asset{}); err != nil {
		t.Fatalf("migrate legacy assets: %v", err)
	}
	useAIGatewayFixModelDB(t, db)
	const actorID, otherID int64 = 1001, 1002
	seedFixRound2Assets(t, actorID, otherID)

	cases := []struct {
		name   string
		params map[string]any
		actor  int64
		want   []string
	}{
		{"normal/current actor SQL scope includes owned and pending", nil, actorID, []string{"FIX2-OWN", "FIX2-PENDING"}},
		{"normal/business status filter retains actor SQL scope", map[string]any{"status": model.AssetStatusInUse}, actorID, []string{"FIX2-OWN"}},
		{"boundary/numeric top-level identity key is ignored", map[string]any{"responsible_user_id": otherID}, actorID, []string{"FIX2-OWN", "FIX2-PENDING"}},
		{"boundary/string top-level identity key is ignored", map[string]any{"responsible_user_id": "1001"}, actorID, []string{"FIX2-OWN", "FIX2-PENDING"}},
		{"boundary/nested identity key is ignored", map[string]any{"filters": map[string]any{"responsible_user_id": otherID}}, actorID, []string{"FIX2-OWN", "FIX2-PENDING"}},
		{"boundary/missing actor remains fail closed", map[string]any{"responsible_user_id": otherID}, 0, []string{}},
	}
	for _, item := range cases {
		item := item
		t.Run(item.name, func(t *testing.T) {
			if got := fixRound2AssetNumbers(t, item.params, item.actor); !reflect.DeepEqual(got, item.want) {
				t.Fatalf("asset numbers = %v, want %v", got, item.want)
			}
		})
	}
}

func TestAIActionGatewayFixRound2RejectsIdentityKeysAtEveryDepth(t *testing.T) {
	db := openAIGatewayTestDB(t)
	createGatewayTool(t, db, gatewayToolFixture{
		Key: "asset.my.list", Enabled: true, AIEnabled: true, Active: true,
		ParameterPolicy: `{"allowed":["filters","responsible_user_id"],"required":[]}`,
	})
	gateway, _ := newGatewayUnderTest(db)
	actor := gatewayActor(1010, model.RoleEmployee)

	cases := []struct {
		name string
		raw  map[string]any
	}{
		{"error/top-level identity key", map[string]any{"responsible_user_id": 2001}},
		{"error/nested object identity key", map[string]any{"filters": map[string]any{"responsible_user_id": 2001}}},
		{"error/nested list identity key", map[string]any{"filters": []any{map[string]any{"responsible_user_id": 2001}}}},
	}
	for _, item := range cases {
		item := item
		t.Run(item.name, func(t *testing.T) {
			_, err := gateway.ExecuteRead(context.Background(), actor, "asset.my.list", item.raw)
			assertGatewayAIError(t, err, AIErrorCodeInvalidArgument)
		})
	}
}

func TestAIActionGatewayFixRound2StaticEnrichmentNeverInjectsIdentity(t *testing.T) {
	for toolKey := range staticReadImplementationKeys {
		toolKey := toolKey
		t.Run("normal/"+toolKey, func(t *testing.T) {
			call := &ToolCall{Tool: toolKey, Params: map[string]any{}}
			enrichToolCallParams(call, "请查询 FIX2-OWN 的资产", 1020)
			if containsFixRound2IdentityKey(call.Params) {
				t.Fatalf("static enrichment injected an identity parameter: %#v", call.Params)
			}
		})
	}
}

func TestAIActionGatewayFixRound2LegacyNamesCannotReachRuntime(t *testing.T) {
	for _, toolKey := range []string{"user_assets", "my_assets_list", "assets_list"} {
		toolKey := toolKey
		t.Run("error/"+toolKey, func(t *testing.T) {
			call := &ToolCall{Tool: toolKey, Params: map[string]any{"name": "Other"}}
			if validateToolCall(call, "Other 名下有哪些资产") {
				t.Fatalf("legacy tool %q passed runtime validation", toolKey)
			}
			enrichToolCallParams(call, "Other 名下有哪些资产", 1030)
			if containsFixRound2IdentityKey(call.Params) {
				t.Fatalf("legacy tool %q injected an identity parameter: %#v", toolKey, call.Params)
			}
		})
	}
}

func containsFixRound2IdentityKey(value any) bool {
	switch typed := value.(type) {
	case map[string]any:
		for key, item := range typed {
			if key == "responsible_user_id" || containsFixRound2IdentityKey(item) {
				return true
			}
		}
	case []any:
		for _, item := range typed {
			if containsFixRound2IdentityKey(item) {
				return true
			}
		}
	}
	return false
}
