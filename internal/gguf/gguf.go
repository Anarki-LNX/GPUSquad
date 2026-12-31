// Package gguf reads the description at the beginning of model files. The files
// come from strangers, so every length is checked before it is believed.
package gguf

import (
	"bufio"
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
)

// Info is what the program needs to know about a file.
type Info struct {
	Arch, Name, License string
	Layers              int64
	KVBytesPerToken     int64 // memory of one token of context, 0 when unknown
	Context             int64 // longest conversation it was trained for, 0 when unknown
	Table               int64 // bytes of a table that is only looked up, it need not be on a card
	Input               int64 // bytes of the first step, which the engine always does in the system memory
	Output              int64 // bytes of the last step, 0 when it shares them with the first
	Loop                Loop
	Extra               int64   // layers at the end that can guess the next tokens
	LayerBytes          []int64 // size of each layer, as far as it is in this file
	KV                  []int64 // memory of each layer for one token, 0: a layer that only keeps a small state
	CanHush             bool    // it can be asked to answer without thinking first
}

// Loop says that a model runs the layers from Start to before End several times.
// Every pass remembers the conversation on its own, the weights are the same.
type Loop struct {
	Start, End, Passes int64
	KVBytes            int64 // memory for a conversation of any length, beside KVBytesPerToken
}

// diskTensor is the table that Qwen4 looks up only now and then.
const diskTensor = "per_layer_token_embd"

const (
	maxLayers  = 4096
	maxString  = 1 << 24
	maxEntries = 1 << 26
	maxTensors = 1 << 17 // the largest models have some thousands
)

var errFormat = errors.New("not a valid GGUF file")

type reader struct {
	list []int64 // the last value, when it was a list of whole numbers
	r    *bufio.Reader
	err  error
}

func (r *reader) skip(n uint64) {
	for n > 0 && r.err == nil {
		step := min(n, 1<<20)
		_, r.err = r.r.Discard(int(step))
		n -= step
	}
}

func (r *reader) u32() uint32 {
	var b [4]byte
	if r.err == nil {
		_, r.err = io.ReadFull(r.r, b[:])
	}
	return binary.LittleEndian.Uint32(b[:])
}

func (r *reader) u64() uint64 {
	var b [8]byte
	if r.err == nil {
		_, r.err = io.ReadFull(r.r, b[:])
	}
	return binary.LittleEndian.Uint64(b[:])
}

func (r *reader) text() string {
	n := r.u64()
	if n > maxString {
		r.err = errFormat
	}
	if r.err != nil {
		return ""
	}
	b := make([]byte, n)
	_, r.err = io.ReadFull(r.r, b)
	return string(b)
}

var sizes = map[uint32]uint64{0: 1, 1: 1, 2: 2, 3: 2, 4: 4, 5: 4, 6: 4, 7: 1, 10: 8, 11: 8, 12: 8}

// value reads one value; only texts and whole numbers are returned, of a short
// list of whole numbers the sum.
func (r *reader) value(kind uint32, depth int) (string, int64) {
	switch kind {
	case 8:
		return r.text(), 0
	case 9:
		item, n := r.u32(), r.u64()
		if n > maxEntries || depth > 2 {
			r.err = errFormat
			return "", 0
		}
		if (item == 4 || item == 5 || item == 7) && n <= 4096 { // one number, or yes and no, for each layer
			var sum int64
			r.list = make([]int64, 0, n)
			for ; n > 0 && r.err == nil; n-- {
				var one int64
				if item == 7 {
					var b byte
					if b, r.err = r.r.ReadByte(); b != 0 {
						one = 1
					}
				} else {
					one = int64(r.u32())
				}
				r.list, sum = append(r.list, one), sum+one
			}
			return "", sum
		}
		if size, ok := sizes[item]; ok {
			r.skip(n * size)
			return "", 0
		}
		for ; n > 0 && r.err == nil; n-- {
			if item == 8 {
				length := r.u64()
				if length > maxString {
					r.err = errFormat
				}
				r.skip(length)
			} else {
				r.value(item, depth+1)
			}
		}
		return "", 0
	case 4, 5:
		return "", int64(r.u32())
	case 10, 11:
		return "", int64(r.u64())
	}
	size, ok := sizes[kind]
	if !ok {
		r.err = errFormat
	}
	r.skip(size)
	return "", 0
}

// Read reads the description of a file. For a model in several parts call it
// for each part and add up Table, Input and Output.
func Read(path string) (Info, error) {
	f, err := os.Open(path)
	if err != nil {
		return Info{}, err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return Info{}, err
	}
	return ReadFrom(f, stat.Size(), path)
}

