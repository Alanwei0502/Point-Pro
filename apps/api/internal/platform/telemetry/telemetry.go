// Package telemetry 設定 OpenTelemetry：每個請求的 trace，以及延遲、連線池與付款的指標。
//
// 程式只輸出標準的 OTLP，要送到哪裡由環境變數決定（見 config 的 ExportTraces、ExportMetrics）。
// 沒有設定時不送出任何資料，但仍然會產生 trace ID，log 才能依請求串起來。
package telemetry

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/sdk/trace"
)

// Service 是這個程式在監控畫面上的名稱。
const Service = "point-pro-api"

// Setup 設定全域的 TracerProvider 與 MeterProvider。exportTraces、exportMetrics 為 false 時不送出該種資料。
// 程式結束前要呼叫 shutdown，送完還在緩衝區的資料。
func Setup(ctx context.Context, version string, exportTraces, exportMetrics bool) (shutdown func(context.Context) error, err error) {
	res, err := resource.Merge(resource.Default(), resource.NewSchemaless(
		attribute.String("service.name", Service), attribute.String("service.version", version),
	))
	if err != nil {
		return nil, fmt.Errorf("建立 OpenTelemetry resource 失敗：%w", err)
	}
	traceOptions := []trace.TracerProviderOption{trace.WithResource(res)}
	metricOptions := []metric.Option{metric.WithResource(res)}
	if exportTraces {
		spans, err := otlptracehttp.New(ctx)
		if err != nil {
			return nil, fmt.Errorf("建立 trace exporter 失敗：%w", err)
		}
		traceOptions = append(traceOptions, trace.WithBatcher(spans))
	}
	if exportMetrics {
		metrics, err := otlpmetrichttp.New(ctx)
		if err != nil {
			return nil, fmt.Errorf("建立 metric exporter 失敗：%w", err)
		}
		metricOptions = append(metricOptions, metric.WithReader(metric.NewPeriodicReader(metrics, metric.WithInterval(15*time.Second))))
	}
	tracers, meters := trace.NewTracerProvider(traceOptions...), metric.NewMeterProvider(metricOptions...)
	otel.SetTracerProvider(tracers)
	otel.SetMeterProvider(meters)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	return func(ctx context.Context) error {
		return errors.Join(tracers.Shutdown(ctx), meters.Shutdown(ctx))
	}, nil
}

// HTTPClient 建立會記錄 trace 的 HTTP client，用來呼叫外部服務。
// 不把我們的 trace ID 送給對方。
func HTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:   timeout,
		Transport: otelhttp.NewTransport(http.DefaultTransport, otelhttp.WithPropagators(propagation.NewCompositeTextMapPropagator())),
	}
}
