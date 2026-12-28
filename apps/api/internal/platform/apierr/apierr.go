// Package apierr 定義 API 回給前端的錯誤，並統一轉成 openapi.yaml 的 Error 格式。
//
// 領域程式直接回傳這裡的錯誤，不需要為每支 API 的每種錯誤各寫一個回應型別。
package apierr

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Alanwei0502/Point-Pro/apps/api/internal/apigen"
)

// Error 是可以安全顯示給使用者的錯誤。
type Error struct {
	// Status 是 HTTP 狀態碼。
	Status int
	// Code 是固定的英文代碼，前端用它對應到各語系的訊息。
	Code string
	// Message 是給開發者看的說明。
	Message string
	// Subject 是哪一個造成的，例如桌號，會放進給使用者看的訊息；沒有就是空字串。
	Subject string
}

// About 註明是哪一個造成的。
func (e *Error) About(subject string) *Error {
	e.Subject = subject
	return e
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Invalid 代表輸入不符合規則。
func Invalid(code, message string) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: code, Message: message}
}

// Conflict 代表和目前的資料衝突。
func Conflict(code, message string) *Error {
	return &Error{Status: http.StatusConflict, Code: code, Message: message}
}

// NotFound 代表找不到，或是這個人不應該知道它存在。
func NotFound(message string) *Error {
	return &Error{Status: http.StatusNotFound, Code: "not_found", Message: message}
}

// Forbidden 代表已登入但權限不足。
func Forbidden(message string) *Error {
	return &Error{Status: http.StatusForbidden, Code: "forbidden", Message: message}
}

// Unauthorized 代表沒有登入，或登入已經失效。
func Unauthorized(message string) *Error {
	return &Error{Status: http.StatusUnauthorized, Code: "unauthorized", Message: message}
}

// TooManyRequests 代表做得太頻繁或太多，要等一段時間。
func TooManyRequests(message string) *Error {
	return &Error{Status: http.StatusTooManyRequests, Code: "too_many_requests", Message: message}
}

// Write 把錯誤寫成回應並中止後續處理。不是 *Error 的錯誤一律回 500，
// 細節只寫進 log：裡面可能有 SQL 或內部位址，不能給使用者看。
func Write(c *gin.Context, logger *slog.Logger, err error) {
	var e *Error
	if !errors.As(err, &e) {
		logger.ErrorContext(c.Request.Context(), "internal error", "path", c.FullPath(), "error", err)
		e = &Error{Status: http.StatusInternalServerError, Code: "internal", Message: "internal server error"}
	}
	body := apigen.Error{Code: e.Code, Message: e.Message}
	if e.Subject != "" {
		body.Subject = &e.Subject
	}
	c.AbortWithStatusJSON(e.Status, body)
}
