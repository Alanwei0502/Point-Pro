package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/gin-gonic/gin"

	"github.com/Alanwei0502/takotable/apps/api/internal/apigen"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/apierr"
	"github.com/Alanwei0502/takotable/apps/api/internal/platform/auth"
)

// maxBodyBytes 是請求內容的上限。圖片直接上傳到 S3，不經過 API，所以 1 MB 很足夠。
const maxBodyBytes = 1 << 20

// publicKey 記在 gin.Context：這個 API 不用登入，也不用門市裝置。
const publicKey = "public"

// validateRequest 依 openapi.yaml 檢查每個請求：欄位格式是否正確、是否需要登入。
// 規則只寫在契約裡，handler 收到的一定是格式正確的資料。
func validateRequest(verifier *auth.Verifier, logger *slog.Logger) (gin.HandlerFunc, error) {
	spec, err := apigen.GetSpec()
	if err != nil {
		return nil, fmt.Errorf("讀取內嵌的 openapi.yaml 失敗：%w", err)
	}
	// 不比對網域：API 前面有 Caddy，收到的 Host 不一定和契約寫的相同。
	spec.Servers = nil
	router, err := gorillamux.NewRouter(spec)
	if err != nil {
		return nil, fmt.Errorf("由 openapi.yaml 建立路由失敗：%w", err)
	}

	return func(c *gin.Context) {
		route, params, err := router.FindRoute(c.Request)
		if errors.Is(err, routers.ErrPathNotFound) || errors.Is(err, routers.ErrMethodNotAllowed) {
			return // 契約裡沒有的路徑，交給 Gin 回 404。
		}
		if err != nil {
			apierr.Write(c, logger, err)
			return
		}

		c.Set(publicKey, route.Operation.Security == nil || len(*route.Operation.Security) == 0)
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)

		ctx := c.Request.Context()
		err = openapi3filter.ValidateRequest(c.Request.Context(), &openapi3filter.RequestValidationInput{
			Request:    c.Request,
			PathParams: params,
			Route:      route,
			Options: &openapi3filter.Options{
				// 只有契約標了 security 的 API 才會呼叫。
				AuthenticationFunc: func(_ context.Context, in *openapi3filter.AuthenticationInput) error {
					authenticated, err := verifier.Authenticate(ctx, in.SecuritySchemeName, c.Request)
					if err == nil {
						ctx = authenticated
					}
					return err
				},
			},
		})
		if err != nil {
			apierr.Write(c, logger, toAPIError(err))
			return
		}
		c.Request = c.Request.WithContext(ctx)
	}, nil
}

func toAPIError(err error) error {
	// 驗證身分失敗時，原本的錯誤包在 SecurityRequirementsError 裡，沒有實作 Unwrap。
	var security *openapi3filter.SecurityRequirementsError
	if errors.As(err, &security) {
		return errors.Join(security.Errors...)
	}
	var request *openapi3filter.RequestError
	if errors.As(err, &request) {
		return &apierr.Error{Status: http.StatusBadRequest, Code: "invalid_request", Message: request.Error()}
	}
	return err
}
