package api

import (
	"encoding/json"
	"os"
	"path"
	"testing"

	"kiserver/internal/brand"
)

// The browser asks for the icons before anybody has logged in.
func TestIconsWithoutLogin(t *testing.T) {
	s, _ := newServer(t, true)
	s.Web = os.DirFS("../../web/public")
	c := &client{t: t, h: s.Handler()}
	for name, kind := range map[string]string{
		"favicon.svg": "image/svg+xml", "favicon.ico": "image/x-icon", "manifest.webmanifest": "application/manifest+json",
		"apple-touch-icon.png": "image/png", "icon-192.png": "image/png", "icon-512.png": "image/png",
	} {
		w := c.do("GET", "/icons/"+name, "")
		c.want(name, 200, w)
		if got := w.Header().Get("Content-Type"); got != kind {
			t.Errorf("%s: type %q, want %q", name, got, kind)
		}
		if got := w.Header().Get("Cache-Control"); got != "public, max-age=86400" {
			t.Errorf("%s: cache %q", name, got)
		}
	}
	missing := c.do("GET", "/icons/none.ico", "")
	c.want("missing icon", 404, missing)
	if got := missing.Header().Get("Cache-Control"); got != "" {
		t.Errorf("a missing icon must not be kept: %q", got)
	}

	var manifest struct {
		Name  string `json:"name"`
		Short string `json:"short_name"`
		Icons []struct {
			Src string `json:"src"`
		} `json:"icons"`
	}
	if err := json.Unmarshal(c.do("GET", "/icons/manifest.webmanifest", "").Body.Bytes(), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Name != brand.Title || manifest.Short != brand.Title || len(manifest.Icons) != 2 {
		t.Errorf("manifest: %+v, want the name %s", manifest, brand.Title)
	}
	for _, i := range manifest.Icons {
		c.want(i.Src, 200, c.do("GET", path.Join("/icons", i.Src), ""))
	}
}
