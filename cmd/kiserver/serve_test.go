package main

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"kiserver/internal/brand"
	"kiserver/internal/cert"
)

func TestCertificatePageHasTheIcon(t *testing.T) {
	ca, err := cert.Load(t.TempDir(), brand.Name, func() []string { return []string{"localhost"} })
	if err != nil {
		t.Fatal(err)
	}
	h := certificatePage(ca, "8443", os.DirFS("../../web/public"))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/favicon.ico", nil))
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/x-icon" {
		t.Errorf("icon: %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), brand.Title) {
		t.Errorf("page: %d", w.Code)
	}
}
