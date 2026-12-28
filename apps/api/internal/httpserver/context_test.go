package httpserver

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestHandlersKeepTheirOwnContext(t *testing.T) {
	type key struct{}
	c, engine := gin.CreateTestContext(httptest.NewRecorder())
	engine.ContextWithFallback = true
	c.Request = httptest.NewRequestWithContext(context.WithValue(t.Context(), key{}, "第一個請求"), "GET", "/", nil)

	var kept context.Context
	handler := ownContext(func(ctx *gin.Context, _ any) (any, error) {
		kept = ctx
		return nil, nil
	}, "")
	if _, err := handler(c, nil); err != nil {
		t.Fatal(err)
	}

	// Gin 把同一個 gin.Context 給下一個請求使用。
	c.Request = httptest.NewRequestWithContext(t.Context(), "GET", "/", nil)
	if got := kept.Value(key{}); got != "第一個請求" {
		t.Errorf("請求結束後，context 不能變成別的請求的，讀到 %v", got)
	}
}
