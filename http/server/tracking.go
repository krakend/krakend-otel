package server

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"go.opentelemetry.io/otel/attribute"
	semconv "go.opentelemetry.io/otel/semconv/v1.21.0"
	v127 "go.opentelemetry.io/otel/semconv/v1.27.0"
	"go.opentelemetry.io/otel/trace"
)

type KrakenDContextTrackingTypeKey string

const (
	// KrakenDContextOTELStrKey is a special key to be used when there
	// is no way to obtain the span context from an inner context
	// (like when gin has not the fallback option enabled in the engine).
	krakenDContextTrackingStrKey KrakenDContextTrackingTypeKey = "KrakendD-Context-OTEL"
)

// clientDisconnectedAttr replaces the response status code of the requests
// whose client closed the connection before getting the response
var clientDisconnectedAttr = v127.ErrorTypeKey.String("client_disconnected")

type tracking struct {
	startTime time.Time
	ctx       context.Context
	span      trace.Span

	latencyInSecs      float64
	responseSize       int
	responseStatus     int
	responseHeaders    map[string][]string
	writeErrs          []error
	endpointPattern    string
	isHijacked         bool
	clientDisconnected bool
	// statusSent tells whether the status code was written while the client was
	// still connected, as in a streaming response that loses its client
	statusSent         bool
	metricsStaticAttrs []attribute.KeyValue
	tracesStaticAttrs  []attribute.KeyValue
	hijackedErr        error
}

func (t *tracking) EndpointPattern() string {
	if t.endpointPattern != "" {
		return t.endpointPattern
	}
	if t.isHijacked {
		return "Upgraded Connection"
	}
	return strconv.Itoa(t.responseStatus) + " " + http.StatusText(t.responseStatus)
}

// statusAttr returns the attribute that tells how the request ended: the response
// status code, or the client disconnection when the client left before the status
// code was sent
func (t *tracking) statusAttr() attribute.KeyValue {
	if t.clientDisconnected && !t.statusSent {
		return clientDisconnectedAttr
	}
	return semconv.HTTPResponseStatusCode(t.responseStatus)
}

// lostClientAfterStatus tells whether the client left after the status code was
// sent, so the status code is reported together with the client disconnection
func (t *tracking) lostClientAfterStatus() bool {
	return t.clientDisconnected && t.statusSent
}

func (t *tracking) MetricsStaticAttributes() []attribute.KeyValue {
	return t.metricsStaticAttrs
}

func (t *tracking) TracesStaticAttributes() []attribute.KeyValue {
	return t.tracesStaticAttrs
}

func newTracking() *tracking {
	return &tracking{
		responseStatus: 200,
	}
}

func fromContext(ctx context.Context) *tracking {
	v := ctx.Value(krakenDContextTrackingStrKey)
	if v != nil {
		t, _ := v.(*tracking)
		return t
	}
	return nil
}

// SetEndpointPattern allows to set the endpoint attribute once it
// has been matched down the http handling pipeline.
func SetEndpointPattern(ctx context.Context, endpointPattern string) {
	if t := fromContext(ctx); t != nil {
		t.endpointPattern = endpointPattern
	}
}

// SetStaticAttributtes allows to set metrics and traces static attributes in
// the request context
func SetStaticAttributtes(ctx context.Context, metricAttrs, tracesAttrs []attribute.KeyValue) {
	if t := fromContext(ctx); t != nil {
		t.metricsStaticAttrs = metricAttrs
		t.tracesStaticAttrs = tracesAttrs
	}
}

func (t *tracking) Start() {
	t.startTime = time.Now()
}

func (t *tracking) Finish() {
	t.latencyInSecs = float64(time.Since(t.startTime)) / float64(time.Second)
}
