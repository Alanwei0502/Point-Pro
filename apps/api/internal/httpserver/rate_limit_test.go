package httpserver_test

import (
	"net/http"
	"testing"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apitest"
)

func TestPublicRequestLimit(t *testing.T) {
	const limit = 600
	api := apitest.New(t)
	lookup := func(ip string) apitest.Request {
		return apitest.Request{Method: "POST", Path: "/visits/lookup", ClientIP: ip, Body: apigen.VisitToken{Token: "unknown"}}
	}
	for range limit {
		apitest.WantError(t, api, http.StatusNotFound, "not_found", lookup("203.0.113.1"))
	}

	t.Run("超過之後，所有公開的 API 都要等一下", func(t *testing.T) {
		apitest.WantError(t, api, http.StatusTooManyRequests, "rate_limited", lookup("203.0.113.1"))
		apitest.WantError(t, api, http.StatusTooManyRequests, "rate_limited", apitest.Request{
			Method: "GET", Path: "/shops/sushi-go/locations/main/menu", ClientIP: "203.0.113.1",
		})
	})
	t.Run("別的 IP 不受影響", func(t *testing.T) {
		apitest.WantError(t, api, http.StatusNotFound, "not_found", lookup("203.0.113.2"))
	})
	t.Run("店裡和客人用同一個網路，要登入的操作不受影響", func(t *testing.T) {
		apitest.Want[any](t, api, http.StatusOK, apitest.Request{Method: "GET", Path: "/me", As: "amy@example.com", ClientIP: "203.0.113.1"})
	})
	t.Run("網站自己讀取的公開資料沒有顧客的 IP，不受限制", func(t *testing.T) {
		for range limit + 1 {
			apitest.WantError(t, api, http.StatusNotFound, "not_found", lookup(""))
		}
	})
}
