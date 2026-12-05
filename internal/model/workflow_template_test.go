package model

import (
	"path/filepath"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func withWorkflowTemplateTestDB(t *testing.T) {
	t.Helper()
	previousDB := DB
	dbPath := filepath.Join(t.TempDir(), "workflow-template.db")
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		InvalidateWorkflowTemplateCache("", "")
		sqlDB, sqlErr := db.DB()
		if sqlErr == nil {
			_ = sqlDB.Close()
		}
		DB = previousDB
	})
	if err := db.AutoMigrate(&WorkflowTemplate{}); err != nil {
		t.Fatalf("migrate workflow templates: %v", err)
	}
	DB = db
	InvalidateWorkflowTemplateCache("", "")
}

func TestWorkflowTemplateLookupUsesAssetTypeAndBusinessType(t *testing.T) {
	withWorkflowTemplateTestDB(t)

	templates := []WorkflowTemplate{
		{
			AssetType:    AssetTypeIT,
			BusinessType: "shared_flow",
			Name:         "IT Flow",
			Enabled:      true,
			Steps:        WorkflowTemplateSteps{{StepNo: 1, Role: RoleITEngineer, Name: "IT处理"}},
		},
		{
			AssetType:    AssetTypeAdmin,
			BusinessType: "shared_flow",
			Name:         "Admin Flow",
			Enabled:      true,
			Steps:        WorkflowTemplateSteps{{StepNo: 1, Role: RoleAssetAdmin, Name: "行政处理"}},
		},
	}
	if err := DB.Create(&templates).Error; err != nil {
		t.Fatalf("create templates: %v", err)
	}

	itTpl, err := GetWorkflowTemplate(AssetTypeIT, "shared_flow")
	if err != nil {
		t.Fatalf("get it template: %v", err)
	}
	adminTpl, err := GetWorkflowTemplate(AssetTypeAdmin, "shared_flow")
	if err != nil {
		t.Fatalf("get admin template: %v", err)
	}
	if itTpl == nil || itTpl.Name != "IT Flow" {
		t.Fatalf("unexpected it template: %#v", itTpl)
	}
	if adminTpl == nil || adminTpl.Name != "Admin Flow" {
		t.Fatalf("unexpected admin template: %#v", adminTpl)
	}
}

func TestWorkflowInstanceStepRoleUsesAssetTypeTemplate(t *testing.T) {
	withWorkflowTemplateTestDB(t)

	if err := DB.Create(&WorkflowTemplate{
		AssetType:    AssetTypeIntangible,
		BusinessType: BusinessTypeIntangibleInbound,
		Name:         "无形资产入库流程",
		Enabled:      true,
		Steps: WorkflowTemplateSteps{
			{StepNo: 1, Role: RolePurchase, Name: "采购申请"},
			{StepNo: 2, Role: RoleFinance, Name: "财务确认"},
		},
	}).Error; err != nil {
		t.Fatalf("create template: %v", err)
	}

	workflow := WorkflowInstance{
		AssetType:    AssetTypeIntangible,
		BusinessType: BusinessTypeIntangibleInbound,
		CurrentStep:  2,
		CurrentRole:  RoleAssetAdmin,
	}
	if got := workflow.GetCurrentStepRole(); got != RoleFinance {
		t.Fatalf("expected finance role from intangible template, got %q", got)
	}
	if got := workflow.GetCurrentStepName(); got != "财务确认" {
		t.Fatalf("expected step name from intangible template, got %q", got)
	}
}

