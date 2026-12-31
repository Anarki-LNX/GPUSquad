package providers

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"kiserver/internal/core"
	"kiserver/internal/motor"
)

// fromStream puts a streamed answer in OpenAI form together again. Local models
// are asked this way, so that the speed is visible while they write.
func fromStream(body io.Reader, out func(kind, text string), use *Usage) (Turn, error) {
	type part struct {
		id, name string
		input    strings.Builder
	}
	var text strings.Builder
	var parts []*part
	err := motor.Lines(body, func(data []byte) (bool, error) {
		if string(data) == "[DONE]" {
			return true, nil
		}
		var c struct {
			Choices []struct {
				End   string `json:"finish_reason"`
				Delta struct {
					Content   string `json:"content"`
					Reasoning string `json:"reasoning_content"`
					ToolCalls []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *struct {
				In  int64 `json:"prompt_tokens"`
				Out int64 `json:"completion_tokens"`
			} `json:"usage"`
			Timings *struct {
				Write float64 `json:"predicted_per_second"`
			} `json:"timings"`
			Error json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal(data, &c); err != nil {
			return true, fmt.Errorf("%w: %v", core.ErrEngine, err)
		}
		if len(c.Error) > 0 {
			return true, fmt.Errorf("%w: %s", motor.KindOf(c.Error), c.Error)
		}
		if c.Timings != nil {
			use.Speed = c.Timings.Write
		}
		if c.Usage != nil {
			use.In, use.Out = c.Usage.In, c.Usage.Out
		}
		for _, choice := range c.Choices {
			use.CutOff = use.CutOff || choice.End == "length"
			switch {
			case choice.Delta.Reasoning != "":
				out("thinking", choice.Delta.Reasoning)
			case choice.Delta.Content != "":
				out("text", choice.Delta.Content)
			default:
				out("", "") // a wish is being written
			}
			text.WriteString(choice.Delta.Content)
			for _, t := range choice.Delta.ToolCalls {
				if t.Index < 0 || t.Index > 100 {
					return true, fmt.Errorf("%w: unexpected call", core.ErrEngine)
				}
				for len(parts) <= t.Index {
					parts = append(parts, &part{})
				}
				p := parts[t.Index]
				p.id, p.name = cmp.Or(p.id, t.ID), cmp.Or(p.name, t.Function.Name)
				p.input.WriteString(t.Function.Arguments)
			}
		}
		return false, nil
	})
	if err != nil {
		return Turn{}, err
	}
	turn := Turn{Role: "assistant", Text: text.String()}
	for i, p := range parts {
		turn.Calls = append(turn.Calls, Call{cmp.Or(p.id, fmt.Sprintf("call_%d", i)), p.name, json.RawMessage(p.input.String())})
	}
	return turn, nil
}

// fromAnthropicStream does the same with the form of Anthropic.
func fromAnthropicStream(body io.Reader, out func(kind, text string), use *Usage) (Turn, error) {
	turn := Turn{Role: "assistant"}
	calls := map[int]*strings.Builder{} // by block, the input of a wish
	order := []int{}
	made := map[int]Call{}
	err := motor.Lines(body, func(data []byte) (bool, error) {
		var e struct {
			Type  string
			Index int
			Block struct{ Type, ID, Name string } `json:"content_block"`
			Delta struct {
				Text, Thinking string
				Input          string `json:"partial_json"`
				End            string `json:"stop_reason"`
			}
			Error struct{ Message string }
			Usage struct {
				Out int64 `json:"output_tokens"`
			}
			Message struct {
				Usage struct {
					In int64 `json:"input_tokens"`
				}
			}
		}
		if err := json.Unmarshal(data, &e); err != nil {
			return true, fmt.Errorf("%w: %v", core.ErrEngine, err)
		}
		use.In, use.Out = max(use.In, e.Message.Usage.In), max(use.Out, e.Usage.Out)
		use.CutOff = use.CutOff || e.Delta.End == "max_tokens"
		switch e.Type {
		case "error":
			return true, Refuse(ErrRefused, e.Error.Message, nil)
		case "message_stop":
			return true, nil
		case "content_block_start":
			if e.Block.Type == "tool_use" {
				calls[e.Index] = &strings.Builder{}
				made[e.Index] = Call{ID: e.Block.ID, Name: e.Block.Name}
				order = append(order, e.Index)
			}
		case "content_block_delta":
			switch {
			case e.Delta.Thinking != "":
				out("thinking", e.Delta.Thinking)
			case e.Delta.Text != "":
				out("text", e.Delta.Text)
			default:
				out("", "")
			}
			turn.Text += e.Delta.Text
			if b := calls[e.Index]; b != nil {
				b.WriteString(e.Delta.Input)
			}
		}
		return false, nil
	})
	if err != nil {
		return Turn{}, err
	}
	for _, i := range order {
		c := made[i]
		c.Input = json.RawMessage(cmp.Or(calls[i].String(), "{}")) // a wish without details
		turn.Calls = append(turn.Calls, c)
	}
	return turn, nil
}
