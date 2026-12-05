package model

import (
	"encoding/json"
	"strconv"
	"testing"
)

func TestFormData_Scan_PreservesLargeInt64(t *testing.T) {
	big := int64(1551179932078374912)
	src := []byte(`{"pending_user_id":` + strconv.FormatInt(big, 10) + `}`)
	var fd FormData
	if err := fd.Scan(src); err != nil {
		t.Fatalf("Scan err: %v", err)
	}
	num, ok := fd["pending_user_id"].(json.Number)
	if !ok {
		t.Fatalf("期望 json.Number，实际 %T", fd["pending_user_id"])
	}
	got, _ := num.Int64()
	if got != big {
		t.Fatalf("精度丢失: got %d want %d", got, big)
	}
}
