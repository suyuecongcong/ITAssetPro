package util

import (
	"net/http/httptest"
	"strconv"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestParseIDParam_PositiveInteger(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Params = gin.Params{{Key: "id", Value: "123"}}

	got, err := ParseIDParam(c, "id")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != 123 {
		t.Fatalf("got %d, want 123", got)
	}
}

func TestParseIDParam_RejectsNegative(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Params = gin.Params{{Key: "id", Value: "-1"}}

	if _, err := ParseIDParam(c, "id"); err == nil {
		t.Fatal("expected error for negative id")
	}
}

func TestParseIDParam_RejectsNonNumeric(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Params = gin.Params{{Key: "id", Value: "abc"}}

	if _, err := ParseIDParam(c, "id"); err == nil {
		t.Fatal("expected error for non-numeric id")
	}
}

func TestParseIDParam_RejectsEmpty(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Params = gin.Params{{Key: "id", Value: ""}}

	if _, err := ParseIDParam(c, "id"); err == nil {
		t.Fatal("expected error for empty id")
	}
}

func TestGetQueryIntDefault_ReturnsDefaultForMissing(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/", nil)

	got := GetQueryIntDefault(c, "page", 1)
	if got != 1 {
		t.Fatalf("got %d, want 1 (default)", got)
	}
}

func TestGetQueryIntDefault_ReturnsDefaultForGarbage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/?page=abc", nil)

	got := GetQueryIntDefault(c, "page", 5)
	if got != 5 {
		t.Fatalf("got %d, want 5 (default for non-int)", got)
	}
}

func TestGetQueryIntDefault_ParsesInteger(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/?page=42", nil)

	got := GetQueryIntDefault(c, "page", 1)
	if got != 42 {
		t.Fatalf("got %d, want 42", got)
	}
}

// Ensure strconv semantics used in ParseIDParam match what the test expects.
func TestParseIDParamAcceptsLarge(t *testing.T) {
	large := strconv.FormatInt(1<<62, 10)
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Params = gin.Params{{Key: "id", Value: large}}

	got, err := ParseIDParam(c, "id")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != 1<<62 {
		t.Fatalf("got %d, want %d", got, int64(1<<62))
	}
}
