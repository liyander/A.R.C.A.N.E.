package server

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"github.com/Autumn-27/artex/vulnintel"
)

// Vulnerability intelligence endpoints: import OSV / CISA KEV / EPSS feeds,
// then match software components (entered by hand or found in a workspace's
// dependency manifests) to known vulnerabilities, ranked by real-world risk.
func (s *Server) registerVulnIntel(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/vulnintel/status", s.vulnStatus)
	mux.HandleFunc("POST /api/vulnintel/feeds/{feed}", s.vulnImportFeed)
	mux.HandleFunc("POST /api/vulnintel/fetch/{feed}", s.vulnFetchFeed)
	mux.HandleFunc("POST /api/vulnintel/match", s.vulnMatch)
	mux.HandleFunc("POST /api/vulnintel/scan", s.vulnScan)
}

const maxFeedBytes = 256 << 20

// Default public feed locations, used by /fetch when no url is given.
var defaultFeedURLs = map[string]string{
	"kev":  "https://www.cisa.gov/sites/default/files/feeds/known_exploited_vulnerabilities.json",
	"epss": "https://epss.empiricalsecurity.com/epss_scores-current.csv.gz",
	"osv":  "https://osv-vulnerabilities.storage.googleapis.com/{ecosystem}/all.zip",
}

func (s *Server) vulnStatus(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	st, err := pg.VulnIntelStatus()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"feeds": st, "sources": defaultFeedURLs})
}

func (s *Server) vulnImportFeed(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxFeedBytes))
	if err != nil {
		writeErr(w, http.StatusRequestEntityTooLarge, "feed too large or unreadable")
		return
	}
	n, err := s.importFeed(r.PathValue("feed"), data)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"feed": r.PathValue("feed"), "imported": n})
}

func (s *Server) vulnFetchFeed(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	feed := r.PathValue("feed")
	var body struct {
		URL       string `json:"url"`
		Ecosystem string `json:"ecosystem"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	_ = decode(r, &body) // empty body is fine
	src := strings.TrimSpace(body.URL)
	if src == "" {
		src = defaultFeedURLs[feed]
	}
	if src == "" {
		writeErr(w, http.StatusBadRequest, "unknown feed (use osv, kev or epss)")
		return
	}
	if strings.Contains(src, "{ecosystem}") {
		eco := strings.TrimSpace(body.Ecosystem)
		if eco == "" || strings.ContainsAny(eco, "/?#") {
			writeErr(w, http.StatusBadRequest, "ecosystem is required for the OSV feed (e.g. npm, PyPI, Go, Maven)")
			return
		}
		src = strings.ReplaceAll(src, "{ecosystem}", url.PathEscape(eco))
	}
	if u, err := url.Parse(src); err != nil || u.Scheme != "https" || u.Host == "" {
		writeErr(w, http.StatusBadRequest, "feed url must be an https:// URL")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "fetch failed: "+err.Error())
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		writeErr(w, http.StatusBadGateway, fmt.Sprintf("fetch failed: %s returned %d", src, resp.StatusCode))
		return
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFeedBytes+1))
	if err != nil || len(data) > maxFeedBytes {
		writeErr(w, http.StatusBadGateway, "feed download failed or exceeded the size limit")
		return
	}
	n, err := s.importFeed(feed, data)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"feed": feed, "imported": n, "source": src})
}

// importFeed decodes (gzip / zip aware) and stores one feed.
func (s *Server) importFeed(feed string, data []byte) (int, error) {
	data, err := gunzipIfNeeded(data)
	if err != nil {
		return 0, err
	}
	switch feed {
	case "osv":
		advs, err := parseOSVPayload(data)
		if err != nil {
			return 0, err
		}
		if len(advs) == 0 {
			return 0, fmt.Errorf("no advisories with affected packages found")
		}
		return s.m.pg.UpsertAdvisories(advs)
	case "kev":
		entries, err := vulnintel.ParseKEV(data)
		if err != nil {
			return 0, err
		}
		return s.m.pg.ReplaceKEV(entries)
	case "epss":
		scores, err := vulnintel.ParseEPSS(bytes.NewReader(data))
		if err != nil {
			return 0, err
		}
		return s.m.pg.ReplaceEPSS(scores)
	}
	return 0, fmt.Errorf("unknown feed %q (use osv, kev or epss)", feed)
}

func gunzipIfNeeded(data []byte) ([]byte, error) {
	if len(data) < 2 || data[0] != 0x1f || data[1] != 0x8b {
		return data, nil
	}
	zr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("gzip: %w", err)
	}
	defer zr.Close()
	out, err := io.ReadAll(io.LimitReader(zr, maxFeedBytes+1))
	if err != nil || len(out) > maxFeedBytes {
		return nil, fmt.Errorf("gzip payload unreadable or too large")
	}
	return out, nil
}

// parseOSVPayload handles a JSON record/array or an OSV ecosystem all.zip.
func parseOSVPayload(data []byte) ([]vulnintel.Advisory, error) {
	if len(data) < 4 || string(data[:4]) != "PK\x03\x04" {
		return vulnintel.ParseOSV(data)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("zip: %w", err)
	}
	var out []vulnintel.Advisory
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || path.Ext(f.Name) != ".json" || f.UncompressedSize64 > 8<<20 {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			continue
		}
		advs, err := vulnintel.ParseOSV(b)
		if err != nil {
			continue // one malformed record should not sink the whole dump
		}
		out = append(out, advs...)
	}
	return out, nil
}

func (s *Server) vulnMatch(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var body struct {
		Components []vulnintel.Component `json:"components"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	if err := decode(r, &body); err != nil || len(body.Components) == 0 {
		writeErr(w, http.StatusBadRequest, "components is required: [{name, version, ecosystem?}]")
		return
	}
	if len(body.Components) > 5000 {
		writeErr(w, http.StatusBadRequest, "at most 5000 components per request")
		return
	}
	matches, err := pg.MatchComponents(body.Components)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if matches == nil {
		matches = []vulnintel.Match{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"matches": matches, "summary": summarizeMatches(matches)})
}

func (s *Server) vulnScan(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var body struct {
		Dir string `json:"dir"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := decode(r, &body); err != nil || strings.TrimSpace(body.Dir) == "" {
		writeErr(w, http.StatusBadRequest, "dir is required (a workspace path)")
		return
	}
	root, ok := s.wsResolve(body.Dir)
	if !ok {
		writeErr(w, http.StatusBadRequest, "Invalid path")
		return
	}
	if st, err := os.Stat(root); err != nil || !st.IsDir() {
		writeErr(w, http.StatusNotFound, "Directory does not exist")
		return
	}
	components, files := vulnintel.ScanManifests(root, 5000)
	matches, err := pg.MatchComponents(components)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if matches == nil {
		matches = []vulnintel.Match{}
	}
	if components == nil {
		components = []vulnintel.Component{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"manifests": files, "components": components, "matches": matches, "summary": summarizeMatches(matches),
	})
}

func summarizeMatches(ms []vulnintel.Match) map[string]int {
	out := map[string]int{
		vulnintel.PriorityActNow: 0, vulnintel.PriorityHigh: 0,
		vulnintel.PriorityMedium: 0, vulnintel.PriorityLow: 0,
	}
	for _, m := range ms {
		out[m.Priority]++
	}
	return out
}
