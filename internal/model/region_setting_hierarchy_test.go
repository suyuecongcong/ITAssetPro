package model

import "testing"

func TestEffectiveStorageLocationForRoleUsesNearestConfiguredAncestor(t *testing.T) {
	locations := []PersonnelStorageLocation{
		{Name: "总部", Source: StorageLocationSourceManual, RoleAssignments: map[string][]int64{RoleAssetAdmin: {1}}},
		{Name: "总部-仓库A", ParentName: "总部", Source: StorageLocationSourceManual},
		{Name: "总部-仓库A-货架1", ParentName: "总部-仓库A", Source: StorageLocationSourceManual, RoleAssignments: map[string][]int64{RoleAssetAdmin: {2}}},
	}

	got, ok := effectiveStorageLocationForRole(locations, "总部-仓库A", RoleAssetAdmin)
	if !ok || got.Name != "总部" {
		t.Fatalf("expected child without role to inherit from root, got %#v ok=%v", got, ok)
	}

	got, ok = effectiveStorageLocationForRole(locations, "总部-仓库A-货架1", RoleAssetAdmin)
	if !ok || got.Name != "总部-仓库A-货架1" {
		t.Fatalf("expected nearest configured child to win, got %#v ok=%v", got, ok)
	}
}

func TestBreakStorageLocationParentCyclesKeepsAtLeastOneRoot(t *testing.T) {
	locations := breakStorageLocationParentCycles([]PersonnelStorageLocation{
		{Name: "北京", ParentName: "成都", Source: StorageLocationSourceManual},
		{Name: "成都", ParentName: "北京", Source: StorageLocationSourceManual},
	})

	roots := 0
	for _, location := range locations {
		if location.ParentName == "" {
			roots++
		}
	}
	if roots == 0 {
		t.Fatalf("expected cycle breaker to create at least one root, got %#v", locations)
	}
}
