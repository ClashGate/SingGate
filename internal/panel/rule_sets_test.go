package panel

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBundledRuleSetEndpoint(t *testing.T) {
	srv, _, _, _ := setupTestServer(t)
	req := httptest.NewRequest(http.MethodGet, "/rule-sets/ACL4SSR_UnBan_singbox.srs", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/octet-stream" ||
		rec.Header().Get("Cache-Control") != "public, max-age=3600" ||
		rec.Body.Len() < 4 || !bytes.Equal(rec.Body.Bytes()[:3], []byte("SRS")) {
		t.Fatalf("bundled rule set response: status=%d headers=%v bytes=%d", rec.Code, rec.Header(), rec.Body.Len())
	}
	req = httptest.NewRequest(http.MethodGet, "/rule-sets/missing.srs", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing rule set returned %d", rec.Code)
	}
}
