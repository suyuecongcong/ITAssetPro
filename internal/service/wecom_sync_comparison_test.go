package service

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"
)

func TestWeComSyncComparesCompanyMembersByIDWithoutExtraDirectoryPermission(t *testing.T) {
	client, owner, asset := setupWeComMemberSyncFixture(t)
	client.directoryErr = errors.New("48002: extra directory permission unavailable")
	members := []util.WeChatDetailUser{{UserID: "employee", Department: []int{8}, Status: 1}}
	for i := 1; i < 100; i++ {
		id := fmt.Sprintf("employee-%03d", i)
		user := model.User{ID: int64(1000 + i), Username: id, WxUserID: id, PasswordHash: "x", Status: model.UserStatusActive}
		if err := model.DB.Create(&user).Error; err != nil {
			t.Fatal(err)
		}
		if err := model.DB.Create(&model.WxUser{ID: int64(2000 + i), UserID: user.ID, WxUserID: id}).Error; err != nil {
			t.Fatal(err)
		}
		members = append(members, util.WeChatDetailUser{UserID: id, Department: []int{8}, Status: 1})
	}
	for step, tc := range []struct {
		members       []util.WeChatDetailUser
		wantNew       int
		wantEmployed  int64
		ownerDeparted bool
	}{
		{members, 0, 100, false},
		{members[1:], 0, 99, true},
		{append(append([]util.WeChatDetailUser{}, members[1:]...), util.WeChatDetailUser{UserID: "new-employee", Department: []int{9}, Status: 1}), 1, 100, true},
		{append(append([]util.WeChatDetailUser{}, members[2:]...), util.WeChatDetailUser{UserID: "new-employee", Department: []int{9}, Status: 1}, util.WeChatDetailUser{UserID: "another-new-employee", Department: []int{8}, Status: 1}), 1, 100, true},
	} {
		client.members[8], client.members[9] = nil, nil
		for _, member := range tc.members {
			department := member.Department[0]
			client.members[department] = append(client.members[department], member)
		}
		result, err := syncWeComUsersWithClient(client, 1, true, model.RoleEmployee, model.UserStatusActive)
		if err != nil {
			t.Fatalf("step %d: successful company read unexpectedly requires another API: %v", step, err)
		}
		if result.Synced != tc.wantNew || client.directoryCalls != 0 {
			t.Fatalf("step %d: new=%d, extra directory calls=%d", step, result.Synced, client.directoryCalls)
		}
		var employed int64
		if err := model.DB.Model(&model.User{}).Where("wecom_departed_at IS NULL AND wx_user_id <> ''").Count(&employed).Error; err != nil {
			t.Fatal(err)
		}
		if employed != tc.wantEmployed {
			t.Fatalf("step %d: employed=%d, want %d", step, employed, tc.wantEmployed)
		}
		owner = model.User{ID: owner.ID}
		if err := model.DB.First(&owner, owner.ID).Error; err != nil || (owner.WeComDepartedAt != nil) != tc.ownerDeparted || owner.Status != model.UserStatusActive {
			t.Fatalf("step %d: retained owner departure=%v, error=%v", step, owner.WeComDepartedAt, err)
		}
	}
	var removed model.User
	if err := model.DB.Unscoped().Where("username = ?", "employee-001").First(&removed).Error; err != nil || !removed.DeletedAt.Valid || removed.WeComDepartedAt == nil {
		t.Fatalf("equal-size replacement did not detect the missing identity: %v", err)
	}
	if err := model.DB.First(&asset, asset.ID).Error; err != nil || asset.ResponsibleUserID == nil || *asset.ResponsibleUserID != owner.ID {
		t.Fatalf("departure changed device ownership: %v", err)
	}
}

func TestWeComSyncPartialScopeDoesNotInferDepartures(t *testing.T) {
	for _, scope := range []struct {
		department int
		children   bool
	}{
		{1, false},
		{8, true},
	} {
		t.Run(fmt.Sprintf("department-%d-children-%t", scope.department, scope.children), func(t *testing.T) {
			client, owner, _ := setupWeComMemberSyncFixture(t)
			client.directoryErr = errors.New("extra directory API must not be required")
			if _, err := syncWeComUsersWithClient(client, scope.department, scope.children, model.RoleEmployee, model.UserStatusActive); err != nil {
				t.Fatal(err)
			}
			if err := model.DB.First(&owner, owner.ID).Error; err != nil || owner.WeComDepartedAt != nil {
				t.Fatalf("partial department read marked a missing employee departed: %v", err)
			}
			if client.directoryCalls != 0 {
				t.Fatal("partial sync called the extra directory endpoint")
			}
		})
	}
}

