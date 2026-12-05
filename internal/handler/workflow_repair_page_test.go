package handler

import (
	"bytes"
	"html/template"
	"strings"
	"testing"

	"ITAssetPro/internal/model"
	"ITAssetPro/web"
)

func TestWorkflowRepairPageRendersCompleteActionForm(t *testing.T) {
	tmpl, err := template.New("repair-page-stubs").Parse(`
		{{define "_nav"}}{{end}}
		{{define "_scripts"}}{{end}}
	`)
	if err != nil {
		t.Fatalf("parse template stubs: %v", err)
	}
	if _, err := tmpl.ParseFS(web.FS, "templates/workflow/workflow_repair.html"); err != nil {
		t.Fatalf("parse repair template: %v", err)
	}

	workflow := &model.WorkflowInstance{
		ID:          "20260427165300000001",
		CurrentStep: 2,
	}
	fullAsset := &model.ITAsset{
		AssetNo: "TY-DZ-603",
		Name:    "Latitude 5531",
		Status:  model.ITAssetStatusMaintenance,
		Specifications: model.Specifications{
			CPU:     "Core i7",
			Memory:  "32 GB",
			Storage: "1 TB SSD",
			GPU:     "RTX Test",
		},
	}
	emptySpecsAsset := &model.ITAsset{
		AssetNo: "TY-DZ-EMPTY",
		Name:    "Empty Specs",
		Status:  model.ITAssetStatusMaintenance,
	}
	repair := &model.ITRepairOrder{
		Applicant: &model.User{RealName: "Applicant"},
	}

	tests := []struct {
		name            string
		asset           any
		workflow        any
		repair          any
		requestCategory any
		wantError       bool
		wantContains    []string
	}{
		{
			name:            "normal repair renders specifications and actions",
			asset:           fullAsset,
			workflow:        workflow,
			repair:          repair,
			requestCategory: model.ITRepairCategoryRepair,
			wantContains:    []string{"TY-DZ-603", "Core i7", "32 GB", "1 TB SSD", "RTX Test", `id="repairReject"`, `id="repairSubmit"`},
		},
		{
			name:            "normal upgrade renders prefilled specifications and actions",
			asset:           fullAsset,
			workflow:        workflow,
			repair:          repair,
			requestCategory: model.ITRepairCategoryUpgrade,
			wantContains:    []string{"扩容申请", `value="Core i7"`, `value="32 GB"`, `value="1 TB SSD"`, `value="RTX Test"`, `id="repairSubmit"`},
		},
		{
			name:            "boundary empty specifications still renders actions",
			asset:           emptySpecsAsset,
			workflow:        workflow,
			requestCategory: model.ITRepairCategoryRepair,
			wantContains:    []string{"TY-DZ-EMPTY", `id="repairWorkflowForm"`, `id="repairReject"`, `id="repairSubmit"`},
		},
		{
			name:            "boundary missing asset still renders actions",
			workflow:        workflow,
			requestCategory: model.ITRepairCategoryRepair,
			wantContains:    []string{`id="repairWorkflowForm"`, `id="repairReject"`, `id="repairSubmit"`},
		},
		{
			name:            "boundary missing repair order still renders actions",
			asset:           fullAsset,
			workflow:        workflow,
			requestCategory: model.ITRepairCategoryRepair,
			wantContains:    []string{"20260427165300000001", `id="faultDescriptionView"`, `id="repairSubmit"`},
		},
		{
			name:            "error invalid asset shape is rejected",
			asset:           "not-an-asset",
			workflow:        workflow,
			requestCategory: model.ITRepairCategoryRepair,
			wantError:       true,
		},
		{
			name:            "error invalid workflow shape is rejected",
			asset:           fullAsset,
			workflow:        "not-a-workflow",
			requestCategory: model.ITRepairCategoryRepair,
			wantError:       true,
		},
		{
			name:            "error invalid request category type is rejected",
			asset:           fullAsset,
			workflow:        workflow,
			requestCategory: 42,
			wantError:       true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			err := tmpl.ExecuteTemplate(&output, "workflow_repair.html", map[string]any{
				"title":             "Repair",
				"page_title":        "Repair",
				"role":              model.RoleITEngineer,
				"roles":             []string{model.RoleITEngineer},
				"roles_str":         model.RoleITEngineer,
				"user":              &model.User{RealName: "Handler"},
				"workflow":          test.workflow,
				"asset":             test.asset,
				"repair":            test.repair,
				"request_category":  test.requestCategory,
				"current_step_name": "IT handling",
			})
			if test.wantError {
				if err == nil {
					t.Fatalf("expected template execution error, output=%s", output.String())
				}
				return
			}
			if err != nil {
				t.Fatalf("execute repair template: %v", err)
			}
			for _, expected := range test.wantContains {
				if !strings.Contains(output.String(), expected) {
					t.Errorf("expected rendered page to contain %q", expected)
				}
			}
		})
	}
}
