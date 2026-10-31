// Package tokensaver reduces the tokens an agent spends per model call.
//
// Two levers, applied to a request just before it is sent:
//
//   - Input compression (the bigger win in an agent loop, where the whole
//     history is re-sent every turn): tool-result text is normalized — ANSI
//     escapes stripped, blank-line runs collapsed, consecutive duplicate lines
//     folded — and anything still over the cap is clipped to head + tail.
//   - Terse output: a short style directive, in the spirit of the "caveman"
//     Claude Code skill, asks the model to drop filler and pleasantries while
//     keeping technical content exact.
//
// Every transform is deterministic and position-independent: the same message
// always compresses to the same bytes, so provider prompt caching keeps hitting.
// The caller's request is never mutated.
package tokensaver

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/Autumn-27/norma/llm"
)

// Output style levels.
const (
	LevelOff  = "off"
	LevelLite = "lite"
	LevelFull = "full"
)

// Config controls the saver. The zero value disables everything.
type Config struct {
	Enabled bool `json:"enabled"`
	// Level is the terse-output style: off, lite or full.
	Level string `json:"level"`
	// CompressToolResults enables input-side tool-result compression.
	CompressToolResults bool `json:"compress_tool_results"`
	// MaxToolResultChars caps one tool result after normalization (0 = default).
	MaxToolResultChars int `json:"max_tool_result_chars"`
}

// DefaultMaxToolResultChars is roughly 3k tokens of tool output per result.
const DefaultMaxToolResultChars = 12000

// Defaults is the recommended starting configuration.
func Defaults() Config {
	return Config{Enabled: true, Level: LevelLite, CompressToolResults: true, MaxToolResultChars: DefaultMaxToolResultChars}
}

// Normalize fills in defaults and clamps values.
func (c Config) Normalize() Config {
	switch c.Level {
	case LevelOff, LevelLite, LevelFull:
	default:
		c.Level = LevelOff
	}
	if c.MaxToolResultChars <= 0 {
		c.MaxToolResultChars = DefaultMaxToolResultChars
	}
	if c.MaxToolResultChars < 1000 {
		c.MaxToolResultChars = 1000
	}
	return c
}

// Stats describes what one Apply call saved.
type Stats struct {
	CharsBefore        int `json:"chars_before"`
	CharsAfter         int `json:"chars_after"`
	ToolResultsTouched int `json:"tool_results_touched"`
}

// Saved returns the characters removed.
func (s Stats) Saved() int { return s.CharsBefore - s.CharsAfter }

// EstimateTokens converts characters to an approximate token count
// (about 4 characters per token for English and code).
func EstimateTokens(chars int) int { return (chars + 3) / 4 }

const liteDirective = `Response style: be concise. No greetings, pleasantries, apologies or restating the task. ` +
	`Skip filler words and hedging. Keep every technical detail exact: commands, paths, versions, ` +
	`identifiers, numbers and code must be unchanged.`

const fullDirective = `Response style: terse, telegraphic. Drop articles, filler, pleasantries and hedging; fragments ok. ` +
	`One idea per line. Never shorten or alter commands, paths, versions, identifiers, numbers, code ` +
	`or tool arguments. Clarity of technical content beats brevity when they conflict.`

// Directive returns the style instruction for a level ("" for off).
func Directive(level string) string {
	switch level {
	case LevelLite:
		return liteDirective
	case LevelFull:
		return fullDirective
	}
	return ""
}

// Apply returns a copy of req with the configured savings applied.
func Apply(req llm.CompletionRequest, cfg Config) (llm.CompletionRequest, Stats) {
	var st Stats
	if !cfg.Enabled {
		return req, st
	}
	cfg = cfg.Normalize()
	if d := Directive(cfg.Level); d != "" {
		sys := make([]string, len(req.System), len(req.System)+1)
		copy(sys, req.System)
		req.System = append(sys, d)
	}
	if !cfg.CompressToolResults {
		return req, st
	}
	msgs := make([]llm.Message, len(req.Messages))
	for i, m := range req.Messages {
		msgs[i] = m
		if !hasToolResult(m) {
			continue
		}
		blocks := make([]llm.ContentBlock, len(m.Content))
		for j, b := range m.Content {
			blocks[j] = b
			if b.Type != llm.BlockToolResult || len(b.Content) == 0 {
				continue
			}
			inner := make([]llm.ContentBlock, len(b.Content))
			touched := false
			for k, c := range b.Content {
				inner[k] = c
				if c.Type != llm.BlockText || c.Text == "" {
					continue
				}
				out := Compress(c.Text, cfg.MaxToolResultChars)
				st.CharsBefore += len(c.Text)
				st.CharsAfter += len(out)
				if out != c.Text {
					inner[k].Text = out
					touched = true
				}
			}
			if touched {
				st.ToolResultsTouched++
			}
			blocks[j].Content = inner
		}
		msgs[i].Content = blocks
	}
	req.Messages = msgs
	return req, st
}

func hasToolResult(m llm.Message) bool {
	for _, b := range m.Content {
		if b.Type == llm.BlockToolResult {
			return true
		}
	}
	return false
}

var ansiRE = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

// Compress normalizes tool output and clips it to max characters.
func Compress(s string, max int) string {
	if max <= 0 {
		max = DefaultMaxToolResultChars
	}
	s = ansiRE.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = foldLines(s)
	if len(s) <= max {
		return s
	}
	head := max * 6 / 10
	tail := max - head
	// Cut on line boundaries where possible so a clipped line is never half shown.
	h := s[:head]
	if i := strings.LastIndexByte(h, '\n'); i > head/2 {
		h = h[:i+1]
	}
	t := s[len(s)-tail:]
	if i := strings.IndexByte(t, '\n'); i >= 0 && i < tail/2 {
		t = t[i+1:]
	}
	omitted := len(s) - len(h) - len(t)
	return h + "\n[... " + strconv.Itoa(omitted) + " chars of tool output omitted by token saver ...]\n" + t
}

// foldLines trims trailing spaces, collapses runs of blank lines to one and
// folds consecutive identical lines into a single line plus a repeat count.
func foldLines(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	prev := ""
	repeat := 0
	blank := false
	flush := func() {
		if repeat > 0 {
			out = append(out, "[previous line repeated "+strconv.Itoa(repeat)+" more times]")
			repeat = 0
		}
	}
	for i, ln := range lines {
		ln = strings.TrimRight(ln, " \t")
		if ln == "" {
			flush()
			if !blank {
				out = append(out, "")
			}
			blank = true
			prev = ""
			continue
		}
		blank = false
		if i > 0 && ln == prev {
			repeat++
			continue
		}
		flush()
		out = append(out, ln)
		prev = ln
	}
	flush()
	return strings.Join(out, "\n")
}
