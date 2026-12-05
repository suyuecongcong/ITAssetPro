package service

import (
	"context"
	"testing"

	"ITAssetPro/internal/model"
)

func round3AssignableUserIDs(users []AssignableUser) map[string]bool {
	ids := make(map[string]bool, len(users))
	for _, user := range users {
		ids[user.ID] = true
	}
	return ids
}

func TestAIAssetQueryFixRound3PreservesNumericKeywordCompatibility(t *testing.T) {
	t.Run("normal/numeric username used as employee number remains searchable", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 3101, "round3-numeric-username")
		user := createAIQueryUser(t, db, 3111, "00123456", &inside.ID)
		actor := aiQueryActor(3199, model.RoleITEngineer)
		actor.DepartmentScopes = []int64{inside.ID}

		users, err := (&AIAssetQueryService{DB: db}).ListAssignableUsers(context.Background(), actor, "00123456", 20)
		if err != nil || len(users) != 1 || users[0].ID != "3111" || users[0].Username != user.Username {
			t.Fatalf("numeric username search=%#v err=%v", users, err)
		}
	})

	t.Run("normal/nonnumeric username search remains case insensitive", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 3201, "round3-text")
		user := createAIQueryUser(t, db, 3211, "CaseSensitiveAgent", &inside.ID)
		actor := aiQueryActor(3299, model.RoleITEngineer)
		actor.DepartmentScopes = []int64{inside.ID}

		users, err := (&AIAssetQueryService{DB: db}).ListAssignableUsers(context.Background(), actor, "sensitiveagent", 20)
		if err != nil || len(users) != 1 || users[0].ID != "3211" || users[0].Username != user.Username {
			t.Fatalf("nonnumeric username search=%#v err=%v", users, err)
		}
	})

	t.Run("boundary/partial numeric employee number remains searchable", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 3301, "round3-partial")
		user := createAIQueryUser(t, db, 3311, "employee-24680", &inside.ID)
		actor := aiQueryActor(3399, model.RoleITEngineer)
		actor.DepartmentScopes = []int64{inside.ID}

		users, err := (&AIAssetQueryService{DB: db}).ListAssignableUsers(context.Background(), actor, "468", 20)
		if err != nil || len(users) != 1 || users[0].ID != "3311" || users[0].Username != user.Username {
			t.Fatalf("partial numeric username search=%#v err=%v", users, err)
		}
	})

	t.Run("boundary/exact numeric ID remains searchable", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 3401, "round3-exact-id")
		user := createAIQueryUser(t, db, 3411, "exact-id-user", &inside.ID)
		actor := aiQueryActor(3499, model.RoleITEngineer)
		actor.DepartmentScopes = []int64{inside.ID}

		users, err := (&AIAssetQueryService{DB: db}).ListAssignableUsers(context.Background(), actor, "3411", 20)
		if err != nil || len(users) != 1 || users[0].ID != "3411" || users[0].Username != user.Username {
			t.Fatalf("exact ID search=%#v err=%v", users, err)
		}
	})

	t.Run("boundary/numeric keyword combines exact ID and username matches", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 3501, "round3-or")
		createAIQueryUser(t, db, 3511, "exact-primary-key", &inside.ID)
		createAIQueryUser(t, db, 3512, "employee-3511-west", &inside.ID)
		actor := aiQueryActor(3599, model.RoleITEngineer)
		actor.DepartmentScopes = []int64{inside.ID}

		users, err := (&AIAssetQueryService{DB: db}).ListAssignableUsers(context.Background(), actor, "3511", 20)
		ids := round3AssignableUserIDs(users)
		if err != nil || len(users) != 2 || !ids["3511"] || !ids["3512"] {
			t.Fatalf("numeric OR search=%#v err=%v", users, err)
		}
	})

	t.Run("error/exact numeric ID outside actor scope stays excluded", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 3601, "round3-inside")
		outside := createAIQueryDepartment(t, db, 3602, "round3-outside")
		createAIQueryUser(t, db, 3611, "inside-user", &inside.ID)
		createAIQueryUser(t, db, 3612, "outside-user", &outside.ID)
		actor := aiQueryActor(3699, model.RoleITEngineer)
		actor.DepartmentScopes = []int64{inside.ID}

		users, err := (&AIAssetQueryService{DB: db}).ListAssignableUsers(context.Background(), actor, "3612", 20)
		if err != nil || len(users) != 0 {
			t.Fatalf("out-of-scope exact ID search=%#v err=%v", users, err)
		}
	})

	t.Run("error/inactive numeric username stays excluded", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 3701, "round3-inactive")
		user := createAIQueryUser(t, db, 3711, "777700", &inside.ID)
		if err := db.Model(&model.User{}).Where("id = ?", user.ID).Update("status", model.UserStatusInactive).Error; err != nil {
			t.Fatalf("deactivate numeric user: %v", err)
		}
		actor := aiQueryActor(3799, model.RoleITEngineer)
		actor.DepartmentScopes = []int64{inside.ID}

		users, err := (&AIAssetQueryService{DB: db}).ListAssignableUsers(context.Background(), actor, "777700", 20)
		if err != nil || len(users) != 0 {
			t.Fatalf("inactive numeric username search=%#v err=%v", users, err)
		}
	})

	t.Run("error/overflowing numeric-looking keyword remains a safe text search", func(t *testing.T) {
		db := openAIQueryTestDB(t)
		inside := createAIQueryDepartment(t, db, 3801, "round3-overflow")
		user := createAIQueryUser(t, db, 3811, "employee-9223372036854775808", &inside.ID)
		actor := aiQueryActor(3899, model.RoleITEngineer)
		actor.DepartmentScopes = []int64{inside.ID}

		users, err := (&AIAssetQueryService{DB: db}).ListAssignableUsers(context.Background(), actor, "9223372036854775808", 20)
		if err != nil || len(users) != 1 || users[0].ID != "3811" || users[0].Username != user.Username {
			t.Fatalf("overflowing numeric keyword search=%#v err=%v", users, err)
		}
	})
}
