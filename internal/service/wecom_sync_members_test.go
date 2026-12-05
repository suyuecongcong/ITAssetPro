package service

import (
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"
)

// Only the remote directory is replaced; user, membership and asset writes use the real database.
type weComSyncFixtureClient struct {
	departments    []util.WeChatDepartment
	members        map[int][]util.WeChatDetailUser
	memberErrors   map[int]error
	directory      map[string]bool
	directoryErr   error
	directoryCalls int
	afterRead      func(int)
}

func (c *weComSyncFixtureClient) GetDepartmentList(int) (*util.DepartmentListResponse, error) {
	return &util.DepartmentListResponse{Department: c.departments}, nil
}

func (c *weComSyncFixtureClient) GetDepartmentDetailList(id int) (*util.UserDetailListResponse, error) {
	if err := c.memberErrors[id]; err != nil {
		return nil, err
	}
	members := c.members[id]
	if members == nil {
		members = []util.WeChatDetailUser{}
	}
	if c.afterRead != nil {
		c.afterRead(id)
	}
	return &util.UserDetailListResponse{UserList: members}, nil
}

func (c *weComSyncFixtureClient) GetAllUserIDs() (map[string]bool, error) {
	c.directoryCalls++
	return c.directory, c.directoryErr
}

func weComMemberFromJSON(t *testing.T, raw string) util.WeChatDetailUser {
	t.Helper()
	var member util.WeChatDetailUser
	if err := json.Unmarshal([]byte(raw), &member); err != nil {
		t.Fatal(err)
	}
	return member
}

