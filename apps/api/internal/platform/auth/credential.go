package auth

import (
	"context"
	"net/http"

	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
)

// 門市裝置的兩種憑證（ADR-0005）。這裡只從請求取出來，是否有效由資料庫判斷。
const (
	// DeviceHeader 證明請求來自綁定過的裝置，只能用來輸入 PIN。
	DeviceHeader = "Device-Token"
	// OperatorHeader 是輸入 PIN 之後換到的憑證，代表裝置上目前操作的人。
	OperatorHeader = "Operator-Token"
)

type (
	deviceKey   struct{}
	operatorKey struct{}
)

// Authenticate 依契約裡的 security scheme 取出憑證，放進回傳的 context。
func (v *Verifier) Authenticate(ctx context.Context, scheme string, r *http.Request) (context.Context, error) {
	switch scheme {
	case "bearerAuth":
		id, err := v.FromRequest(r)
		if err != nil {
			return nil, err
		}
		return WithIdentity(ctx, id), nil
	case "deviceAuth":
		return withHeader(ctx, r, DeviceHeader, deviceKey{})
	case "operatorAuth":
		return withHeader(ctx, r, OperatorHeader, operatorKey{})
	default:
		return nil, apierr.Unauthorized("unknown security scheme " + scheme)
	}
}

func withHeader(ctx context.Context, r *http.Request, header string, key any) (context.Context, error) {
	token := r.Header.Get(header)
	if token == "" {
		return nil, apierr.Unauthorized("missing " + header)
	}
	return context.WithValue(ctx, key, token), nil
}

// DeviceToken 取出裝置憑證。
func DeviceToken(ctx context.Context) (string, bool) {
	t, ok := ctx.Value(deviceKey{}).(string)
	return t, ok
}

// OperatorToken 取出操作憑證。
func OperatorToken(ctx context.Context) (string, bool) {
	t, ok := ctx.Value(operatorKey{}).(string)
	return t, ok
}
