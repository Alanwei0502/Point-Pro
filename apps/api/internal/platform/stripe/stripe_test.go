package stripe

import (
	"errors"
	"strconv"
	"testing"
	"time"
)

func TestParseEvent(t *testing.T) {
	c := New(Config{WebhookSecret: "current"})
	now := time.Unix(1_800_000_000, 0)
	at := func(d time.Duration) string { return strconv.FormatInt(now.Add(d).Unix(), 10) }
	payload := []byte(`{"type":"customer.subscription.updated","data":{"object":{"customer":"cus_1"}}}`)
	sign := func(secret, ts string) string { return "v1=" + Sign(secret, ts, payload) }

	for name, header := range map[string]string{
		"正確":       "t=" + at(0) + "," + sign("current", at(0)) + ",v0=ignored",
		"更換密鑰的期間":  "t=" + at(0) + "," + sign("old", at(0)) + "," + sign("current", at(0)),
		"剛好在容許範圍內": "t=" + at(-tolerance) + "," + sign("current", at(-tolerance)),
	} {
		event, err := c.ParseEvent(payload, header, now)
		if err != nil || event.Type != "customer.subscription.updated" || event.Data.Object.Customer != "cus_1" {
			t.Errorf("%s：%+v、%v", name, event, err)
		}
	}

	for name, header := range map[string]string{
		"沒有簽章":   "",
		"別人的密鑰":  "t=" + at(0) + "," + sign("other", at(0)),
		"太舊":     "t=" + at(-tolerance-time.Second) + "," + sign("current", at(-tolerance-time.Second)),
		"改了時間":   "t=" + at(0) + "," + sign("current", at(-time.Minute)),
		"只有 v0":  "t=" + at(0) + ",v0=" + Sign("current", at(0), payload),
		"時間不是數字": "t=x," + sign("current", "x"),
	} {
		if _, err := c.ParseEvent(payload, header, now); !errors.Is(err, ErrSignature) {
			t.Errorf("%s：預期簽章錯誤，實際 %v", name, err)
		}
	}
	header := "t=" + at(0) + "," + sign("current", at(0))
	if _, err := c.ParseEvent(append(payload, ' '), header, now); !errors.Is(err, ErrSignature) {
		t.Errorf("內容被改過時應該拒絕，實際 %v", err)
	}
}