func setupWeComMemberSyncFixture(t *testing.T) (*weComSyncFixtureClient, model.User, model.ITAsset) {
	t.Helper()
	setupWeComSyncTestDB(t)
	if err := model.DB.AutoMigrate(&model.Department{}, &model.WxDepartment{}, &model.UserDepartmentAssignment{}); err != nil {
		t.Fatal(err)
	}
	departments := []model.Department{
		{ID: 101, Name: "研发部", Code: "QYWX-8"},
		{ID: 102, Name: "运维部", Code: "QYWX-9"},
	}
	if err := model.DB.Create(&departments).Error; err != nil {
		t.Fatal(err)
	}
	oldDepartmentID := int64(101)
	user := model.User{ID: 301, Username: "employee", WxUserID: "employee", RealName: "测试员工", Status: model.UserStatusActive, DepartmentID: &oldDepartmentID}
	if err := model.DB.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if err := model.DB.Create(&model.WxUser{ID: 401, UserID: user.ID, WxUserID: "employee"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := model.AddUserToDepartment(user.ID, oldDepartmentID); err != nil {
		t.Fatal(err)
	}
	asset := model.ITAsset{AssetNo: "SYNC-NB-1", Category: model.CategoryNB, Status: model.ITAssetStatusInUse, ResponsibleUserID: &user.ID, ResponsibleDepartmentID: &oldDepartmentID, PendingUserID: &user.ID, PendingDepartmentID: &oldDepartmentID}
	if err := model.DB.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	client := &weComSyncFixtureClient{
		departments: []util.WeChatDepartment{{ID: 1, Name: "公司"}, {ID: 8, Name: "研发部", ParentID: 1}, {ID: 9, Name: "运维部", ParentID: 1}},
		members:     make(map[int][]util.WeChatDetailUser),
		directory:   map[string]bool{"employee": true},
	}
	return client, user, asset
}

func TestWeComSyncUsesExplicitPrimaryDepartmentAndReconcilesAssets(t *testing.T) {
	client, user, asset := setupWeComMemberSyncFixture(t)
	for _, tc := range []struct {
		payload     string
		wantPrimary int64
		wantWxID    int
		wantName    string
		wantIDs     []int64
	}{
		{`{"userid":"employee","name":"测试员工","department":[8,9],"main_department":9,"status":1}`, 102, 9, "公司/运维部", []int64{101, 102}},
		{`{"userid":"employee","name":"测试员工","department":[8,9],"main_department":8,"status":1}`, 101, 8, "公司/研发部", []int64{101, 102}},
		{`{"userid":"employee","name":"测试员工","department":[9,8],"status":1}`, 102, 9, "公司/运维部", []int64{101, 102}},
		{`{"userid":"employee","name":"测试员工","department":[9],"main_department":9,"status":1}`, 102, 9, "公司/运维部", []int64{102}},
	} {
		member := weComMemberFromJSON(t, tc.payload)
		client.members[8] = []util.WeChatDetailUser{member}
		client.members[9] = []util.WeChatDetailUser{member}
		if _, err := syncWeComUsersWithClient(client, 1, true, model.RoleEmployee, model.UserStatusActive); err != nil {
			t.Fatal(err)
		}
		user = model.User{ID: user.ID}
		if err := model.DB.First(&user, user.ID).Error; err != nil {
			t.Fatal(err)
		}
		if user.DepartmentID == nil || *user.DepartmentID != tc.wantPrimary || user.WxDepartmentID == nil || *user.WxDepartmentID != tc.wantWxID || user.WxDeptName != tc.wantName {
			t.Fatalf("primary local=%v WeCom=%v name=%q, want %d/%d/%s", user.DepartmentID, user.WxDepartmentID, user.WxDeptName, tc.wantPrimary, tc.wantWxID, tc.wantName)
		}
		var ids []int64
		if err := model.DB.Model(&model.UserDepartmentAssignment{}).Where("user_id = ?", user.ID).Order("department_id").Pluck("department_id", &ids).Error; err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(ids, tc.wantIDs) {
			t.Fatalf("memberships=%v, want %v", ids, tc.wantIDs)
		}
		if err := model.DB.First(&asset, asset.ID).Error; err != nil {
			t.Fatal(err)
		}
		if asset.ResponsibleDepartmentID == nil || *asset.ResponsibleDepartmentID != tc.wantPrimary || asset.PendingDepartmentID == nil || *asset.PendingDepartmentID != tc.wantPrimary {
			t.Fatalf("asset departments did not follow primary change: %#v", asset)
		}
	}
}

func TestWeComSyncRecognizesExplicitExitInDepartmentResponse(t *testing.T) {
	client, user, asset := setupWeComMemberSyncFixture(t)
	client.members[8] = []util.WeChatDetailUser{weComMemberFromJSON(t, `{"userid":"employee","department":[8],"main_department":8,"status":5}`)}
	for i := 0; i < 2; i++ {
		if _, err := syncWeComUsersWithClient(client, 1, true, model.RoleEmployee, model.UserStatusActive); err != nil {
			t.Fatal(err)
		}
		previous := user.WeComDepartedAt
		user = model.User{ID: user.ID}
		if err := model.DB.First(&user, user.ID).Error; err != nil {
			t.Fatal(err)
		}
		if user.WeComDepartedAt == nil || user.Status != model.UserStatusActive {
			t.Fatalf("explicitly exited owner was not retained with a departure marker: %#v", user)
		}
		if previous != nil && !previous.Equal(*user.WeComDepartedAt) {
			t.Fatal("repeated sync reset the departure date")
		}
	}
	if err := model.DB.First(&asset, asset.ID).Error; err != nil || asset.ResponsibleUserID == nil || *asset.ResponsibleUserID != user.ID {
		t.Fatalf("departure changed asset ownership: %v", err)
	}
}

func TestWeComSyncComparesMissingMembersIndependentlyOfExtraDirectoryPermission(t *testing.T) {
	for _, tc := range []struct {
		name      string
		directory map[string]bool
		err       error
	}{
		{"verification unavailable", nil, errors.New("contact permission denied")},
		{"directory still lists exited member", map[string]bool{"employee": true, "outside-scope": true}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client, user, _ := setupWeComMemberSyncFixture(t)
			other := model.User{ID: 302, Username: "outside-scope", WxUserID: "outside-scope", Status: model.UserStatusActive}
			if err := model.DB.Create(&other).Error; err != nil {
				t.Fatal(err)
			}
			if err := model.DB.Create(&model.WxUser{ID: 402, UserID: other.ID, WxUserID: other.WxUserID}).Error; err != nil {
				t.Fatal(err)
			}
			client.members[8] = []util.WeChatDetailUser{weComMemberFromJSON(t, `{"userid":"employee","department":[8],"status":5}`)}
			client.directory, client.directoryErr = tc.directory, tc.err
			_, err := syncWeComUsersWithClient(client, 1, true, model.RoleEmployee, model.UserStatusActive)
			if err != nil || client.directoryCalls != 0 {
				t.Fatalf("unexpected extra directory dependency: error=%v, calls=%d", err, client.directoryCalls)
			}
			user = model.User{ID: user.ID}
			if err := model.DB.First(&user, user.ID).Error; err != nil || user.WeComDepartedAt == nil {
				t.Fatalf("confirmed exit was lost during directory verification: %v", err)
			}
			if err := model.DB.Unscoped().First(&other, other.ID).Error; err != nil || other.WeComDepartedAt == nil || !other.DeletedAt.Valid {
				t.Fatalf("complete company comparison did not process missing employee: %v", err)
			}
		})
	}
}

func TestWeComSyncKeepsConfirmedExitAfterLaterSyncError(t *testing.T) {
	for _, failure := range []string{"department fetch", "department mapping"} {
		t.Run(failure, func(t *testing.T) {
			client, user, _ := setupWeComMemberSyncFixture(t)
			outside := model.User{ID: 302, Username: "outside", WxUserID: "outside", Status: model.UserStatusActive}
			if err := model.DB.Create(&outside).Error; err != nil {
				t.Fatal(err)
			}
			if err := model.DB.Create(&model.WxUser{ID: 402, UserID: outside.ID, WxUserID: outside.WxUserID}).Error; err != nil {
				t.Fatal(err)
			}
			client.members[8] = []util.WeChatDetailUser{weComMemberFromJSON(t, `{"userid":"employee","department":[8],"status":5}`)}
			if failure == "department fetch" {
				client.memberErrors = map[int]error{9: errors.New("sync blocked")}
			} else {
				if err := model.DB.Exec(`CREATE TRIGGER fail_other_membership BEFORE INSERT ON user_department_assignments WHEN NEW.user_id = 302 BEGIN SELECT RAISE(ABORT, 'sync blocked'); END`).Error; err != nil {
					t.Fatal(err)
				}
				client.members[9] = []util.WeChatDetailUser{{UserID: "outside", Department: []int{9}, Status: 1}}
			}
			_, err := syncWeComUsersWithClient(client, 1, true, model.RoleEmployee, model.UserStatusActive)
			if err == nil || !strings.Contains(err.Error(), "sync blocked") {
				t.Fatalf("sync error=%v, want injected failure", err)
			}
			user = model.User{ID: user.ID}
			if err := model.DB.First(&user, user.ID).Error; err != nil || user.WeComDepartedAt == nil {
				t.Fatalf("confirmed exit lost after later error: %v", err)
			}
			if err := model.DB.First(&outside, outside.ID).Error; err != nil || outside.WeComDepartedAt != nil {
				t.Fatalf("other employee incorrectly marked departed or deleted: %v", err)
			}
			if client.directoryCalls != 0 {
				t.Fatal("incomplete department sync attempted absence verification")
			}
		})
	}
}

func TestWeComSyncExplicitExitTakesPrecedenceOverDuplicatePresentMember(t *testing.T) {
	for _, statuses := range [][2]int{{1, 5}, {5, 1}} {
		t.Run(strconv.Itoa(statuses[0])+" then "+strconv.Itoa(statuses[1]), func(t *testing.T) {
			client, user, _ := setupWeComMemberSyncFixture(t)
			client.members[8] = []util.WeChatDetailUser{{UserID: "employee", Department: []int{8, 9}, Status: statuses[0]}}
			client.members[9] = []util.WeChatDetailUser{{UserID: "employee", Department: []int{8, 9}, Status: statuses[1]}}
			if _, err := syncWeComUsersWithClient(client, 1, true, model.RoleEmployee, model.UserStatusActive); err != nil {
				t.Fatal(err)
			}
			user = model.User{ID: user.ID}
			if err := model.DB.First(&user, user.ID).Error; err != nil || user.WeComDepartedAt == nil {
				t.Fatalf("duplicate present response hid a confirmed exit: %v", err)
			}
		})
	}
}

func TestWeComSyncPresentMemberClearsDepartureWithoutTreatingDisabledAsExit(t *testing.T) {
	for _, status := range []int{1, 2, 4} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			client, user, _ := setupWeComMemberSyncFixture(t)
			now := time.Now()
			if err := model.DB.Model(&user).Update("wecom_departed_at", now).Error; err != nil {
				t.Fatal(err)
			}
			client.members[8] = []util.WeChatDetailUser{{UserID: "employee", Department: []int{8}, Status: status}}
			if _, err := syncWeComUsersWithClient(client, 1, true, model.RoleEmployee, model.UserStatusActive); err != nil {
				t.Fatal(err)
			}
			user = model.User{ID: user.ID}
			if err := model.DB.First(&user, user.ID).Error; err != nil || user.WeComDepartedAt != nil {
				t.Fatalf("present employee still marked departed: %v", err)
			}
		})
	}
}
