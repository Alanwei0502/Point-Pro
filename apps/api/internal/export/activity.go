package export

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

var activityNames = map[string]string{
	"member_invited":            "邀請成員",
	"invitation_revoked":        "撤銷邀請",
	"member_joined":             "成員加入",
	"member_role_changed":       "修改成員的角色",
	"member_locations_changed":  "修改成員的門市",
	"member_removed":            "移除成員",
	"staff_added":               "新增店員",
	"staff_pin_reset":           "重設 PIN",
	"device_bound":              "綁定裝置",
	"device_revoked":            "撤銷裝置",
	"offline_register_set":      "指定離線收銀機",
	"offline_register_unset":    "取消離線收銀機",
	"offline_record_resolved":   "確認離線紀錄",
	"order_item_cancelled":      "取消餐點",
	"bill_voided":               "作廢帳單",
	"bill_backdated":            "補登帳單",
	"visit_left_unpaid":         "未付款離開",
	"brand_suspended":           "停用品牌",
	"brand_resumed":             "重新啟用品牌",
	"brand_exported":            "下載全部資料",
	"line_pay_set":              "設定 LINE Pay",
	"line_pay_removed":          "停止使用 LINE Pay",
	"plan_upgraded":             "升級為專業方案",
	"plan_downgraded":           "回到免費方案",
	"service_charge_set":        "設定服務費",
	"staff_calls_set":           "設定手機呼叫店員",
	"guest_waitlist_set":        "設定客人自己候位",
	"pickup_board_set":          "設定外帶叫號",
	"takeout_set":               "設定線上外帶",
	"takeout_cancelled":         "取消線上外帶",
	"cash_float_set":            "設定零用金",
	"cash_counted":              "清點現金",
	"discount_added":            "新增折扣",
	"discount_removed":          "刪除折扣",
	"discount_applied":          "套用折扣",
	"discount_cancelled":        "取消折扣",
	"payment_method_added":      "新增付款方式",
	"payment_method_removed":    "刪除付款方式",
	"printer_added":             "新增出單機",
	"printer_removed":           "移除出單機",
	"drawer_opened":             "打開錢櫃",
	"menu_item_added":           "新增餐點",
	"menu_item_removed":         "刪除餐點",
	"menu_item_renamed":         "修改餐點名稱",
	"menu_item_price_changed":   "修改餐點價格",
	"menu_option_price_changed": "修改加價",
	"guest_data_erased":         "刪除顧客個資",
}

var detailFields = []struct{ key, label string }{
	{"location", "門市"},
	{"member", "成員"},
	{"role", "角色"},
	{"locations", "所屬門市"},
	{"device", "裝置"},
	{"order", "訂單號碼"},
	{"order_id", "對照編號"},
	{"subject", "對象"},
	{"item", "餐點"},
	{"name", "名稱"},
	{"quantity", "數量"},
	{"from", "原本"},
	{"to", "改成"},
	{"before", "原本的金額"},
	{"after", "改成的金額"},
	{"total", "金額"},
	{"amount", "金額"},
	{"percent", "百分比"},
	{"counted", "實際"},
	{"difference", "差額"},
	{"enabled", "狀態"},
	{"lead", "最快幾分鐘取餐"},
	{"perTime", "每個時間幾張"},
	{"channel", "LINE Pay Channel ID"},
	{"receivedAt", "實際收款時間"},
	{"reservations", "訂位筆數"},
	{"takeouts", "線上外帶筆數"},
	{"issue", "原因"},
	{"reason", "原因"},
	{"approver", "核准的人"},
}

var (
	roleNames  = map[string]string{"admin": "管理者", "manager": "店長", "staff": "店員"}
	stateNames = map[string]string{"true": "開啟", "false": "關閉"}
	issueNames = map[string]string{
		"already_paid": "已經付過", "amount_differs": "金額不同", "table_taken": "桌子已經有人", "visit_ended": "已經離席",
	}
)

func activityName(action string) string {
	return translated(activityNames, action)
}

func activityDetail(action string, raw []byte) (string, error) {
	detail := map[string]string{}
	if err := json.Unmarshal(raw, &detail); err != nil {
		return "", fmt.Errorf("操作紀錄的內容不正確：%w", err)
	}
	var parts []string
	add := func(key, label string) {
		if value := detail[key]; value != "" {
			parts = append(parts, label+"："+detailValue(action, key, value))
		}
		delete(detail, key)
	}
	for _, f := range detailFields {
		add(f.key, f.label)
	}
	for _, key := range slices.Sorted(maps.Keys(detail)) {
		add(key, key)
	}
	return strings.Join(parts, "、"), nil
}

func detailValue(action, key, value string) string {
	switch {
	case key == "role", action == "member_role_changed" && (key == "from" || key == "to"):
		return translated(roleNames, value)
	case key == "enabled":
		return translated(stateNames, value)
	case key == "issue":
		return translated(issueNames, value)
	}
	return value
}

func translated[K ~string](names map[K]string, code K) string {
	if name, ok := names[code]; ok {
		return name
	}
	return string(code)
}
