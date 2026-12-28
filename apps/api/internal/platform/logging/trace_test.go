package logging

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/sdk/trace"
)

func TestTraceID(t *testing.T) {
	var out bytes.Buffer
	logger := slog.New(traceHandler{slog.NewJSONHandler(&out, nil)}).With("a", 1).WithGroup("g")

	logger.InfoContext(t.Context(), "沒有請求")
	if strings.Contains(out.String(), "trace_id") {
		t.Errorf("沒有 trace 時不應該有 trace_id：%s", &out)
	}
	out.Reset()

	ctx, span := trace.NewTracerProvider().Tracer("test").Start(t.Context(), "request")
	defer span.End()
	logger.InfoContext(ctx, "請求中")
	if id := span.SpanContext().TraceID().String(); !strings.Contains(out.String(), id) {
		t.Errorf("log 應該有 trace ID %s：%s", id, &out)
	}
}
