package service_test

import (
	"context"
	"testing"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
)

func TestAssetActionServiceLocationScopePolicy(t *testing.T) {
	t.Run("normal global location access permits an unscoped destination preview", func(t *testing.T) {
		f := newAssetActionFixture(t)
		asset := f.createAsset(t, 6360, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")
		actor := f.managerActor()
		actor.GlobalLocationScope = true
		actor.LocationScopes = nil

		preview, err := service.NewAssetActionService(f.db).PreviewAssign(context.Background(), actor, service.AssignAssetInput{
			AssetID: asset.ID, TargetUserID: f.targetID, Location: "Remote-Desk",
		})
		if err != nil {
			t.Fatalf("preview with global location scope: %v", err)
		}
		if got := preview.NormalizedParams["location"]; got != "Remote-Desk" {
			t.Fatalf("normalized location=%#v, want Remote-Desk", got)
		}
	})

	t.Run("normal matching location scope permits confirmed assignment", func(t *testing.T) {
		f := newAssetActionFixture(t)
		asset := f.createAsset(t, 6361, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")

		result, err := service.NewAssetActionService(f.db).Assign(context.Background(), f.managerActor(), service.AssignAssetInput{
			AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ", ResourceVersion: assetActionResourceVersion(asset),
		})
		if err != nil {
			t.Fatalf("assign within location scope: %v", err)
		}
		var assigned model.ITAsset
		if err := f.db.First(&assigned, result.AssetID).Error; err != nil {
			t.Fatal(err)
		}
		if assigned.Status != model.ITAssetStatusPendingAccept || assigned.PendingLocation != "HQ" {
			t.Fatalf("assigned asset=%#v", assigned)
		}
	})

	t.Run("boundary parent location scope permits a child destination", func(t *testing.T) {
		f := newAssetActionFixture(t)
		asset := f.createAsset(t, 6362, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")

		preview, err := service.NewAssetActionService(f.db).PreviewAssign(context.Background(), f.managerActor(), service.AssignAssetInput{
			AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Desk-7",
		})
		if err != nil {
			t.Fatalf("preview child location: %v", err)
		}
		if got := preview.NormalizedParams["location"]; got != "HQ-Desk-7" {
			t.Fatalf("normalized location=%#v, want HQ-Desk-7", got)
		}
	})

	t.Run("boundary location matching ignores surrounding whitespace and case", func(t *testing.T) {
		f := newAssetActionFixture(t)
		asset := f.createAsset(t, 6363, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")

		preview, err := service.NewAssetActionService(f.db).PreviewAssign(context.Background(), f.managerActor(), service.AssignAssetInput{
			AssetID: asset.ID, TargetUserID: f.targetID, Location: "  hq-DeSk  ",
		})
		if err != nil {
			t.Fatalf("preview normalized location variant: %v", err)
		}
		if got := preview.NormalizedParams["location"]; got != "hq-DeSk" {
			t.Fatalf("normalized location=%#v, want hq-DeSk", got)
		}
	})

	t.Run("boundary blank destination remains an invalid request", func(t *testing.T) {
		f := newAssetActionFixture(t)
		asset := f.createAsset(t, 6364, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")

		_, err := service.NewAssetActionService(f.db).PreviewAssign(context.Background(), f.managerActor(), service.AssignAssetInput{
			AssetID: asset.ID, TargetUserID: f.targetID, Location: " \t\n ",
		})
		requireActionAIError(t, err, service.AIErrorCodeInvalidArgument)
	})

	t.Run("error nil location scopes fail closed during preview", func(t *testing.T) {
		f := newAssetActionFixture(t)
		asset := f.createAsset(t, 6365, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")
		actor := f.managerActor()
		actor.LocationScopes = nil

		_, err := service.NewAssetActionService(f.db).PreviewAssign(context.Background(), actor, service.AssignAssetInput{
			AssetID: asset.ID, TargetUserID: f.targetID, Location: "Remote-Desk",
		})
		requireActionAIError(t, err, service.AIErrorCodeForbidden)
		requireCounts(t, f.db, asset.ID, 0, 0, 0, 0)
	})

	t.Run("error empty location scopes fail closed during preview", func(t *testing.T) {
		f := newAssetActionFixture(t)
		asset := f.createAsset(t, 6366, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")
		actor := f.managerActor()
		actor.LocationScopes = []model.LocationAccessScope{}

		_, err := service.NewAssetActionService(f.db).PreviewAssign(context.Background(), actor, service.AssignAssetInput{
			AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ",
		})
		requireActionAIError(t, err, service.AIErrorCodeForbidden)
		requireCounts(t, f.db, asset.ID, 0, 0, 0, 0)
	})

	t.Run("error destination outside assigned location scopes is forbidden", func(t *testing.T) {
		f := newAssetActionFixture(t)
		asset := f.createAsset(t, 6367, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")

		_, err := service.NewAssetActionService(f.db).PreviewAssign(context.Background(), f.managerActor(), service.AssignAssetInput{
			AssetID: asset.ID, TargetUserID: f.targetID, Location: "Remote-Desk",
		})
		requireActionAIError(t, err, service.AIErrorCodeForbidden)
		requireCounts(t, f.db, asset.ID, 0, 0, 0, 0)
	})

	t.Run("error excluded location subtree is forbidden", func(t *testing.T) {
		f := newAssetActionFixture(t)
		asset := f.createAsset(t, 6368, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")
		actor := f.managerActor()
		actor.LocationScopes = []model.LocationAccessScope{{Name: "HQ", Exclude: []string{"HQ-Secure"}}}

		_, err := service.NewAssetActionService(f.db).PreviewAssign(context.Background(), actor, service.AssignAssetInput{
			AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Secure-Rack-2",
		})
		requireActionAIError(t, err, service.AIErrorCodeForbidden)
		requireCounts(t, f.db, asset.ID, 0, 0, 0, 0)
	})

	t.Run("error nil location scopes fail closed during locked confirmation", func(t *testing.T) {
		f := newAssetActionFixture(t)
		asset := f.createAsset(t, 6369, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")
		actor := f.managerActor()
		actor.LocationScopes = nil

		_, err := service.NewAssetActionService(f.db).Assign(context.Background(), actor, service.AssignAssetInput{
			AssetID: asset.ID, TargetUserID: f.targetID, Location: "Remote-Desk", ResourceVersion: assetActionResourceVersion(asset),
		})
		requireActionAIError(t, err, service.AIErrorCodeForbidden)
		assertAssetAssignmentWasNotWritten(t, f, asset.ID)
	})

	t.Run("error revoked location scope is revalidated during locked confirmation", func(t *testing.T) {
		f := newAssetActionFixture(t)
		asset := f.createAsset(t, 6370, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")
		serviceUnderTest := service.NewAssetActionService(f.db)
		actor := f.managerActor()
		preview, err := serviceUnderTest.PreviewAssign(context.Background(), actor, service.AssignAssetInput{
			AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Desk",
		})
		if err != nil {
			t.Fatalf("preview before scope revocation: %v", err)
		}
		actor.LocationScopes = nil

		_, err = serviceUnderTest.Assign(context.Background(), actor, service.AssignAssetInput{
			AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Desk", ResourceVersion: preview.ResourceVersion,
		})
		requireActionAIError(t, err, service.AIErrorCodeForbidden)
		assertAssetAssignmentWasNotWritten(t, f, asset.ID)
	})
}

func assertAssetAssignmentWasNotWritten(t *testing.T, f *assetActionFixture, assetID int64) {
	t.Helper()
	var asset model.ITAsset
	if err := f.db.First(&asset, assetID).Error; err != nil {
		t.Fatal(err)
	}
	if asset.Status != model.ITAssetStatusIdle || asset.PendingUserID != nil || asset.PendingDepartmentID != nil || asset.PendingLocation != "" {
		t.Fatalf("asset assignment was partially written: %#v", asset)
	}
	requireCounts(t, f.db, assetID, 0, 0, 0, 0)
}
