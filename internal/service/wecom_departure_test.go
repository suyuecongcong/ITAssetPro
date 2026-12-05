package service

import (
	"testing"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"
)

func TestWeComDepartureComparison(t *testing.T) {
	for _, tc := range []struct {
		name         string
		active       map[string]bool
		complete     bool
		wantDeparted bool
	}{
		{"complete company list missing employee retains equipment owner", map[string]bool{"someone-else": true}, true, true},
		{"department move remains present in company list", map[string]bool{"Employee": true}, true, false},
		{"partial or failed read preserves missing employee", nil, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setupWeComSyncTestDB(t)
			user := model.User{ID: 501, Username: "employee", WxUserID: "employee", PasswordHash: "x", Status: model.UserStatusActive, Role: model.RoleEmployee}
			if err := model.DB.Create(&user).Error; err != nil {
				t.Fatal(err)
			}
			if err := model.DB.Create(&model.WxUser{ID: 601, UserID: user.ID, WxUserID: "employee"}).Error; err != nil {
				t.Fatal(err)
			}
			asset := model.ITAsset{AssetNo: "DEPARTURE-1", Name: "电脑", Category: model.CategoryNB, Status: model.ITAssetStatusInUse, ResponsibleUserID: &user.ID}
			if err := model.DB.Create(&asset).Error; err != nil {
				t.Fatal(err)
			}
			baseline := []model.WxUser{{UserID: user.ID, WxUserID: "employee"}}
			if _, _, err := syncWeComDepartures(tc.active, nil, tc.complete, baseline); err != nil {
				t.Fatal(err)
			}
			if err := model.DB.First(&user, user.ID).Error; err != nil {
				t.Fatal(err)
			}
			if (user.WeComDepartedAt != nil) != tc.wantDeparted {
				t.Fatalf("departure=%v, want %v", user.WeComDepartedAt, tc.wantDeparted)
			}
			if user.Status != model.UserStatusActive {
				t.Fatalf("account status changed: %s", user.Status)
			}
			if err := model.DB.First(&asset, asset.ID).Error; err != nil {
				t.Fatal(err)
			}
			if asset.ResponsibleUserID == nil || *asset.ResponsibleUserID != user.ID {
				t.Fatal("ownership lost")
			}
			if tc.wantDeparted {
				first := *user.WeComDepartedAt
				if _, _, err := syncWeComDepartures(tc.active, nil, tc.complete, baseline); err != nil {
					t.Fatal(err)
				}
				if err := model.DB.First(&user, user.ID).Error; err != nil {
					t.Fatal(err)
				}
				if !user.WeComDepartedAt.Equal(first) {
					t.Fatal("repeated sync changed departure date")
				}
				dept := 8
				member := util.WeChatDetailUser{UserID: "employee", Name: "重新入职", Department: []int{8}}
				if _, _, err := syncWeComMemberUser(member, "employee", &dept, "研发部", "[8]", model.RoleEmployee, model.UserStatusActive); err != nil {
					t.Fatal(err)
				}
				user = model.User{ID: user.ID}
				if err := model.DB.First(&user, user.ID).Error; err != nil {
					t.Fatal(err)
				}
				if user.WeComDepartedAt != nil {
					t.Fatal("rejoined employee still marked departed")
				}
			}
		})
	}
}

func TestWeComScopedComparisonProtectsMissingUsersWithoutEquipment(t *testing.T) {
	setupWeComSyncTestDB(t)
	user := model.User{ID: 502, Username: "moved", PasswordHash: "x", Status: model.UserStatusActive}
	if err := model.DB.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if err := model.DB.Create(&model.WxUser{ID: 602, UserID: user.ID, WxUserID: "moved"}).Error; err != nil {
		t.Fatal(err)
	}
	_, _, err := syncWeComDepartures(map[string]bool{}, nil, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.DB.First(&user, user.ID).Error; err != nil {
		t.Fatalf("user deleted without confirmed absence: %v", err)
	}
}
