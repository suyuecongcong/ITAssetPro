package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
)

func TestStorageLocationResponsesSerializeRoleUserIDsAsStrings(t *testing.T) {
	locations := []model.PersonnelStorageLocation{
		{
			Name:       "同元",
			ParentName: "总部",
			Source:     model.StorageLocationSourceManual,
			RoleAssignments: map[string][]int64{
				model.RolePurchase: {2059080946593828900},
			},
		},
	}

	payload, err := json.Marshal(storageLocationResponses(locations))
	if err != nil {
		t.Fatalf("marshal response: %v", err)
	}

	if !json.Valid(payload) {
		t.Fatalf("response is not valid json: %s", payload)
	}
	if got := string(payload); !strings.Contains(got, `"role_assignments":{"purchase":["2059080946593828900"]}`) {
		t.Fatalf("expected role user ids to be serialized as strings, got %s", got)
	}
}

func TestUpdateSingleStorageLocationRolePersistsOnFirstRequest(t *testing.T) {
	db := storageLocationDeleteTestDB(t)
	if err := db.AutoMigrate(&model.User{}); err != nil {
		t.Fatal(err)
	}
	const userID int64 = 2059080946593828901
	if err := db.Create(&model.User{ID: userID, Username: "role-user", Role: model.RoleEmployee, Status: model.UserStatusActive}).Error; err != nil {
		t.Fatal(err)
	}
	// Historical IDs in other roles must not prevent updating this valid user.
	locations := []model.PersonnelStorageLocation{
		{Name: "总部-机房", ParentName: "总部", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{
			model.RolePurchase: {41}, model.RoleFinance: {42},
		}},
		{Name: "分部-仓库", ParentName: "分部", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{
			model.RoleITEngineer: {43},
		}},
	}
	if err := model.SavePersonnelStorageLocations(locations); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("user_id", userID); c.Set("role", model.RoleAdmin) })
	router.PUT("/api/storage-locations/:name/roles", NewUserHandler().UpdateStorageLocationRoles)
	w := httptest.NewRecorder()
	body := `{"role":"it_engineer","user_ids":["2059080946593828901"]}`
	request := httptest.NewRequest(http.MethodPut, "/api/storage-locations/"+url.PathEscape("总部-机房")+"/roles", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, request)
	var response storageLocationDeleteResponse
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || response.Code != 0 {
		t.Fatalf("first single-role save failed: %d %s", w.Code, w.Body.String())
	}
	locations[0].RoleAssignments[model.RoleITEngineer] = []int64{userID}
	var saved []model.PersonnelStorageLocation
	if err := model.GetJSONSetting(model.PersonnelStorageLocationSettingKey, &saved); err != nil {
		t.Fatal(err)
	}
	wantByName := make(map[string]model.PersonnelStorageLocation, len(locations))
	gotByName := make(map[string]model.PersonnelStorageLocation, len(saved))
	for _, location := range locations {
		wantByName[location.Name] = location
	}
	for _, location := range saved {
		gotByName[location.Name] = location
	}
	if !reflect.DeepEqual(gotByName, wantByName) {
		t.Fatalf("single-role save changed other assignments or locations: got %+v want %+v", gotByName, wantByName)
	}
	if !strings.Contains(string(response.Data), `"it_engineer":["2059080946593828901"]`) {
		t.Fatalf("response lost the exact assigned user ID: %s", response.Data)
	}
}
