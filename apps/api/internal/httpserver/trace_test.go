package httpserver_test

import (
	"net/http"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/Alanwei0502/takotable/apps/api/internal/apitest"
)

func TestRequestTraces(t *testing.T) {
	spans := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(trace.NewTracerProvider(trace.WithSpanProcessor(spans)))
	t.Cleanup(func() { otel.SetTracerProvider(previous) })
	api := apitest.WithoutDB(t)

	// 健康檢查與即時更新的長連線不記錄。
	api.Do(t, apitest.Request{Method: http.MethodGet, Path: "/healthz"})
	api.Do(t, apitest.Request{Method: http.MethodGet, Path: "/brands/sushi-go/locations/main/events"})
	if n := len(spans.Ended()); n != 0 {
		t.Fatalf("不應該有 trace，收到 %d 個", n)
	}

	// 名稱用路由樣板，不同品牌的請求才能一起統計。
	api.Do(t, apitest.Request{Method: http.MethodGet, Path: "/brands/sushi-go"})
	ended := spans.Ended()
	if len(ended) != 1 || ended[0].Name() != "GET /brands/:brand" {
		t.Fatalf("預期一個 GET /brands/:brand，收到 %v", ended)
	}
}
