package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/krakend/krakend-otel/v2/config"
	"github.com/krakend/krakend-otel/v2/state"
)

func BenchmarkTrackingHandler_ServeHTTP(b *testing.B) {
	tracer := sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.AlwaysSample())).Tracer("bench")
	meter := sdkmetric.NewMeterProvider(sdkmetric.WithReader(sdkmetric.NewManualReader())).Meter("bench")
	h := &trackingHandler{
		next: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
		metrics: newMetricsHTTP(meter, nil, ""),
		traces:  newTracesHTTP(tracer, nil, false, nil, nil),
		config:  state.NewConfig(&config.ConfigData{}),
	}
	req := httptest.NewRequest(http.MethodGet, "/foo", http.NoBody)
	w := httptest.NewRecorder()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.ServeHTTP(w, req)
	}
}
