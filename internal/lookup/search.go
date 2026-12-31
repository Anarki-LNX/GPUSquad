// Package lookup finds things out for a model: it searches the internet, reads
// pages as text and calculates exactly.
package lookup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrSearch means that the search does not answer.
var ErrSearch = errors.New("the search does not answer")

// Hit is one result of a search.
type Hit struct {
	Title string `json:"title"`
	URL   string `json:"url"`
	Text  string `json:"-"`
	Date  string `json:"-"`
}

const (
	maxHits  = 8
	maxQuery = 300
)

var local = &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// Search asks SearXNG at base.
func Search(ctx context.Context, base, query string) ([]Hit, error) {
	query = strings.Join(strings.Fields(query), " ")
	if query == "" {
		return nil, errors.New("the search is empty")
	}
	query = cut(query, maxQuery)
	r, err := http.NewRequestWithContext(ctx, "GET", strings.TrimSuffix(base, "/")+"/search?"+url.Values{"q": {query}, "format": {"json"}}.Encode(), nil)
	if err != nil {
		return nil, err
	}
	res, err := local.Do(r)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSearch, err)
	}
	defer res.Body.Close()
	var out struct {
		Results []struct{ Title, URL, Content, PublishedDate string }
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: %s", ErrSearch, res.Status)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSearch, err)
	}
	hits := []Hit{}
	for _, x := range out.Results {
		if u, err := url.Parse(x.URL); err != nil || u.Scheme != "https" && u.Scheme != "http" || len(x.URL) > 2000 {
			continue
		}
		date, _, _ := strings.Cut(x.PublishedDate, "T")
		if hits = append(hits, Hit{Title: cut(clean(x.Title), 150), URL: x.URL, Text: cut(clean(x.Content), 350), Date: date}); len(hits) == maxHits {
			break
		}
	}
	return hits, nil
}

func clean(s string) string { return strings.Join(strings.Fields(s), " ") }

func cut(s string, limit int) string {
	if r := []rune(s); len(r) > limit {
		return string(r[:limit-1]) + "…"
	}
	return s
}
