package router

import (
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSetupRouterBuilds(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	SetupRouter(r)
}
