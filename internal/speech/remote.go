package speech

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"kiserver/internal/module"
)

// Remote uses the service of the module.
type Remote struct{ Socket string }

func (r Remote) ask(ctx context.Context, method, path string, body []byte) (*http.Response, error) {
	c := http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", r.Socket)
	}}}
	q, err := http.NewRequestWithContext(ctx, method, "http://sprache"+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	res, err := c.Do(q)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %v", ErrMissing, err)
	}
	if res.StatusCode != http.StatusOK {
		why, _ := io.ReadAll(io.LimitReader(res.Body, 500)) // only for the log
		res.Body.Close()
		return nil, fmt.Errorf("%w: %s: %s", ErrFailed, res.Status, bytes.TrimSpace(why))
	}
	return res, nil
}

// Ready implements Engine.
func (r Remote) Ready(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	res, err := r.ask(ctx, "GET", "/ready", nil)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrMissing, err)
	}
	return res.Body.Close()
}

// Run implements Engine.
func (r Remote) Run(ctx context.Context, card string, tell func(part string)) error {
	res, err := r.ask(ctx, "POST", "/run?device="+url.QueryEscape(card), nil)
	// The connection says nothing about the memory, so ask until it is free.
	defer func() {
		end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		if res, err := r.ask(end, "POST", "/rest", nil); err == nil {
			res.Body.Close()
		}
	}()
	if err != nil {
		return err
	}
	defer res.Body.Close()
	d := json.NewDecoder(res.Body)
	for {
		var n news
		if err := d.Decode(&n); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("%w: the service has ended: %v", ErrFailed, err)
		}
		if n.Error != "" {
			return fmt.Errorf("%w: %s", ErrFailed, n.Error)
		}
		tell(n.Part)
	}
}

// Hear implements Engine.
func (r Remote) Hear(ctx context.Context, sound []byte) (string, error) {
	res, err := r.ask(ctx, "POST", "/hear", sound)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var a words
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&a); err != nil {
		return "", fmt.Errorf("%w: %v", ErrFailed, err)
	}
	return a.Text, nil
}

// Speak implements Engine.
func (r Remote) Speak(ctx context.Context, text, lang string, out func([]byte) error) error {
	body, err := json.Marshal(words{text, lang})
	if err != nil {
		return err
	}
	res, err := r.ask(ctx, "POST", "/speak", body)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return pass(res.Body, out)
}

// End implements Engine.
func (r Remote) End(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return module.Ask(ctx, r.Socket, "POST", "/end")
}
