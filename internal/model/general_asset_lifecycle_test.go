package model

import (
	"strings"
	"testing"
)

func float64Pointer(value float64) *float64 { return &value }

func TestAssetCategoryValidateAttributes(t *testing.T) {
	category := AssetCategory{
		Value:        "disk",
		TrackingMode: GeneralTrackingSerial,
		FieldSchema: FieldSchema{
			{Key: "capacity_gb", Label: "容量", Type: FieldTypeNumber, Required: true, Min: float64Pointer(1)},
			{Key: "interface", Label: "接口", Type: FieldTypeSelect, Required: true, Options: []string{"SATA", "NVMe"}},
		},
	}

	if err := category.ValidateAttributes(JSONAttributes{"capacity_gb": 1024.0, "interface": "NVMe"}); err != nil {
		t.Fatalf("valid disk attributes rejected: %v", err)
	}

	tests := []struct {
		name       string
		attributes JSONAttributes
		want       string
	}{
		{name: "required", attributes: JSONAttributes{"interface": "NVMe"}, want: "容量为必填项"},
		{name: "minimum", attributes: JSONAttributes{"capacity_gb": 0.0, "interface": "NVMe"}, want: "容量不能小于1"},
		{name: "option", attributes: JSONAttributes{"capacity_gb": 1024.0, "interface": "USB"}, want: "接口的值不在允许范围内"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := category.ValidateAttributes(tt.attributes)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("ValidateAttributes() error = %v, want substring %q", err, tt.want)
			}
		})
	}
}

func TestGeneralAssetAllocationValidate(t *testing.T) {
	unitID := int64(6)
	itAssetID := int64(9)
	allocation := GeneralAssetAllocation{
		ItemID:          1,
		UnitID:          &unitID,
		TargetType:      GeneralTargetITAsset,
		TargetITAssetID: &itAssetID,
		Quantity:        1,
		Status:          GeneralAllocationStatusActive,
	}
	if err := allocation.Validate(); err != nil {
		t.Fatalf("valid allocation rejected: %v", err)
	}

	allocation.Quantity = 2
	if err := allocation.Validate(); err == nil || !strings.Contains(err.Error(), "序列化资产的分配数量必须为1") {
		t.Fatalf("quantity validation error = %v", err)
	}

	allocation.Quantity = 1
	userID := int64(10)
	allocation.TargetUserID = &userID
	if err := allocation.Validate(); err == nil || !strings.Contains(err.Error(), "只能指定一个去向") {
		t.Fatalf("target validation error = %v", err)
	}
}

func TestLifecycleJSONTypesRoundTrip(t *testing.T) {
	attributes := JSONAttributes{"capacity_gb": 1024.0, "sensitive": true}
	value, err := attributes.Value()
	if err != nil {
		t.Fatal(err)
	}
	var decoded JSONAttributes
	if operationErr := decoded.Scan(value); operationErr != nil {
		t.Fatal(operationErr)
	}
	if decoded["capacity_gb"] != 1024.0 || decoded["sensitive"] != true {
		t.Fatalf("decoded attributes = %#v", decoded)
	}

	schema := FieldSchema{{Key: "interface", Type: FieldTypeSelect, Options: []string{"SATA", "NVMe"}}}
	schemaValue, err := schema.Value()
	if err != nil {
		t.Fatal(err)
	}
	var decodedSchema FieldSchema
	if err := decodedSchema.Scan(schemaValue); err != nil {
		t.Fatal(err)
	}
	if len(decodedSchema) != 1 || decodedSchema[0].Key != "interface" {
		t.Fatalf("decoded schema = %#v", decodedSchema)
	}
}
