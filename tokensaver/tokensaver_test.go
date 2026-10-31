package tokensaver

import (
	"strings"
	"testing"

	"github.com/Autumn-27/norma/llm"
)

func reqWithToolResult(text string) llm.CompletionRequest {
	return llm.CompletionRequest{
		System: []string{"base system"},
		Messages: []llm.Message{
			llm.UserText("go"),
			{Role: llm.RoleUser, Content: []llm.ContentBlock{llm.ToolResultText("t1", text, false)}},
		},
	}
}

func toolText(r llm.CompletionRequest) string {
	return r.Messages[1].Content[0].Content[0].Text
}

func TestDisabledIsNoop(t *testing.T) {
	in := reqWithToolResult(strings.Repeat("x\n", 50000))
	out, st := Apply(in, Config{})
	if len(out.System) != 1 || toolText(out) != toolText(in) || st.Saved() != 0 {
		t.Fatal("disabled saver changed the request")
	}
}

func TestCompressClipsAndFolds(t *testing.T) {
	noisy := "\x1b[32mOK\x1b[0m\n" + strings.Repeat("same line\n", 500) + "\n\n\n\n" + strings.Repeat("y", 40000) + "\nEND"
	in := reqWithToolResult(noisy)
	out, st := Apply(in, Config{Enabled: true, CompressToolResults: true, MaxToolResultChars: 5000})
	got := toolText(out)
	if strings.Contains(got, "\x1b[") {
		t.Error("ANSI escape not stripped")
	}
	if !strings.Contains(got, "repeated 499 more times") {
		t.Error("duplicate lines not folded")
	}
	if len(got) > 5200 {
		t.Errorf("not clipped: %d chars", len(got))
	}
	if !strings.HasSuffix(got, "END") || !strings.HasPrefix(got, "OK") {
		t.Error("head/tail not preserved")
	}
	if st.Saved() <= 0 || st.ToolResultsTouched != 1 {
		t.Errorf("stats wrong: %+v", st)
	}
	// Caller's request untouched.
	if toolText(in) != noisy {
		t.Error("input request was mutated")
	}
}

func TestDeterministicForCaching(t *testing.T) {
	text := strings.Repeat("line\n", 10) + strings.Repeat("z", 30000)
	cfg := Config{Enabled: true, Level: LevelLite, CompressToolResults: true}
	a, _ := Apply(reqWithToolResult(text), cfg)
	b, _ := Apply(reqWithToolResult(text), cfg)
	if toolText(a) != toolText(b) || strings.Join(a.System, "|") != strings.Join(b.System, "|") {
		t.Fatal("transform is not deterministic; prompt caching would miss")
	}
}

func TestDirectiveAppended(t *testing.T) {
	out, _ := Apply(reqWithToolResult("short"), Config{Enabled: true, Level: LevelFull})
	if len(out.System) != 2 || out.System[1] != Directive(LevelFull) {
		t.Fatalf("directive not appended: %v", out.System)
	}
	if toolText(out) != "short" {
		t.Error("compression ran although disabled")
	}
}

func TestShortOutputUnchanged(t *testing.T) {
	if got := Compress("a\nb\nc", 1000); got != "a\nb\nc" {
		t.Errorf("short output changed: %q", got)
	}
}
