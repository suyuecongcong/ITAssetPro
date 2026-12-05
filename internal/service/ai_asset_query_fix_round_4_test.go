package service

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"ITAssetPro/internal/model"
)

func round4AssignableUserIDs(users []AssignableUser) []string {
	ids := make([]string, 0, len(users))
	for _, user := range users {
		ids = append(ids, user.ID)
	}
	return ids
}

func requireRound4AssignableUserIDs(t *testing.T, users []AssignableUser, want []string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("ListAssignableUsers error = %v", err)
	}
	if got := round4AssignableUserIDs(users); !reflect.DeepEqual(got, want) {
		t.Fatalf("assignable user IDs = %v, want %v; users=%#v", got, want, users)
	}
}

func TestAIAssetQueryFixRound4ExactIDSurvivesLimit(t *testing.T) {
	t.Run("normal/limit two keeps exact ID ahead of two earlier fuzzy matches", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 4100, "round4-limit-two")
		createAIQueryUser(t, db, 4101, "zz-exact-id", &inside.ID)
		createAIQueryUser(t, db, 4102, "aa-4101-fuzzy", &inside.ID)
		createAIQueryUser(t, db, 4103, "ab-4101-fuzzy", &inside.ID)
		actor := aiQueryActor(4199, model.RoleITEngineer)
		actor.DepartmentScopes = []int64{inside.ID}

		users, err := (&AIAssetQueryService{DB: db}).ListAssignableUsers(context.Background(), actor, "4101", 2)
		requireRound4AssignableUserIDs(t, users, []string{"4101", "4102"}, err)
	})

	t.Run("normal/limit one keeps exact ID authorized through department assignment", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 4200, "round4-limit-one")
		outside := createAIQueryDepartment(t, db, 4209, "round4-limit-one-outside")
		createAIQueryUser(t, db, 4201, "zz-assigned-exact-id", &outside.ID)
		createAIQueryUser(t, db, 4202, "aa-4201-fuzzy", &inside.ID)
		if err := db.Create(&model.UserDepartmentAssignment{UserID: 4201, DepartmentID: inside.ID}).Error; err != nil {
			t.Fatalf("create exact-user department assignment: %v", err)
		}
		actor := aiQueryActor(4299, model.RoleITEngineer)
		actor.DepartmentScopes = []int64{inside.ID}

		users, err := (&AIAssetQueryService{DB: db}).ListAssignableUsers(context.Background(), actor, "4201", 1)
		requireRound4AssignableUserIDs(t, users, []string{"4201"}, err)
	})

	t.Run("boundary/no exact ID keeps fuzzy stable order and public limit", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 4300, "round4-no-exact")
		createAIQueryUser(t, db, 4311, "aa-4309-fuzzy", &inside.ID)
		createAIQueryUser(t, db, 4312, "ab-4309-fuzzy", &inside.ID)
		createAIQueryUser(t, db, 4313, "ac-4309-fuzzy", &inside.ID)
		actor := aiQueryActor(4399, model.RoleITEngineer)
		actor.DepartmentScopes = []int64{inside.ID}

		users, err := (&AIAssetQueryService{DB: db}).ListAssignableUsers(context.Background(), actor, "4309", 2)
		requireRound4AssignableUserIDs(t, users, []string{"4311", "4312"}, err)
	})

	t.Run("boundary/exact row matching fuzzily is returned once", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 4400, "round4-dedup")
		createAIQueryUser(t, db, 4401, "zz-employee-4401", &inside.ID)
		createAIQueryUser(t, db, 4402, "aa-4401-fuzzy", &inside.ID)
		actor := aiQueryActor(4499, model.RoleITEngineer)
		actor.DepartmentScopes = []int64{inside.ID}

		users, err := (&AIAssetQueryService{DB: db}).ListAssignableUsers(context.Background(), actor, "4401", 2)
		requireRound4AssignableUserIDs(t, users, []string{"4401", "4402"}, err)
	})

	t.Run("boundary/zero limit defaults to twenty and still keeps exact ID", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 4500, "round4-zero-limit")
		createAIQueryUser(t, db, 4501, "zz-exact-id", &inside.ID)
		for i := int64(2); i <= 21; i++ {
			createAIQueryUser(t, db, 4500+i, fmt.Sprintf("aa-4501-fuzzy-%02d", i), &inside.ID)
		}
		actor := aiQueryActor(4599, model.RoleITEngineer)
		actor.DepartmentScopes = []int64{inside.ID}

		users, err := (&AIAssetQueryService{DB: db}).ListAssignableUsers(context.Background(), actor, "4501", 0)
		if err != nil {
			t.Fatalf("ListAssignableUsers error = %v", err)
		}
		if len(users) != 20 || users[0].ID != "4501" {
			t.Fatalf("zero-limit users = %#v, want 20 rows with exact ID first", users)
		}
		seenExact := 0
		for _, user := range users {
			if user.ID == "4501" {
				seenExact++
			}
		}
		if seenExact != 1 {
			t.Fatalf("exact ID occurrence count = %d, want 1; users=%#v", seenExact, users)
		}
	})

	t.Run("error/out of scope exact ID cannot displace authorized fuzzy match", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 4600, "round4-inside")
		outside := createAIQueryDepartment(t, db, 4609, "round4-outside")
		createAIQueryUser(t, db, 4601, "aa-4602-authorized-fuzzy", &inside.ID)
		createAIQueryUser(t, db, 4602, "zz-out-of-scope-exact", &outside.ID)
		actor := aiQueryActor(4699, model.RoleITEngineer)
		actor.DepartmentScopes = []int64{inside.ID}

		users, err := (&AIAssetQueryService{DB: db}).ListAssignableUsers(context.Background(), actor, "4602", 1)
		requireRound4AssignableUserIDs(t, users, []string{"4601"}, err)
	})

	t.Run("error/inactive exact ID cannot displace active fuzzy match", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 4700, "round4-inactive")
		createAIQueryUser(t, db, 4701, "zz-inactive-exact", &inside.ID)
		createAIQueryUser(t, db, 4702, "aa-4701-active-fuzzy", &inside.ID)
		if err := db.Model(&model.User{}).Where("id = ?", 4701).Update("status", model.UserStatusInactive).Error; err != nil {
			t.Fatalf("deactivate exact-ID user: %v", err)
		}
		actor := aiQueryActor(4799, model.RoleITEngineer)
		actor.DepartmentScopes = []int64{inside.ID}

		users, err := (&AIAssetQueryService{DB: db}).ListAssignableUsers(context.Background(), actor, "4701", 1)
		requireRound4AssignableUserIDs(t, users, []string{"4702"}, err)
	})

	t.Run("error/negative limit remains invalid", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 4800, "round4-negative-limit")
		createAIQueryUser(t, db, 4801, "negative-limit-user", &inside.ID)
		actor := aiQueryActor(4899, model.RoleITEngineer)
		actor.DepartmentScopes = []int64{inside.ID}

		users, err := (&AIAssetQueryService{DB: db}).ListAssignableUsers(context.Background(), actor, "4801", -1)
		if users != nil {
			t.Fatalf("users = %#v, want nil on invalid limit", users)
		}
		requireAIQueryError(t, err, AIErrorCodeInvalidArgument)
	})

	t.Run("error/nonnumeric keyword retains case insensitive fuzzy compatibility", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 4900, "round4-nonnumeric")
		createAIQueryUser(t, db, 4901, "ZuluAgent", &inside.ID)
		createAIQueryUser(t, db, 4902, "alphaagent", &inside.ID)
		createAIQueryUser(t, db, 4903, "BetaAgent", &inside.ID)
		actor := aiQueryActor(4999, model.RoleITEngineer)
		actor.DepartmentScopes = []int64{inside.ID}

		users, err := (&AIAssetQueryService{DB: db}).ListAssignableUsers(context.Background(), actor, "AGENT", 2)
		requireRound4AssignableUserIDs(t, users, []string{"4902", "4903"}, err)
	})
}
