package reservation

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/mailer"
)

// Mailer 寄送 email。正式的實作在 platform/mailer。
type Mailer interface {
	Send(ctx context.Context, m mailer.Message) error
}

// mailInfo 是信件內容需要的資料。
//
// 不放顧客填的姓名與備註：任何人都能用別人的 email 訂位，
// 放進去等於讓他們用我們的網域寄出自己寫的內容。
type mailInfo struct {
	to, brand, location string
	startsAt            time.Time // 已經換算成門市的時區
	party               int
	manageURL           string
}

func confirmation(locale apigen.Locale, i mailInfo) mailer.Message {
	if locale == apigen.En {
		return mailer.Message{
			To: i.to, Subject: fmt.Sprintf("Reservation confirmed: %s %s", i.brand, i.location),
			Text: fmt.Sprintf("Hello,\n\nYour reservation is confirmed.\n\n%s %s\n%s\nParty of %d\n\nView or cancel your reservation:\n%s\n",
				i.brand, i.location, i.startsAt.Format("Mon, 2 Jan 2006 15:04"), i.party, i.manageURL),
		}
	}
	return mailer.Message{
		To: i.to, Subject: fmt.Sprintf("訂位成功：%s %s", i.brand, i.location),
		Text: fmt.Sprintf("您好：\n\n您的訂位已經成立。\n\n%s %s\n%s\n%d 位\n\n查看或取消訂位：\n%s\n",
			i.brand, i.location, zhTime(i.startsAt), i.party, i.manageURL),
	}
}

// 門市取消時通知顧客。不知道顧客當初用哪個語系，所以兩種都寫。
func cancellation(i mailInfo) mailer.Message {
	return mailer.Message{
		To: i.to, Subject: fmt.Sprintf("訂位已取消 Reservation cancelled：%s %s", i.brand, i.location),
		Text: fmt.Sprintf("您好：\n\n門市取消了您 %s 的訂位（%d 位）。有疑問請直接聯絡門市。\n\n"+
			"The restaurant cancelled your reservation for %d on %s.\n",
			zhTime(i.startsAt), i.party, i.party, i.startsAt.Format("Mon, 2 Jan 2006 15:04")),
	}
}

// 門市改了時間或人數時通知顧客。連結只存雜湊值，沒辦法再寫一次，請顧客用原本那封信的。
func changed(i mailInfo) mailer.Message {
	return mailer.Message{
		To: i.to, Subject: fmt.Sprintf("訂位已更改 Reservation updated：%s %s", i.brand, i.location),
		Text: fmt.Sprintf("您好：\n\n您的訂位已經改為 %s，%d 位。確認信裡的連結仍然可以查看或取消訂位。有疑問請直接聯絡門市。\n\n"+
			"Your reservation is now for %d on %s. The link in your confirmation email still works.\n",
			zhTime(i.startsAt), i.party, i.party, i.startsAt.Format("Mon, 2 Jan 2006 15:04")),
	}
}

func zhTime(t time.Time) string {
	weekday := []string{"日", "一", "二", "三", "四", "五", "六"}[t.Weekday()]
	return t.Format("2006/01/02") + "（" + weekday + "）" + t.Format("15:04")
}

// send 在訂位已經寫入之後寄信。寄不出去只記錄：訂位是成立的，
// 顧客在網頁上也看得到結果，不應該因為信件問題而顯示失敗。
func (h *Handler) send(ctx context.Context, m mailer.Message) {
	// 顧客關掉頁面時請求會取消，但信還是要寄。
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := h.mail.Send(ctx, m); err != nil {
		// 收件人是個資，不寫進 log。
		slog.ErrorContext(ctx, "send reservation email failed", "error", err)
	}
}