func TestWeComSyncRejectsIncompleteCompanyReadBeforeInferringDepartures(t *testing.T) {
	for _, failure := range []string{"missing root department", "invalid department identity", "member without identity"} {
		t.Run(failure, func(t *testing.T) {
			client, owner, _ := setupWeComMemberSyncFixture(t)
			if failure == "missing root department" {
				client.departments = client.departments[1:]
			} else if failure == "invalid department identity" {
				client.departments = append(client.departments, util.WeChatDepartment{})
			} else {
				client.members[8] = []util.WeChatDetailUser{{Name: "missing user ID", Department: []int{8}}}
			}
			if _, err := syncWeComUsersWithClient(client, 1, true, model.RoleEmployee, model.UserStatusActive); err == nil {
				t.Fatal("incomplete company read was treated as successful")
			}
			if err := model.DB.First(&owner, owner.ID).Error; err != nil || owner.WeComDepartedAt != nil {
				t.Fatalf("incomplete response changed an employee's employment: %v", err)
			}
		})
	}
}

func TestWeComSyncPreservesEmployeesImportedAfterComparisonStarted(t *testing.T) {
	client, _, _ := setupWeComMemberSyncFixture(t)
	client.members[8] = []util.WeChatDetailUser{{UserID: "employee", Department: []int{8}, Status: 1}}
	newcomer := model.User{ID: 303, Username: "newcomer", WxUserID: "newcomer", PasswordHash: "x", Status: model.UserStatusActive}
	imported := false
	client.afterRead = func(departmentID int) {
		if departmentID != 9 {
			return
		}
		if err := model.DB.Create(&newcomer).Error; err != nil {
			t.Fatal(err)
		}
		if err := model.DB.Create(&model.WxUser{ID: 403, UserID: newcomer.ID, WxUserID: newcomer.WxUserID}).Error; err != nil {
			t.Fatal(err)
		}
		imported = true
	}
	if _, err := syncWeComUsersWithClient(client, 1, true, model.RoleEmployee, model.UserStatusActive); err != nil {
		t.Fatal(err)
	}
	if !imported {
		t.Fatal("fixture did not import the employee during the remote read")
	}
	if err := model.DB.First(&newcomer, newcomer.ID).Error; err != nil || newcomer.WeComDepartedAt != nil {
		t.Fatalf("an employee imported after the comparison started was marked departed or deleted: %v", err)
	}
}

func TestWeComSyncSerializesCompanyAndScopedEmploymentUpdates(t *testing.T) {
	company, owner, _ := setupWeComMemberSyncFixture(t)
	scoped := &weComSyncFixtureClient{
		departments: company.departments,
		members: map[int][]util.WeChatDetailUser{
			8: {{UserID: "employee", Department: []int{8}, Status: 1}},
		},
	}
	atLastDepartment := make(chan struct{})
	releaseCompany := make(chan struct{})
	var release sync.Once
	company.afterRead = func(id int) {
		if id == 9 {
			close(atLastDepartment)
			<-releaseCompany
		}
	}
	companyDone := make(chan error, 1)
	go func() {
		_, err := syncWeComUsersWithClient(company, 1, true, model.RoleEmployee, model.UserStatusActive)
		companyDone <- err
	}()
	<-atLastDepartment
	// A queued scoped run must observe the company run's completed departure, then clear it.
	// The timer releases the simulated remote read if the scoped run correctly waits its turn.
	timer := time.AfterFunc(500*time.Millisecond, func() { release.Do(func() { close(releaseCompany) }) })
	_, scopedErr := syncWeComUsersWithClient(scoped, 8, false, model.RoleEmployee, model.UserStatusActive)
	release.Do(func() { close(releaseCompany) })
	timer.Stop()
	companyErr := <-companyDone
	if companyErr != nil || scopedErr != nil {
		t.Fatalf("company sync error=%v, scoped sync error=%v", companyErr, scopedErr)
	}
	owner = model.User{ID: owner.ID}
	if err := model.DB.First(&owner, owner.ID).Error; err != nil || owner.WeComDepartedAt != nil {
		t.Fatalf("older company run overwrote the later present-member update: %v", err)
	}
}