func TestWorkflowTemplateCacheInvalidatesByAssetType(t *testing.T) {
	withWorkflowTemplateTestDB(t)

	tpl := WorkflowTemplate{
		AssetType:    AssetTypeAdmin,
		BusinessType: BusinessTypeAdminRepair,
		Name:         "行政资产维修流程",
		Enabled:      true,
		Steps:        WorkflowTemplateSteps{{StepNo: 1, Role: RoleAssetAdmin, Name: "管理员处理"}},
	}
	if err := DB.Create(&tpl).Error; err != nil {
		t.Fatalf("create template: %v", err)
	}
	first, err := GetWorkflowTemplate(AssetTypeAdmin, BusinessTypeAdminRepair)
	if err != nil || first == nil {
		t.Fatalf("get initial template: %#v %v", first, err)
	}

	if operationErr := DB.Model(&tpl).Update("name", "行政维修新版").Error; operationErr != nil {
		t.Fatalf("update template: %v", operationErr)
	}
	cached, _ := GetWorkflowTemplate(AssetTypeAdmin, BusinessTypeAdminRepair)
	if cached == nil || cached.Name != "行政资产维修流程" {
		t.Fatalf("expected cached old name before invalidation, got %#v", cached)
	}

	InvalidateWorkflowTemplateCache(AssetTypeAdmin, BusinessTypeAdminRepair)
	refreshed, err := GetWorkflowTemplate(AssetTypeAdmin, BusinessTypeAdminRepair)
	if err != nil {
		t.Fatalf("get refreshed template: %v", err)
	}
	if refreshed == nil || refreshed.Name != "行政维修新版" {
		t.Fatalf("expected refreshed name, got %#v", refreshed)
	}
}

