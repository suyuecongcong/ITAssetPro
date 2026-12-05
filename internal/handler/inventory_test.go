package handler

import (
	"testing"

	"ITAssetPro/internal/model"
)

// TestCanCallerViewInventoryAssetMetadata_AdminRoles verifies that all three
// inventory-collaboration roles (admin / asset_admin / it_engineer) can see
// the full asset metadata block on /api/inventory/check-by-asset. This is the
// Go-level companion to the IDOR fix in commit 4df3775 — the per-role
// payload gating logic was previously only covered by E2E envelope-shape
// assertions, not here the function.
func TestCanCallerViewInventoryAssetMetadata_AdminRoles(t *testing.T) {
	ownerID := int64(5)
	cases := [][]string{
		{
			model.RoleAdmin,
		},
		{
			model.RoleAssetAdmin,
		},
		{
			model.RoleITEngineer,
		},
		{
			model.RoleAdmin, model.RoleEmployee,
		},
		{
			model.RoleAssetAdmin, model.RoleFinance, model.RoleITEngineer,
		},
		{
			model.RolePurchase, model.RoleAdmin, model.RoleEmployee,
		},
	}
	for _, roles := range cases {
		got := canCallerViewInventoryAssetMetadata(roles, 999 /* caller is not the owner */, &ownerID)
		if !got {
			t.Fatalf("expected metadata allowed for roles %v on a non-owner call", roles)
		}
	}
}

// TestCanCallerViewInventoryAssetMetadata_NonOwnerNoRole verifies that an
// authenticated caller who is not in any inventory-collaboration role AND
// is not the asset's responsible user receives the minimal {owned,
// asset_no} envelope (i.e. canViewAssetMetadata must be false).
func TestCanCallerViewInventoryAssetMetadata_NonOwnerNoRole(t *testing.T) {
	cases := []struct {
		name         string
		roles        []string
		callerUserID int64
		ownerID      int64
	}{
		{
			"plain_employee",
			[]string{model.RoleEmployee},
			100,
			5,
		},
		{
			"purchase_role_only",
			[]string{model.RolePurchase, model.RoleEmployee},
			100,
			5,
		},
		{
			"finance_role_only",
			[]string{model.RoleFinance, model.RoleEmployee},
			100,
			5,
		},
		{
			"empty_role_list",
			nil,
			100,
			5,
		},
		{
			"role_lookalike",
			[]string{"administrator"}, // not the canonical model.RoleAdmin
			100,
			5,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			owner := tc.ownerID
			got := canCallerViewInventoryAssetMetadata(tc.roles, tc.callerUserID, &owner)
			if got {
				t.Fatalf("expected metadata BLOCKED for roles %v when caller %d != owner %d",
					tc.roles, tc.callerUserID, tc.ownerID)
			}
		})
	}
}

// TestCanCallerViewInventoryAssetMetadata_OwnerSeesMetadata verifies that
// the asset's current responsible user can see the full metadata even if
// they hold no collaboration role. This is the correct-owner bypass.
func TestCanCallerViewInventoryAssetMetadata_OwnerSeesMetadata(t *testing.T) {
	owner := int64(42)
	roles := []string{model.RoleEmployee} // not in admin/asset_admin/it_engineer
	if !canCallerViewInventoryAssetMetadata(roles, 42, &owner) {
		t.Fatalf("asset's responsible user should see full metadata regardless of role list")
	}
}

// TestCanCallerViewInventoryAssetMetadata_NilResponsibleUserID verifies the
// defensive nil-check on the responsible_user_id pointer. A nil pointer
// must NOT panic and must NOT be treated as "anyone is the owner".
func TestCanCallerViewInventoryAssetMetadata_NilResponsibleUserID(t *testing.T) {
	roles := []string{model.RoleEmployee}
	got := canCallerViewInventoryAssetMetadata(roles, 100, nil)
	if got {
		t.Fatalf("expected nil responsible_user_id to deny metadata for non-privileged caller")
	}

	// Privileged role still wins regardless of nil pointer.
	roles = []string{model.RoleAssetAdmin}
	if !canCallerViewInventoryAssetMetadata(roles, 100, nil) {
		t.Fatalf("expected privileged role to bypass even when responsible_user_id is nil")
	}
}

// TestCanCallerViewInventoryAssetMetadata_OwnerOverrideOnSharedRole verifies
// that a caller who is the owner AND holds a non-collaboration role still
// sees the metadata (ownership is a sufficient condition).
func TestCanCallerViewInventoryAssetMetadata_OwnerOverrideOnSharedRole(t *testing.T) {
	owner := int64(77)
	roles := []string{model.RolePurchase} // not admin/asset_admin/it_engineer
	if !canCallerViewInventoryAssetMetadata(roles, 77, &owner) {
		t.Fatalf("owner should always see metadata, regardless of role list")
	}
}

// TestCanCallerViewInventoryAssetMetadata_EmptyRoles verifies the empty-roles
// edge case (a user who only ever had employee and is now stale).
func TestCanCallerViewInventoryAssetMetadata_EmptyRoles(t *testing.T) {
	owner := int64(5)
	if canCallerViewInventoryAssetMetadata(nil, 100, &owner) {
		t.Fatalf("expected empty roles + non-owner to deny metadata")
	}
	if !canCallerViewInventoryAssetMetadata(nil, 5, &owner) {
		t.Fatalf("expected empty roles + owner to allow metadata")
	}
}
