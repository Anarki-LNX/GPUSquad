// Tests with small invented files, including broken ones.
package gguf

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func file(t *testing.T, build func(w func(...any), text func(string))) string {
	t.Helper()
	var b bytes.Buffer
	w := func(values ...any) {
		for _, v := range values {
			binary.Write(&b, binary.LittleEndian, v)
		}
	}
	build(w, func(s string) { w(uint64(len(s))); b.WriteString(s) })
	path := filepath.Join(t.TempDir(), "m.gguf")
	os.WriteFile(path, b.Bytes(), 0o600)
	return path
}

func TestRead(t *testing.T) {
	path := file(t, func(w func(...any), text func(string)) {
		w(uint32(0x46554747), uint32(3), uint64(2), uint64(6))
		text("general.architecture")
		w(uint32(8))
		text("x")
		text("tokens")
		w(uint32(9), uint32(8), uint64(2))
		text("a")
		text("bc")
		text("x.block_count")
		w(uint32(4), uint32(10))
		text("x.attention.head_count")
		w(uint32(4), uint32(8))
		text("x.attention.head_count_kv")
		w(uint32(4), uint32(2))
		text("x.embedding_length")
		w(uint32(4), uint32(512))
		text("blk.0")
		w(uint32(1), uint64(4), uint32(0), uint64(0))
		text("per_layer_token_embd.weight")
		w(uint32(1), uint64(4), uint32(0), uint64(64))
	})
	i, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if i.Arch != "x" || i.Layers != 10 || i.KVBytesPerToken != 10*2*64*4 || i.Table == 0 {
		t.Errorf("%+v", i)
	}
}

// NemoChonk keeps the conversation only in some of its layers.
func TestHeadsOfEachLayer(t *testing.T) {
	path := file(t, func(w func(...any), text func(string)) {
		w(uint32(0x46554747), uint32(3), uint64(0), uint64(4))
		text("general.architecture")
		w(uint32(8))
		text("x")
		text("x.block_count")
		w(uint32(4), uint32(4))
		text("x.attention.head_count_kv")
		w(uint32(9), uint32(5), uint64(4), int32(0), int32(1), int32(0), int32(2))
		text("x.attention.key_length")
		w(uint32(4), uint32(256))
	})
	if i, err := Read(path); err != nil || i.KVBytesPerToken != 3*256*4 {
		t.Errorf("%+v %v", i, err)
	}
}

// Inkling 2 Mini runs some layers several times and remembers each pass.
func TestLoop(t *testing.T) {
	path := file(t, func(w func(...any), text func(string)) {
		number := func(key string, n uint32) { text("x." + key); w(uint32(4), n) }
		w(uint32(0x46554747), uint32(3), uint64(0), uint64(9))
		text("general.architecture")
		w(uint32(8))
		text("x")
		number("block_count", 4)
		number("attention.head_count_kv", 2)
		number("attention.key_length", 64)
		number("loop.start", 1)
		number("loop.end", 3)
		number("loop.count", 3)
		number("attention.sliding_window", 1024)
		text("x.attention.sliding_window_pattern")
		w(uint32(9), uint32(7), uint64(4), []byte{1, 0, 1, 0})
	})
	i, err := Read(path) // 4 layers, 8 visits, half of them with a window
	if one := int64(2 * 64 * 4); err != nil || i.Loop != (Loop{1, 3, 3, 4 * one * 2048}) || i.KVBytesPerToken != 4*one {
		t.Errorf("%+v %v", i, err)
	}
}

// The first step needs no card, unless the last one uses the same numbers.
func TestFirstAndLastStep(t *testing.T) {
	for _, last := range []string{"output.weight", "blk.0"} {
		path := file(t, func(w func(...any), text func(string)) {
			w(uint32(0x46554747), uint32(3), uint64(2), uint64(0))
			text("token_embd.weight")
			w(uint32(1), uint64(4), uint32(0), uint64(0))
			text(last)
			w(uint32(1), uint64(4), uint32(0), uint64(16))
			w(make([]byte, 100))
		})
		i, err := Read(path)
		if own := last == "output.weight"; err != nil || own != (i.Input == 16) || own != (i.Output > 0) || !own && i.Input != 0 {
			t.Errorf("%s: %+v %v", last, i, err)
		}
	}
}

// Qwen4 remembers every token only in some of its layers, the others keep a
// small state. Each layer has its own size.
func TestLayersDiffer(t *testing.T) {
	path := file(t, func(w func(...any), text func(string)) {
		number := func(key string, n uint32) { text("x." + key); w(uint32(4), n) }
		w(uint32(0x46554747), uint32(3), uint64(3), uint64(6))
		text("general.architecture")
		w(uint32(8))
		text("x")
		number("block_count", 3)
		number("attention.head_count_kv", 2)
		number("attention.key_length", 256)
		number("attention.indexer.key_length", 128)
		text("x.attention.recurrent_layers")
		w(uint32(9), uint32(7), uint64(3), []byte{1, 1, 0})
		for i, name := range []string{"blk.0.a", "blk.2.b", "blk.0.c"} {
			text(name)
			w(uint32(1), uint64(4), uint32(0), uint64(i*32))
		}
		w(make([]byte, 100))
	})
	i, err := Read(path)
	if err != nil || i.KVBytesPerToken != 2560 || !slices.Equal(i.KV, []int64{0, 0, 2560}) {
		t.Errorf("%+v %v", i, err)
	}
	if len(i.LayerBytes) != 3 || i.LayerBytes[0] <= 32 || i.LayerBytes[1] != 0 || i.LayerBytes[2] != 32 {
		t.Errorf("%v", i.LayerBytes)
	}
}

func TestBrokenFilesAreRefused(t *testing.T) {
	huge := file(t, func(w func(...any), _ func(string)) {
		w(uint32(0x46554747), uint32(3), uint64(1), uint64(1), uint64(1)<<60)
	})
	short := file(t, func(w func(...any), _ func(string)) { w(uint32(0x46554747), uint32(3), uint64(1)) })
	other := file(t, func(w func(...any), _ func(string)) { w(uint32(1), uint32(3)) })
	for _, p := range []string{huge, short, other} {
		if _, err := Read(p); err == nil {
			t.Error("accepted", p)
		}
	}
}