func TestValidateWorkflowTemplateStepsRejectsInvalidInput(t *testing.T) {
	cases := []struct {
		name  string
		steps WorkflowTemplateSteps
	}{
		{name: "empty", steps: WorkflowTemplateSteps{}},
		{name: "missing name", steps: WorkflowTemplateSteps{{StepNo: 1, Role: RoleEmployee, Name: ""}}},
		{name: "missing role", steps: WorkflowTemplateSteps{{StepNo: 1, Role: "", Name: "提交"}}},
		{name: "invalid role", steps: WorkflowTemplateSteps{{StepNo: 1, Role: "nobody", Name: "提交"}}},
		{name: "non contiguous", steps: WorkflowTemplateSteps{{StepNo: 2, Role: RoleEmployee, Name: "提交"}}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateWorkflowTemplateSteps(tc.steps); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}
}

func TestValidateWorkflowTemplateStepsAcceptsValidSteps(t *testing.T) {
	steps := WorkflowTemplateSteps{
		{StepNo: 1, Role: RoleEmployee, Name: "员工提交"},
		{StepNo: 2, Role: RoleAssetAdmin, Name: "管理员审批"},
	}

	if err := ValidateWorkflowTemplateSteps(steps); err != nil {
		t.Fatalf("expected valid steps, got %v", err)
	}
}

func TestApplyWorkflowTemplateToNewInstanceUsesTemplateAndRejectsDisabled(t *testing.T) {
	withWorkflowTemplateTestDB(t)

	if err := DB.Create(&WorkflowTemplate{
		AssetType:    AssetTypeIT,
		BusinessType: BusinessTypeRepair,
		Name:         "维修流程",
		Enabled:      true,
		Steps: WorkflowTemplateSteps{
			{StepNo: 1, Role: RoleEmployee, Name: "员工提交"},
			{StepNo: 2, Role: RoleAssetAdmin, Name: "管理员处理"},
		},
	}).Error; err != nil {
		t.Fatalf("create enabled template: %v", err)
	}
	disabledTemplate := WorkflowTemplate{
		AssetType:    AssetTypeIT,
		BusinessType: BusinessTypeWarrantyExpiring,
		Name:         "禁用流程",
		Enabled:      false,
		Steps:        WorkflowTemplateSteps{{StepNo: 1, Role: RoleITEngineer, Name: "IT处理"}},
	}
	if err := DB.Create(&disabledTemplate).Error; err != nil {
		t.Fatalf("create disabled template: %v", err)
	}
	if err := DB.Model(&disabledTemplate).UpdateColumn("enabled", false).Error; err != nil {
		t.Fatalf("disable template: %v", err)
	}

	workflow := WorkflowInstance{
		AssetType:    AssetTypeIT,
		BusinessType: BusinessTypeRepair,
		CurrentStep:  0,
		CurrentRole:  RoleITEngineer,
		TotalSteps:   99,
	}
	if err := ApplyWorkflowTemplateToNewInstance(&workflow); err != nil {
		t.Fatalf("apply template: %v", err)
	}
	if workflow.CurrentStep != 1 {
		t.Fatalf("expected current step 1, got %d", workflow.CurrentStep)
	}
	if workflow.CurrentRole != RoleEmployee {
		t.Fatalf("expected current role employee, got %q", workflow.CurrentRole)
	}
	if workflow.TotalSteps != 2 {
		t.Fatalf("expected total steps 2, got %d", workflow.TotalSteps)
	}

	disabled := WorkflowInstance{AssetType: AssetTypeIT, BusinessType: BusinessTypeWarrantyExpiring}
	if err := ApplyWorkflowTemplateToNewInstance(&disabled); err == nil {
		t.Fatal("expected disabled template error")
	}
}

func TestDefaultWorkflowTemplates_TransferUsesITEngineerThenTargetUserConfirm(t *testing.T) {
	templates := DefaultWorkflowTemplates()
	for _, tpl := range templates {
		if tpl.AssetType != AssetTypeIT || tpl.BusinessType != BusinessTypeTransfer {
			continue
		}
		if len(tpl.Steps) != 3 {
			t.Fatalf("expected transfer template to have 3 steps, got %d", len(tpl.Steps))
		}
		if tpl.Steps[0].Role != RoleEmployee || tpl.Steps[0].Name != "责任人发起" {
			t.Fatalf("unexpected transfer step 1: %#v", tpl.Steps[0])
		}
		if tpl.Steps[1].Role != RoleITEngineer || tpl.Steps[1].Name != "IT审批转移" {
			t.Fatalf("unexpected transfer step 2: %#v", tpl.Steps[1])
		}
		if tpl.Steps[2].Role != RoleEmployee || tpl.Steps[2].Name != "目标责任人确认接收" {
			t.Fatalf("unexpected transfer step 3: %#v", tpl.Steps[2])
		}
		return
	}
	t.Fatal("transfer template not found")
}

func TestEnsureWorkflowTemplateDefaults_UpgradesLegacyTransferTemplate(t *testing.T) {
	withWorkflowTemplateTestDB(t)

	legacy := WorkflowTemplate{
		AssetType:    AssetTypeIT,
		BusinessType: BusinessTypeTransfer,
		Name:         "资产转移流程",
		Enabled:      true,
		Steps: WorkflowTemplateSteps{
			{StepNo: 1, Role: RoleEmployee, Name: "责任人发起"},
			{StepNo: 2, Role: RoleEmployee, Name: "目标责任人同意/拒绝"},
		},
	}
	if err := DB.Create(&legacy).Error; err != nil {
		t.Fatalf("create legacy transfer template: %v", err)
	}

	if err := EnsureWorkflowTemplateDefaults(); err != nil {
		t.Fatalf("ensure workflow template defaults: %v", err)
	}

	updated, err := GetWorkflowTemplate(AssetTypeIT, BusinessTypeTransfer)
	if err != nil {
		t.Fatalf("get updated transfer template: %v", err)
	}
	if updated == nil {
		t.Fatal("expected transfer template after sync")
	}
	if len(updated.Steps) != 3 {
		t.Fatalf("expected synced transfer template to have 3 steps, got %d", len(updated.Steps))
	}
	if updated.Steps[1].Role != RoleITEngineer || updated.Steps[1].Name != "IT审批转移" {
		t.Fatalf("unexpected synced transfer step 2: %#v", updated.Steps[1])
	}
	if updated.Steps[2].Role != RoleEmployee || updated.Steps[2].Name != "目标责任人确认接收" {
		t.Fatalf("unexpected synced transfer step 3: %#v", updated.Steps[2])
	}
}
