package server

import (
	"encoding/json"
	"net/http"
	"sync"
	"sync/atomic"

	"github.com/Autumn-27/artex/tokensaver"
	"github.com/Autumn-27/norma/llm"
)

// Token saver: request-time savings applied to every task LLM call (see package
// tokensaver). The config lives in the settings table; savings are counted in
// memory since process start.

const tokenSaverSettingKey = "token_saver"

type tokenSaverState struct {
	once        sync.Once
	mu          sync.RWMutex
	cfg         tokensaver.Config
	calls       atomic.Int64
	charsBefore atomic.Int64
	charsSaved  atomic.Int64
	results     atomic.Int64
}

// tokenSaverConfig returns the active config, loading it from settings on first
// use. A missing setting means the recommended defaults.
func (s *Server) tokenSaverConfig() tokensaver.Config {
	st := &s.tokens
	st.once.Do(func() {
		cfg := tokensaver.Defaults()
		if s.m != nil && s.m.pg != nil {
			if raw, ok, err := s.m.pg.GetSetting(tokenSaverSettingKey); err == nil && ok {
				var stored tokensaver.Config
				if json.Unmarshal([]byte(raw), &stored) == nil {
					cfg = stored.Normalize()
				}
			}
		}
		st.mu.Lock()
		st.cfg = cfg
		st.mu.Unlock()
	})
	st.mu.RLock()
	defer st.mu.RUnlock()
	return st.cfg
}

// applyTokenSaver transforms an outgoing request and records the savings.
func (s *Server) applyTokenSaver(req llm.CompletionRequest) llm.CompletionRequest {
	if s == nil {
		return req
	}
	out, stats := tokensaver.Apply(req, s.tokenSaverConfig())
	st := &s.tokens
	st.calls.Add(1)
	st.charsBefore.Add(int64(stats.CharsBefore))
	st.charsSaved.Add(int64(stats.Saved()))
	st.results.Add(int64(stats.ToolResultsTouched))
	return out
}

func (s *Server) registerTokenSaver(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/llm/token-saver", s.tokenSaverGet)
	mux.HandleFunc("PUT /api/llm/token-saver", s.tokenSaverPut)
}

func (s *Server) tokenSaverPayload() map[string]any {
	st := &s.tokens
	saved := st.charsSaved.Load()
	return map[string]any{
		"config": s.tokenSaverConfig(),
		"stats": map[string]any{
			"calls":                  st.calls.Load(),
			"tool_results_touched":   st.results.Load(),
			"tool_chars_seen":        st.charsBefore.Load(),
			"chars_saved":            saved,
			"estimated_tokens_saved": tokensaver.EstimateTokens(int(saved)),
		},
		"directives": map[string]string{
			tokensaver.LevelLite: tokensaver.Directive(tokensaver.LevelLite),
			tokensaver.LevelFull: tokensaver.Directive(tokensaver.LevelFull),
		},
	}
}

func (s *Server) tokenSaverGet(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.tokenSaverPayload())
}

func (s *Server) tokenSaverPut(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var cfg tokensaver.Config
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := decode(r, &cfg); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid body")
		return
	}
	cfg = cfg.Normalize()
	raw, _ := json.Marshal(cfg)
	if err := pg.SetSetting(tokenSaverSettingKey, string(raw)); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.tokenSaverConfig() // make sure the lazy load has run before overwriting
	s.tokens.mu.Lock()
	s.tokens.cfg = cfg
	s.tokens.mu.Unlock()
	writeJSON(w, http.StatusOK, s.tokenSaverPayload())
}
