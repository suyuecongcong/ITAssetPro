package model

import "testing"

func TestNewPurchaseDefaultWorkflow(t *testing.T) {
	var found *WorkflowTemplate
	for _, tpl := range DefaultWorkflowTemplates() {
		if tpl.AssetType == AssetTypeIT && tpl.BusinessType == "new_purchase" {
			copy := tpl
			found = &copy
		}
	}
	if found == nil {
		t.Fatal("missing independent new purchase workflow")
	}
	if len(found.Steps) != 2 || found.Steps[0].Role != RoleEmployee || found.Steps[1].Role != RoleITEngineer {
		t.Fatalf("want user submission then IT confirmation, got %#v", found.Steps)
	}
	w := WorkflowInstance{BusinessType: "new_purchase", CurrentStep: 2}
	if w.GetBusinessTypeName() != "新购" {
		t.Fatalf("wrong business name: %s", w.GetBusinessTypeName())
	}
}