// ReadFrom does the same for the beginning of a file of the given size, for
// example of one that is not downloaded yet.
func ReadFrom(source io.Reader, size int64, path string) (Info, error) {
	r := &reader{r: bufio.NewReaderSize(source, 1<<16)}
	if r.u32() != 0x46554747 || r.u32() < 2 {
		return Info{}, fmt.Errorf("%s: %w", path, errFormat)
	}
	tensors, entries := r.u64(), r.u64()
	if tensors > maxTensors || entries > maxEntries {
		return Info{}, fmt.Errorf("%s: %w", path, errFormat)
	}
	texts, numbers, lists := map[string]string{}, map[string]int64{}, map[string][]int64{}
	for ; entries > 0 && r.err == nil; entries-- {
		key := r.text()
		r.list = nil
		text, number := r.value(r.u32(), 0)
		if len(texts) < 10_000 {
			texts[key], numbers[key], lists[key] = text, number, r.list
		}
	}
	type tensor struct {
		name   string
		offset uint64
	}
	var list []tensor
	for ; tensors > 0 && r.err == nil; tensors-- {
		name := r.text()
		dims := r.u32()
		if dims > 8 {
			r.err = errFormat
		}
		r.skip(uint64(dims)*8 + 4)
		list = append(list, tensor{name, r.u64()})
	}
	if r.err != nil {
		return Info{}, fmt.Errorf("%s: %w", path, r.err)
	}
	arch := texts["general.architecture"]
	get := func(key string) int64 { return numbers[arch+"."+key] }
	i := Info{Arch: arch, Name: texts["general.name"], License: texts["general.license"], Layers: get("block_count"), Context: get("context_length"), Extra: get("nextn_predict_layers"),
		CanHush: strings.Contains(texts["tokenizer.chat_template"], "enable_thinking")}
	if i.Layers < 0 || i.Layers > maxLayers {
		return Info{}, fmt.Errorf("%s: %w", path, errFormat)
	}
	// Models with several kinds of layers name the heads of each.
	of := func(key string, layer int64) int64 {
		if list := lists[arch+"."+key]; list != nil {
			if layer < int64(len(list)) {
				return list[layer]
			}
			return 0
		}
		return get(key)
	}
	width := get("attention.key_length")
	if heads := of("attention.head_count", 0); width == 0 && heads > 0 {
		width = get("embedding_length") / heads
	}
	for layer := range i.Layers {
		var one int64
		// The others only keep a state that does not grow with the conversation.
		if of("attention.recurrent_layers", layer) == 0 {
			one = of("attention.head_count_kv", layer) * width * 2 * 2 // key and value, two bytes each
		}
		if one > 0 { // some look first which parts matter, with keys of their own
			one += get("attention.indexer.key_length") * 2 * 2
		}
		i.KV = append(i.KV, one)
		i.KVBytesPerToken += one
	}
	if l := (Loop{Start: get("loop.start"), End: get("loop.end"), Passes: get("loop.count")}); i.Layers > 0 && l.Start > 0 && l.Start < l.End && l.End <= i.Layers && l.Passes > 1 && l.Passes < 100 {
		visits, one := i.Layers+(l.Passes-1)*(l.End-l.Start), i.KVBytesPerToken/i.Layers
		// Layers with a window only remember its length and what is read at once.
		short := visits * min(get("attention.sliding_window_pattern"), i.Layers) / i.Layers
		if window := get("attention.sliding_window"); window > 0 {
			l.KVBytes = short * one * (window + 1024)
		} else {
			short = 0
		}
		i.KVBytesPerToken = (visits - short) * one
		i.Loop = l
	}
	// The size of a tensor is the distance to the next one.
	slices.SortFunc(list, func(a, b tensor) int { return cmp.Compare(a.offset, b.offset) })
	for k, t := range list {
		var part *int64
		layer, inLayer := layerOf(t.name)
		switch {
		case strings.HasPrefix(t.name, diskTensor):
			part = &i.Table
		case t.name == "token_embd.weight":
			part = &i.Input
		case t.name == "output.weight":
			part = &i.Output
		case inLayer && layer < maxLayers:
			// Only the first part of a model says how many layers there are.
			for int64(len(i.LayerBytes)) <= layer {
				i.LayerBytes = append(i.LayerBytes, 0)
			}
			part = &i.LayerBytes[layer]
		default:
			continue
		}
		end := uint64(size)
		if k+1 < len(list) {
			end = min(end, list[k+1].offset)
		}
		if end > t.offset {
			*part += int64(end - t.offset)
		}
	}
	if i.Output == 0 {
		i.Input = 0 // the first step is needed again for the last one, on a card
	}
	return i, nil
}

// layerOf reads the number of the layer from a name like blk.12.attn_q.weight.
func layerOf(name string) (int64, bool) {
	rest, ok := strings.CutPrefix(name, "blk.")
	number, _, dot := strings.Cut(rest, ".")
	n, err := strconv.ParseInt(number, 10, 64)
	return n, ok && dot && err == nil && n >= 0
}
