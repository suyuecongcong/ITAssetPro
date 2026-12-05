package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestCSRFProtectsAuthenticatedWeComAPI(t *testing.T) {
	r := gin.New()
	r.Use(CSRF())
	r.POST("/api/wecom/departments/1/sync", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	req := httptest.NewRequest(http.MethodPost, "/api/wecom/departments/1/sync", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}

func TestCSRFAcceptsMatchingDoubleSubmitToken(t *testing.T) {
	r := gin.New()
	r.Use(CSRF())
	r.POST("/api/wecom/departments/1/sync", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	req := httptest.NewRequest(http.MethodPost, "/api/wecom/departments/1/sync", nil)
	req.AddCookie(&http.Cookie{Name: csrfCookie, Value: "same-token"})
	req.Header.Set(csrfHeader, "same-token")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", rec.Code)
	}
}

func TestCSRFProtectsTraceRequests(t *testing.T) {
	r := gin.New()
	r.Use(CSRF())
	r.Handle(http.MethodTrace, "/diagnostics", func(c *gin.Context) {
		c.Status(http.StatusNoContent)
	})
	req := httptest.NewRequest(http.MethodTrace, "/diagnostics", nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}
