package database_test

import (
	"testing"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/platform/database"
)

func TestQueryName(t *testing.T) {
	for sql, want := range map[string]string{
		"-- name: GetBrand :one\nSELECT 1": "GetBrand",
		"begin":                            "BEGIN",
		"SELECT enter_brand($1)":           "SELECT",
		"":                                 "query",
	} {
		if got := database.QueryName(sql); got != want {
			t.Errorf("%q：預期 %q，實際 %q", sql, want, got)
		}
	}
}
