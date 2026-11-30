package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type findingPriority struct {
	FindingID       int64      `json:"finding_id"`
	CVEID           string     `json:"cve_id"`
	Exposure        string     `json:"exposure"`
	Reproducibility string     `json:"reproducibility"`
	KEV             *bool      `json:"kev"`
	EPSS            *float64   `json:"epss"`
	SignalsAt       *time.Time `json:"signals_at"`
	Score           int        `json:"score"`
	Reasons         []string   `json:"reasons"`
}

var cvePattern = regexp.MustCompile(`^CVE-\d{4}-\d{4,}$`)

func (s *Server) loadFindingPriority(ctx context.Context, id int64) (findingPriority, error) {
	p := findingPriority{FindingID: id, Exposure: "unknown", Reproducibility: "unconfirmed"}
	var kev sql.NullBool
	var epss sql.NullFloat64
	err := s.m.pg.QueryRowContext(ctx, `SELECT cve_id,exposure,reproducibility,kev,epss,signals_at FROM finding_priority WHERE finding_id=$1`, id).Scan(&p.CVEID, &p.Exposure, &p.Reproducibility, &kev, &epss, &p.SignalsAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return p, err
	}
	if kev.Valid {
		p.KEV = &kev.Bool
	}
	if epss.Valid {
		p.EPSS = &epss.Float64
	}
	return p, nil
}
func (s *Server) scoreFindingPriority(ctx context.Context, p *findingPriority) error {
	f, err := s.m.pg.GetFinding(p.FindingID)
	if err != nil {
		return err
	}
	if f == nil {
		return sql.ErrNoRows
	}
	base := map[string]int{"critical": 40, "high": 30, "medium": 20, "low": 10}[f.Severity]
	p.Score = base
	p.Reasons = []string{"Severity: " + f.Severity}
	var confirmedRun bool
	if err := s.m.pg.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM finding_poc_runs WHERE finding_id=$1 AND verdict='confirmed')`, p.FindingID).Scan(&confirmedRun); err != nil {
		return err
	}
	if confirmedRun && p.Reproducibility != "automated" {
		p.Reproducibility = "automated"
		p.Reasons = append(p.Reasons, "Confirmed PoC run")
	}
	switch p.Exposure {
	case "internet":
		p.Score += 20
		p.Reasons = append(p.Reasons, "Internet exposed")
	case "internal":
		p.Score += 8
		p.Reasons = append(p.Reasons, "Internal exposure")
	}
	switch p.Reproducibility {
	case "automated":
		p.Score += 20
		p.Reasons = append(p.Reasons, "Automated reproduction")
	case "manual":
		p.Score += 10
		p.Reasons = append(p.Reasons, "Manual reproduction")
	}
	if p.KEV != nil && *p.KEV {
		p.Score += 25
		p.Reasons = append(p.Reasons, "Listed in CISA KEV")
	}
	if p.EPSS != nil {
		points := int(*p.EPSS*15 + 0.5)
		p.Score += points
		p.Reasons = append(p.Reasons, "EPSS: "+strconv.FormatFloat(*p.EPSS, 'f', 4, 64))
	}
	if p.Score > 100 {
		p.Score = 100
	}
	return nil
}
func (s *Server) findingPriority(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pocFinding(w, r)
	if !ok {
		return
	}
	p, err := s.loadFindingPriority(r.Context(), id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if r.Method == http.MethodPut {
		var body struct {
			CVEID           string `json:"cve_id"`
			Exposure        string `json:"exposure"`
			Reproducibility string `json:"reproducibility"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if err := decode(r, &body); err != nil {
			writeErr(w, 400, err.Error())
			return
		}
		body.CVEID = strings.ToUpper(strings.TrimSpace(body.CVEID))
		if body.CVEID != "" && !cvePattern.MatchString(body.CVEID) {
			writeErr(w, 400, "invalid CVE ID")
			return
		}
		if body.Exposure != "unknown" && body.Exposure != "internal" && body.Exposure != "internet" {
			writeErr(w, 400, "invalid exposure")
			return
		}
		if body.Reproducibility != "unconfirmed" && body.Reproducibility != "manual" && body.Reproducibility != "automated" {
			writeErr(w, 400, "invalid reproducibility")
			return
		}
		if body.CVEID != p.CVEID {
			p.KEV = nil
			p.EPSS = nil
			p.SignalsAt = nil
		}
		p.CVEID = body.CVEID
		p.Exposure = body.Exposure
		p.Reproducibility = body.Reproducibility
		_, err = s.m.pg.ExecContext(r.Context(), `INSERT INTO finding_priority(finding_id,cve_id,exposure,reproducibility,kev,epss,signals_at) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(finding_id) DO UPDATE SET cve_id=EXCLUDED.cve_id,exposure=EXCLUDED.exposure,reproducibility=EXCLUDED.reproducibility,kev=EXCLUDED.kev,epss=EXCLUDED.epss,signals_at=EXCLUDED.signals_at,updated_at=now()`, id, p.CVEID, p.Exposure, p.Reproducibility, p.KEV, p.EPSS, p.SignalsAt)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	if err := s.scoreFindingPriority(r.Context(), &p); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, p)
}

func (s *Server) refreshFindingPriority(w http.ResponseWriter, r *http.Request) {
	id, ok := s.pocFinding(w, r)
	if !ok {
		return
	}
	p, err := s.loadFindingPriority(r.Context(), id)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if !cvePattern.MatchString(p.CVEID) {
		writeErr(w, 400, "save a CVE ID first")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()
	client := &http.Client{Timeout: 10 * time.Second}
	epssURL := "https://api.first.org/data/v1/epss?cve=" + url.QueryEscape(p.CVEID)
	req, _ := http.NewRequestWithContext(ctx, "GET", epssURL, nil)
	res, err := client.Do(req)
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		writeErr(w, 502, "EPSS service unavailable")
		return
	}
	var ep struct {
		Data []struct {
			EPSS string `json:"epss"`
		} `json:"data"`
	}
	err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&ep)
	res.Body.Close()
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	p.EPSS = nil
	if len(ep.Data) > 0 {
		v, err := strconv.ParseFloat(ep.Data[0].EPSS, 64)
		if err == nil && v >= 0 && v <= 1 {
			p.EPSS = &v
		}
	}
	kevURL := "https://www.cisa.gov/sites/default/files/feeds/known_exploited_vulnerabilities.json"
	req, _ = http.NewRequestWithContext(ctx, "GET", kevURL, nil)
	res, err = client.Do(req)
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	if res.StatusCode != 200 {
		res.Body.Close()
		writeErr(w, 502, "CISA KEV feed unavailable")
		return
	}
	var catalog struct {
		Vulnerabilities []struct {
			CVEID string `json:"cveID"`
		} `json:"vulnerabilities"`
	}
	err = json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&catalog)
	res.Body.Close()
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	kev := false
	for _, v := range catalog.Vulnerabilities {
		if v.CVEID == p.CVEID {
			kev = true
			break
		}
	}
	p.KEV = &kev
	now := time.Now().UTC()
	p.SignalsAt = &now
	_, err = s.m.pg.ExecContext(r.Context(), `INSERT INTO finding_priority(finding_id,cve_id,exposure,reproducibility,kev,epss,signals_at) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(finding_id) DO UPDATE SET kev=EXCLUDED.kev,epss=EXCLUDED.epss,signals_at=EXCLUDED.signals_at,updated_at=now()`, id, p.CVEID, p.Exposure, p.Reproducibility, p.KEV, p.EPSS, p.SignalsAt)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if err := s.scoreFindingPriority(r.Context(), &p); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, p)
}
