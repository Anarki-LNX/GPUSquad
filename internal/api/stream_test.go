package api

import (
	"bufio"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A model can think for longer than a browser may take to accept an event.
func TestStreamSurvivesAPause(t *testing.T) {
	old := writeTime
	writeTime = 50 * time.Millisecond
	defer func() { writeTime = old }()
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		send := eventWriter(w)
		send("text", "eins")
		time.Sleep(300 * time.Millisecond)
		send("text", "zwei")
	}))
	s.EnableHTTP2 = true
	s.StartTLS()
	defer s.Close()
	res, err := s.Client().Get(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil || res.ProtoMajor != 2 || !strings.Contains(string(b), "zwei") {
		t.Errorf("HTTP/%d %q %v", res.ProtoMajor, b, err)
	}
}

// Nothing may happen on the machine for longer than that as well.
func TestStateSurvivesAPause(t *testing.T) {
	old := writeTime
	writeTime = 50 * time.Millisecond
	defer func() { writeTime = old }()
	api, h := newServer(t, false)
	s := httptest.NewUnstartedServer(h)
	s.EnableHTTP2 = true
	s.StartTLS()
	defer s.Close()
	defer s.CloseClientConnections()
	res, err := s.Client().Get(s.URL + "/api/v1/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	go func() {
		time.Sleep(50 * time.Millisecond)
		api.Backend.Events().Publish("state", []byte(`"eins"`))
		time.Sleep(300 * time.Millisecond)
		api.Backend.Events().Publish("state", []byte(`"zwei"`))
	}()
	lines := bufio.NewScanner(res.Body)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		if lines.Text() == `data: "zwei"` {
			return
		}
	}
	t.Errorf("HTTP/%d ended early: %v", res.ProtoMajor, lines.Err())
}
