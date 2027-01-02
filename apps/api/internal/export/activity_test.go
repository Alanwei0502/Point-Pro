package export

import (
	"encoding/json"
	"os"
	"testing"
)

func TestEveryActivityHasChineseName(t *testing.T) {
	raw, err := os.ReadFile("../../../web/messages/zh-TW.json")
	if err != nil {
		t.Fatal(err)
	}
	var messages struct {
		Activity struct {
			Action map[string]string `json:"action"`
		}
	}
	if err := json.Unmarshal(raw, &messages); err != nil {
		t.Fatal(err)
	}
	if len(messages.Activity.Action) == 0 {
		t.Fatal("找不到操作紀錄的訊息")
	}
	for action := range messages.Activity.Action {
		if activityNames[action] == "" {
			t.Errorf("操作 %s 沒有匯出用的中文名稱", action)
		}
	}
	for action := range activityNames {
		if messages.Activity.Action[action] == "" {
			t.Errorf("操作 %s 在後台沒有說明", action)
		}
	}
}

func TestActivityDetail(t *testing.T) {
	for _, c := range []struct{ name, action, detail, want string }{
		{"依固定的順序，空白的不寫", "takeout_cancelled", `{"reason":"","order":"12","location":"總店","total":"120"}`, "門市：總店、訂單號碼：12、金額：120"},
		{"角色寫中文", "member_role_changed", `{"member":"小陳","from":"staff","to":"manager"}`, "成員：小陳、原本：店員、改成：店長"},
		{"改名不是角色，照原文", "menu_item_renamed", `{"from":"staff","to":"員工餐"}`, "原本：staff、改成：員工餐"},
		{"開關寫中文", "staff_calls_set", `{"location":"總店","enabled":"true"}`, "門市：總店、狀態：開啟"},
		{"沒見過的欄位也要寫出來", "staff_calls_set", `{"zone":"二樓"}`, "zone：二樓"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := activityDetail(c.action, []byte(c.detail))
			if err != nil || got != c.want {
				t.Errorf("預期 %q，實際 %q（%v）", c.want, got, err)
			}
		})
	}
}
