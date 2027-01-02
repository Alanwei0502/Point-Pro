package brand

import (
	"slices"

	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
)

// 格式（字元與長度）由 openapi.yaml 與資料庫檢查，這裡只處理保留字。

// reservedBrandSlugs 有兩種：平台自己要用的子網域，以及後台網址第一段已經有意義的字
// （app.takotable.xxx/{brand} 會和 app.takotable.xxx/onboarding 撞在一起）。
var reservedBrandSlugs = []string{
	"admin", "api", "app", "assets", "auth", "blog", "cdn", "docs", "help", "invite", "mail",
	"onboarding", "platform", "pos", "static", "status", "support", "takotable", "www",
}

// reservedLocationSlugs 是後台網址第二段已經有意義的字：/{brand}/members 是成員頁，不是門市。
// 顧客網址的第一段也是：/pay/{token} 是付款頁。
var reservedLocationSlugs = []string{"activity", "export", "guest-data", "locations", "members", "menu", "new", "paused", "pay", "plan", "settings"}

func checkBrandSlug(slug string) error { return checkReserved(slug, reservedBrandSlugs) }

func checkLocationSlug(slug string) error { return checkReserved(slug, reservedLocationSlugs) }

func checkReserved(slug string, reserved []string) error {
	if slices.Contains(reserved, slug) {
		return apierr.Invalid("slug_reserved", "slug is reserved")
	}
	return nil
}
