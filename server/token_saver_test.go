package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/tokensaver"
	"github.com/Autumn-27/norma/llm"
)

func TestTokenSaverAPIAndApply(t *testing.T) {
	m, do, _ := setupSecServer(t)
	defer m.pg.SetSetting(tokenSaverSettingKey, "") // leave no stored config behind

	type payload struct {
		Config tokensaver.Config `json:"config"`
		Stats  struct {
			Calls      int64 `json:"calls"`
			CharsSaved int64 `json:"chars_saved"`
		} `json:"stats"`
	}
	read := func(code int, body string) payload {
		t.Helper()
		if code != http.StatusOK {
			t.Fatalf("status=%d body=%s", code, body)
		}
		var p payload
		if err := json.Unmarshal([]byte(body), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}

	rec := do(http.MethodPut, "/api/llm/token-saver", `{"enabled":true,"level":"full","compress_tool_results":true,"max_tool_result_chars":2000}`)
	got := read(rec.Code, rec.Body.String())
	if got.Config.Level != tokensaver.LevelFull || got.Config.MaxToolResultChars != 2000 {
		t.Fatalf("PUT not applied: %+v", got.Config)
	}
	// Invalid level normalizes to off rather than erroring.
	rec = do(http.MethodPut, "/api/llm/token-saver", `{"enabled":true,"level":"shouty","compress_tool_results":true}`)
	if read(rec.Code, rec.Body.String()).Config.Level != tokensaver.LevelOff {
		t.Fatal("unknown level should normalize to off")
	}
	if raw, ok, _ := m.pg.GetSetting(tokenSaverSettingKey); !ok || !strings.Contains(raw, `"level":"off"`) {
		t.Fatalf("config not persisted: %q", raw)
	}
}

func TestApplyTokenSaverCountsSavings(t *testing.T) {
	s := &Server{}
	s.tokens.once.Do(func() {}) // skip the settings load
	s.tokens.cfg = tokensaver.Config{Enabled: true, CompressToolResults: true, MaxToolResultChars: 1000}
	req := llm.CompletionRequest{Messages: []llm.Message{{
		Role:    llm.RoleUser,
		Content: []llm.ContentBlock{llm.ToolResultText("t", strings.Repeat("abc\n", 5000), false)},
	}}}
	out := s.applyTokenSaver(req)
	if n := len(out.Messages[0].Content[0].Content[0].Text); n > 1200 {
		t.Fatalf("tool result not compressed: %d chars", n)
	}
	if s.tokens.calls.Load() != 1 || s.tokens.charsSaved.Load() <= 0 {
		t.Fatalf("savings not recorded: calls=%d saved=%d", s.tokens.calls.Load(), s.tokens.charsSaved.Load())
	}
	var nilServer *Server
	if got := nilServer.applyTokenSaver(req); len(got.Messages) != 1 {
		t.Fatal("nil server must pass the request through")
	}
}
