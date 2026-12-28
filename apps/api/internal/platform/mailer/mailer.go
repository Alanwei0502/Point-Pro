// Package mailer 寄送 email。本機用 SMTP 寄到 Mailpit，正式環境用 Amazon SES。
package mailer

import (
	"context"
	"encoding/base64"
	"fmt"
	"mime"
	"net"
	"net/smtp"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
	"github.com/aws/aws-sdk-go-v2/service/sesv2/types"
)

// Message 是一封純文字的信。
type Message struct {
	To, Subject, Text string
}

// SMTP 直接連到 SMTP 伺服器，不加密也不登入，只給本機的 Mailpit 使用。
type SMTP struct {
	Addr, From string
}

// Send 實作寄信。
func (s SMTP) Send(ctx context.Context, m Message) error {
	conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", s.Addr)
	if err != nil {
		return fmt.Errorf("連線到 SMTP 失敗：%w", err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	host, _, _ := net.SplitHostPort(s.Addr)
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("SMTP 交握失敗：%w", err)
	}
	defer func() { _ = c.Close() }()
	if err := c.Mail(s.From); err != nil {
		return fmt.Errorf("SMTP 寄件人被拒絕：%w", err)
	}
	if err := c.Rcpt(m.To); err != nil {
		return fmt.Errorf("SMTP 收件人被拒絕：%w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("SMTP 傳送失敗：%w", err)
	}
	if _, err := w.Write(format(s.From, m)); err != nil {
		return fmt.Errorf("SMTP 傳送失敗：%w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("SMTP 傳送失敗：%w", err)
	}
	return c.Quit()
}

func format(from string, m Message) []byte {
	var b strings.Builder
	for _, h := range [][2]string{
		{"From", from}, {"To", m.To},
		// 主旨含有品牌名稱。編碼後不會有換行，使用者輸入的內容就不能插入其他標頭。
		{"Subject", mime.BEncoding.Encode("utf-8", m.Subject)},
		{"MIME-Version", "1.0"},
		{"Content-Type", "text/plain; charset=utf-8"},
		{"Content-Transfer-Encoding", "base64"},
	} {
		b.WriteString(h[0] + ": " + h[1] + "\r\n")
	}
	b.WriteString("\r\n")
	// 一行最多 76 個字元（RFC 2045）。
	for body := base64.StdEncoding.EncodeToString([]byte(m.Text)); body != ""; {
		n := min(76, len(body))
		b.WriteString(body[:n] + "\r\n")
		body = body[n:]
	}
	return []byte(b.String())
}

// SES 用 Amazon SES 寄信，憑證來自 EC2 的 IAM role。
type SES struct {
	client *sesv2.Client
	from   string
}

// NewSES 建立 SES。
func NewSES(cfg aws.Config, from string) *SES {
	return &SES{client: sesv2.NewFromConfig(cfg), from: from}
}

// Send 實作寄信。
func (s *SES) Send(ctx context.Context, m Message) error {
	content := func(v string) *types.Content { return &types.Content{Data: &v, Charset: aws.String("UTF-8")} }
	_, err := s.client.SendEmail(ctx, &sesv2.SendEmailInput{
		FromEmailAddress: &s.from,
		Destination:      &types.Destination{ToAddresses: []string{m.To}},
		Content: &types.EmailContent{Simple: &types.Message{
			Subject: content(m.Subject),
			Body:    &types.Body{Text: content(m.Text)},
		}},
	})
	if err != nil {
		return fmt.Errorf("SES 寄信失敗：%w", err)
	}
	return nil
}
