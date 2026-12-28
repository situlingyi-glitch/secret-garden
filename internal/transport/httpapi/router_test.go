package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/secret-garden/secret-garden/internal/platform/httpserver"
)

func newTestEngine(deps []httpserver.Dependency) *gin.Engine {
	gin.SetMode(gin.TestMode)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(Options{Logger: log, Readiness: deps})
}

func doRequest(t *testing.T, engine *gin.Engine, method, path string) (*httptest.ResponseRecorder, httpserver.Envelope) {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	var body httpserver.Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("响应不是合法 JSON: %v, body=%s", err, rec.Body.String())
	}
	return rec, body
}

func TestHealthz(t *testing.T) {
	engine := newTestEngine(nil)
	rec, body := doRequest(t, engine, nethttp.MethodGet, "/healthz")
	if rec.Code != nethttp.StatusOK || body.Code != "OK" {
		t.Fatalf("healthz 期望 200/OK，实际 %d/%s", rec.Code, body.Code)
	}
	if body.RequestID == "" || body.ServerTime == "" {
		t.Fatalf("响应缺少 request_id / server_time: %+v", body)
	}
	if rec.Header().Get("X-Request-Id") == "" {
		t.Fatal("响应头缺少 X-Request-Id")
	}
}

func TestReadyz(t *testing.T) {
	engine := newTestEngine([]httpserver.Dependency{
		{Name: "postgres", Ping: func(context.Context) error { return nil }},
		{Name: "redis", Ping: func(context.Context) error { return nil }},
	})
	rec, body := doRequest(t, engine, nethttp.MethodGet, "/readyz")
	if rec.Code != nethttp.StatusOK || body.Code != "OK" {
		t.Fatalf("readyz 期望 200/OK，实际 %d/%s", rec.Code, body.Code)
	}

	engine = newTestEngine([]httpserver.Dependency{
		{Name: "postgres", Ping: func(context.Context) error { return errors.New("connection refused") }},
	})
	rec, body = doRequest(t, engine, nethttp.MethodGet, "/readyz")
	if rec.Code != nethttp.StatusServiceUnavailable || body.Code != "NOT_READY" {
		t.Fatalf("依赖失败时期望 503/NOT_READY，实际 %d/%s", rec.Code, body.Code)
	}
}

func TestPlaceholderRoutesReturnNotImplemented(t *testing.T) {
	engine := newTestEngine(nil)
	cases := []struct{ method, path string }{
		{nethttp.MethodPost, "/api/v1/auth/register"},
		{nethttp.MethodGet, "/api/v1/config/region"},
		{nethttp.MethodGet, "/api/v1/dramas"},
		{nethttp.MethodPost, "/api/v1/unlocks"},
		{nethttp.MethodGet, "/api/v1/wallet"},
		{nethttp.MethodPost, "/api/v1/orders"},
		{nethttp.MethodPost, "/api/v1/posts/drafts"},
		{nethttp.MethodGet, "/api/v1/admin/settlement/preview"},
	}
	for _, tc := range cases {
		rec, body := doRequest(t, engine, tc.method, tc.path)
		if rec.Code != nethttp.StatusNotImplemented || body.Code != "NOT_IMPLEMENTED" {
			t.Fatalf("%s %s 期望 501/NOT_IMPLEMENTED，实际 %d/%s", tc.method, tc.path, rec.Code, body.Code)
		}
	}
}

func TestUnknownRouteReturnsNotFound(t *testing.T) {
	engine := newTestEngine(nil)
	rec, body := doRequest(t, engine, nethttp.MethodGet, "/api/v1/not-exists")
	if rec.Code != nethttp.StatusNotFound || body.Code != "NOT_FOUND" {
		t.Fatalf("未知路由期望 404/NOT_FOUND，实际 %d/%s", rec.Code, body.Code)
	}
}
