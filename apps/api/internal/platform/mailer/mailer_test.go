package mailer

import (
	"encoding/base64"
	"io"
	"mime"
	"net/mail"
	"strings"
	"testing"
)

func TestFormat(t *testing.T) {
	text := strings.Repeat("訂位成功 ", 50)
	msg, err := mail.ReadMessage(strings.NewReader(string(format("no-reply@example.com", Message{
		To: "guest@example.com", Subject: "壽司購\r\nBcc: evil@example.com", Text: text,
	}))))
	if err != nil {
		t.Fatal(err)
	}
	if msg.Header.Get("Bcc") != "" {
		t.Error("主旨裡的換行不應該變成新的標頭")
	}
	subject, err := (&mime.WordDecoder{}).DecodeHeader(msg.Header.Get("Subject"))
	if err != nil || !strings.HasPrefix(subject, "壽司購") {
		t.Errorf("主旨不正確：%q %v", subject, err)
	}
	body, err := io.ReadAll(base64.NewDecoder(base64.StdEncoding, msg.Body))
	if err != nil || string(body) != text {
		t.Errorf("內容不正確：%q %v", body, err)
	}
}
