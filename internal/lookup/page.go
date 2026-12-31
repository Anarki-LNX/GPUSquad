package lookup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
	"golang.org/x/net/html/charset"
)

// ErrAddress means that an address may not be opened.
var ErrAddress = errors.New("this address may not be opened")

// Page is a page of the internet as plain text.
type Page struct {
	Title, URL, Text string
	Links            []string
}

const (
	maxPage  = 5 << 20
	maxLinks = 300
)

// closed are networks that are public by their form but not in fact.
var closed = []netip.Prefix{netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/48"), netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("2001::/32")}

// public says whether an address lies in the internet and not at home.
func public(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() {
		return false
	}
	for _, p := range closed {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// allowed is replaced in tests, which have no internet.
var allowed = func(a netip.Addr) bool { return public(a) && !atHome(a, ownNetworks()) }

// ownNetworks are the networks this computer is part of right now.
func ownNetworks() []netip.Prefix {
	list, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var out []netip.Prefix
	for _, a := range list {
		if n, err := netip.ParsePrefix(a.String()); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// atHome recognises public addresses of the own house. With IPv6 every device has
// one, and a provider gives a house 256 networks (/56), of which this computer
// only sees its own.
func atHome(a netip.Addr, own []netip.Prefix) bool {
	a = a.Unmap()
	for _, n := range own {
		here := n.Addr().Unmap()
		if here.Is4() != a.Is4() || !public(here) {
			continue
		}
		bits := n.Bits()
		if here.Is6() {
			bits = min(bits, 56)
		}
		if p, err := here.Prefix(bits); err == nil && p.Contains(a) {
			return true
		}
	}
	return false
}

// reader checks the address after the name was resolved, right before the
// connection, so that no name can point into the home network. It never uses a proxy.
var reader = &http.Client{Timeout: 20 * time.Second,
	Transport: &http.Transport{TLSHandshakeTimeout: 8 * time.Second, MaxIdleConnsPerHost: 1, IdleConnTimeout: 20 * time.Second, DialContext: (&net.Dialer{Timeout: 8 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		a, err := netip.ParseAddrPort(address)
		if err != nil || !allowed(a.Addr()) {
			return ErrAddress
		}
		return nil
	}}).DialContext},
	CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 {
			return errors.New("too many redirects")
		}
		return check(r.URL)
	}}

func check(u *url.URL) error {
	if u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.User != nil {
		return ErrAddress
	}
	return nil
}

// Read fetches a page and returns what a person would read there.
func Read(ctx context.Context, address string) (Page, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || check(u) != nil {
		return Page{}, ErrAddress
	}
	r, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return Page{}, err
	}
	r.Header.Set("User-Agent", "Mozilla/5.0 (compatible; reader)")
	r.Header.Set("Accept", "text/html,text/plain;q=0.9,application/json;q=0.8")
	r.Header.Set("Accept-Language", "de,en;q=0.7")
	res, err := reader.Do(r)
	if err != nil {
		if errors.Is(err, ErrAddress) {
			return Page{}, ErrAddress
		}
		return Page{}, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Page{}, fmt.Errorf("the page answers %s", res.Status)
	}
	kind, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type")) // unknown is refused below
	body := io.LimitReader(res.Body, maxPage)
	p := Page{URL: res.Request.URL.String()}
	switch kind {
	case "text/html", "application/xhtml+xml":
		in, err := charset.NewReader(body, res.Header.Get("Content-Type"))
		if err != nil {
			return Page{}, err
		}
		doc, err := html.Parse(in)
		if err != nil {
			return Page{}, err
		}
		extract(doc, res.Request.URL, &p)
	case "text/plain", "text/markdown", "text/csv", "application/json":
		b, err := io.ReadAll(body)
		if err != nil {
			return Page{}, err
		}
		p.Text = strings.ToValidUTF8(string(b), "")
	default:
		return Page{}, fmt.Errorf("this is %s and not a page with text", cut(kind, 60))
	}
	return p, nil
}

// silent contains nothing that belongs to the text of a page.
var silent = map[atom.Atom]bool{atom.Script: true, atom.Style: true, atom.Noscript: true, atom.Svg: true, atom.Nav: true, atom.Footer: true, atom.Aside: true, atom.Form: true, atom.Iframe: true, atom.Template: true, atom.Button: true, atom.Select: true, atom.Dialog: true}

// block begins a new line.
var block = map[atom.Atom]bool{atom.P: true, atom.Div: true, atom.Section: true, atom.Article: true, atom.Br: true, atom.Tr: true, atom.Ul: true, atom.Ol: true, atom.Table: true, atom.Blockquote: true, atom.Pre: true, atom.Dt: true, atom.Dd: true, atom.Header: true, atom.Main: true, atom.Figcaption: true}

func extract(doc *html.Node, base *url.URL, p *Page) {
	var b strings.Builder
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
			return
		}
		if n.Type == html.ElementNode {
			if n.DataAtom == atom.Title {
				if p.Title == "" && n.FirstChild != nil {
					p.Title = cut(clean(n.FirstChild.Data), 150)
				}
				return
			}
			if silent[n.DataAtom] {
				return
			}
			for _, a := range n.Attr {
				if a.Key == "hidden" || a.Key == "aria-hidden" && a.Val == "true" {
					return
				}
				if n.DataAtom == atom.A && a.Key == "href" && len(p.Links) < maxLinks {
					if to, err := base.Parse(a.Val); err == nil && check(to) == nil && len(to.String()) < 1000 {
						to.Fragment = ""
						p.Links = append(p.Links, to.String())
					}
				}
			}
			switch n.DataAtom {
			case atom.H1, atom.H2, atom.H3, atom.H4:
				b.WriteString("\n\n# ")
			case atom.Li:
				b.WriteString("\n- ")
			case atom.Td, atom.Th:
				b.WriteString(" | ")
			default:
				if block[n.DataAtom] {
					b.WriteString("\n")
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if n.Type == html.ElementNode && (block[n.DataAtom] || n.DataAtom == atom.H1 || n.DataAtom == atom.H2 || n.DataAtom == atom.H3) {
			b.WriteString("\n")
		}
	}
	walk(doc)
	// The main part of a page is often marked; then the rest is only decoration.
	if main := find(doc, atom.Main); main != nil {
		whole := b.String()
		b.Reset()
		walk(main)
		if len(b.String()) < 500 {
			b.Reset()
			b.WriteString(whole)
		}
	}
	var lines []string
	for l := range strings.Lines(b.String()) {
		if l = clean(l); l != "" && l != "-" && l != "#" && l != "|" {
			lines = append(lines, l)
		}
	}
	p.Text = strings.Join(lines, "\n")
}

func find(n *html.Node, what atom.Atom) *html.Node {
	if n.Type == html.ElementNode && n.DataAtom == what {
		return n
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		if f := find(c, what); f != nil {
			return f
		}
	}
	return nil
}
