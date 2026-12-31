// Tests that secrets cannot be read or moved.
package secret

import (
	"bytes"
	"testing"
)

func TestBox(t *testing.T) {
	dir := t.TempDir()
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	data := a.Seal("sk-geheim", "openai")
	if bytes.Contains(data, []byte("geheim")) {
		t.Error("not encrypted")
	}
	b, _ := Open(dir) // after a restart
	if text, err := b.Open(data, "openai"); err != nil || text != "sk-geheim" {
		t.Error(text, err)
	}
	if _, err := b.Open(data, "https://evil.example"); err == nil {
		t.Error("a key must not work for another address")
	}
	c, _ := Open(t.TempDir())
	if _, err := c.Open(data, "openai"); err == nil {
		t.Error("another installation must not read it")
	}
}
