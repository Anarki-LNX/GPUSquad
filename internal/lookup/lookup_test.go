// Tests without internet: the pages and the search are served here.
package lookup

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestCalculate(t *testing.T) {
	for formula, want := range map[string]string{
		"2850*0.32 + 6650*0.08":       "1444",
		"18000/(5700*0.32+3800*0.08)": "8.45864661654",
		"-(2+3)*4":                    "-20",
		"pow(2, 10) + sqrt(16) % 3":   "1025",
		"round(14000/1444, 1)":        "9.7",
		"0.1+0.2":                     "0.3",
		"sum(1,2,3) × 2 − max(1, 5)":  "7",
	} {
		if got, err := Calculate(formula); err != nil || got != want {
			t.Errorf("%s = %s, want %s (%v)", formula, got, want, err)
		}
	}
	for _, bad := range []string{"", "1/0", "2^3", "os.Exit(1)", "func(){}()", "a+1", `"x"`, "sqrt(-1)", "sqrt(1,2)", "1e999*1", strings.Repeat("1+", 600) + "1"} {
		if got, err := Calculate(bad); err == nil {
			t.Errorf("%q must fail, got %s", bad, got)
		}
	}
}

func TestSeveralFormulas(t *testing.T) {
	for text, want := range map[string]string{
		"9*10, 9*0.3, max(1, 2)": "9*10|9*0.3|max(1, 2)",
		"1+2; 3+4;":              "1+2|3+4",
		"1+2\n3+4":               "1+2|3+4",
		"1,5+2":                  "", // a German decimal number, not 1 and 5+2
		"6*7":                    "6*7",
	} {
		if got := strings.Join(Split(text), "|"); got != want {
			t.Errorf("%q: %s, want %s", text, got, want)
		}
	}
}

func TestOwnPublicAddresses(t *testing.T) {
	own := []netip.Prefix{netip.MustParsePrefix("2a00:1234:5678:5601:1:2:3:4/64"), netip.MustParsePrefix("192.168.1.50/24"), netip.MustParsePrefix("fe80::1/64")}
	for a, want := range map[string]bool{"2a00:1234:5678:5601::99": true, "2a00:1234:5678:56ff::1": true, "2a00:1234:5678:5701::1": false, "2620:fe::fe": false, "9.9.9.9": false} {
		if got := atHome(netip.MustParseAddr(a), own); got != want {
			t.Errorf("%s: %v", a, got)
		}
	}
}

func TestOnlyTheInternet(t *testing.T) {
	for _, a := range []string{"127.0.0.1", "192.168.1.1", "10.0.0.5", "172.17.0.1", "169.254.169.254", "0.0.0.0", "::1", "fe80::1", "fd00::1", "::ffff:192.168.1.1", "100.64.0.1", "64:ff9b::c0a8:101", "2002:c0a8:101::1", "224.0.0.1"} {
		if public(netip.MustParseAddr(a)) {
			t.Errorf("%s belongs to the home network", a)
		}
	}
	for _, a := range []string{"9.9.9.9", "2620:fe::fe"} {
		if !public(netip.MustParseAddr(a)) {
			t.Errorf("%s is public", a)
		}
	}
	home := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("secret")) }))
	defer home.Close()
	for _, address := range []string{home.URL, strings.Replace(home.URL, "127.0.0.1", "localhost", 1), "file:///etc/passwd", "http://name:word@example.com/", "ftp://example.com", ""} {
		if p, err := Read(t.Context(), address); !errors.Is(err, ErrAddress) {
			t.Errorf("%s was opened: %q %v", address, p.Text, err)
		}
	}
}

func TestReadAndSearch(t *testing.T) {
	allowed = func(netip.Addr) bool { return true }
	defer func() { allowed = public }()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/search":
			if r.URL.Query().Get("q") != "strom preis" || r.URL.Query().Get("format") != "json" {
				w.WriteHeader(400)
				return
			}
			w.Write([]byte(`{"results":[{"title":"A  B","url":"https://a.de/x","content":"viel\n Text","publishedDate":"2026-12-01T00:00:00"},{"title":"böse","url":"javascript:alert(1)"}]}`))
		case "/bild":
			w.Header().Set("Content-Type", "image/png")
		case "/weg":
			http.Redirect(w, r, "file:///etc/passwd", http.StatusFound)
		default:
			w.Header().Set("Content-Type", "text/html; charset=iso-8859-1")
			w.Write([]byte("<title>Preise f\xfcr Strom</title><nav>Men\xfc</nav><script>alert(1)</script><h1>Heute</h1><p>Der Preis ist <b>32</b> Cent.</p><ul><li>eins<li>zwei</ul><p hidden>versteckt</p><a href='/mehr#x'>mehr</a><footer>Impressum</footer>"))
		}
	}))
	defer s.Close()
	p, err := Read(t.Context(), s.URL+"/seite")
	if err != nil || p.Title != "Preise für Strom" || p.Text != "# Heute\nDer Preis ist 32 Cent.\n- eins\n- zwei\nmehr" || len(p.Links) != 1 || p.Links[0] != s.URL+"/mehr" {
		t.Errorf("%+v %v", p, err)
	}
	for _, path := range []string{"/bild", "/weg"} {
		if _, err := Read(t.Context(), s.URL+path); err == nil {
			t.Errorf("%s must fail", path)
		}
	}
	hits, err := Search(t.Context(), s.URL, " strom   preis ")
	if err != nil || len(hits) != 1 || hits[0].Title != "A B" || hits[0].Text != "viel Text" || hits[0].Date != "2026-12-01" {
		t.Errorf("%+v %v", hits, err)
	}
	s.Close()
	if _, err := Search(t.Context(), s.URL, "x"); !errors.Is(err, ErrSearch) {
		t.Error(err)
	}
}
