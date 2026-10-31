package db

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Autumn-27/artex/vulnintel"
)

// Vulnerability-intelligence storage: imported OSV advisories, CISA KEV and
// EPSS, plus the matcher that joins them for a set of components.

const vulnBatch = 500

// vulnRowPlaceholders returns "($1,$2,$3),($4,$5,$6)…" for n rows of width w.
func vulnRowPlaceholders(n, w, start int) string {
	var b strings.Builder
	p := start
	for i := 0; i < n; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte('(')
		for j := 0; j < w; j++ {
			if j > 0 {
				b.WriteByte(',')
			}
			fmt.Fprintf(&b, "$%d", p)
			p++
		}
		b.WriteByte(')')
	}
	return b.String()
}

// UpsertAdvisories stores advisories in batches; existing rows are replaced.
func (d *DB) UpsertAdvisories(advs []vulnintel.Advisory) (int, error) {
	tx, err := d.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	n := 0
	for start := 0; start < len(advs); start += vulnBatch {
		end := min(start+vulnBatch, len(advs))
		args := make([]any, 0, (end-start)*4)
		rows := 0
		seen := map[string]bool{} // ON CONFLICT cannot touch the same row twice in one statement
		for _, a := range advs[start:end] {
			key := a.ID + "|" + a.Ecosystem + "|" + vulnintel.NormalizePackage(a.Package)
			if seen[key] {
				continue
			}
			seen[key] = true
			raw, _ := json.Marshal(a)
			args = append(args, a.ID, a.Ecosystem, vulnintel.NormalizePackage(a.Package), string(raw))
			rows++
		}
		if rows == 0 {
			continue
		}
		q := `INSERT INTO vuln_advisories (advisory_id, ecosystem, package_norm, data) VALUES ` +
			vulnRowPlaceholders(rows, 4, 1) +
			` ON CONFLICT (advisory_id, ecosystem, package_norm) DO UPDATE SET data = EXCLUDED.data`
		if _, err := tx.Exec(q, args...); err != nil {
			return n, err
		}
		n += rows
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return n, d.markFeed("osv")
}

// ReplaceKEV replaces the KEV catalog (it is published as a complete list).
func (d *DB) ReplaceKEV(entries []vulnintel.KEVEntry) (int, error) {
	tx, err := d.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM vuln_kev`); err != nil {
		return 0, err
	}
	n := 0
	for start := 0; start < len(entries); start += vulnBatch {
		end := min(start+vulnBatch, len(entries))
		args := make([]any, 0, (end-start)*4)
		seen := map[string]bool{}
		rows := 0
		for _, e := range entries[start:end] {
			if seen[e.CVE] {
				continue
			}
			seen[e.CVE] = true
			args = append(args, e.CVE, e.Name, e.DateAdded, e.Ransomware)
			rows++
		}
		q := `INSERT INTO vuln_kev (cve, name, date_added, ransomware) VALUES ` + vulnRowPlaceholders(rows, 4, 1) +
			` ON CONFLICT (cve) DO UPDATE SET name=EXCLUDED.name, date_added=EXCLUDED.date_added, ransomware=EXCLUDED.ransomware`
		if _, err := tx.Exec(q, args...); err != nil {
			return n, err
		}
		n += rows
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return n, d.markFeed("kev")
}

// ReplaceEPSS replaces the EPSS scores (a daily full snapshot).
func (d *DB) ReplaceEPSS(scores []vulnintel.EPSSScore) (int, error) {
	tx, err := d.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM vuln_epss`); err != nil {
		return 0, err
	}
	n := 0
	for start := 0; start < len(scores); start += vulnBatch {
		end := min(start+vulnBatch, len(scores))
		args := make([]any, 0, (end-start)*3)
		seen := map[string]bool{}
		rows := 0
		for _, s := range scores[start:end] {
			if seen[s.CVE] {
				continue
			}
			seen[s.CVE] = true
			args = append(args, s.CVE, s.Score, s.Percentile)
			rows++
		}
		q := `INSERT INTO vuln_epss (cve, score, percentile) VALUES ` + vulnRowPlaceholders(rows, 3, 1) +
			` ON CONFLICT (cve) DO UPDATE SET score=EXCLUDED.score, percentile=EXCLUDED.percentile`
		if _, err := tx.Exec(q, args...); err != nil {
			return n, err
		}
		n += rows
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return n, d.markFeed("epss")
}

func (d *DB) markFeed(feed string) error {
	return d.SetSetting("vulnintel."+feed+".updated", time.Now().UTC().Format(time.RFC3339))
}

// VulnFeedStatus reports row counts and last-import time per feed.
type VulnFeedStatus struct {
	Feed    string `json:"feed"`
	Count   int    `json:"count"`
	Updated string `json:"updated"` // RFC3339, "" if never imported
}

// VulnIntelStatus returns the status of all three feeds.
func (d *DB) VulnIntelStatus() ([]VulnFeedStatus, error) {
	feeds := []struct{ name, table string }{{"osv", "vuln_advisories"}, {"kev", "vuln_kev"}, {"epss", "vuln_epss"}}
	out := make([]VulnFeedStatus, 0, len(feeds))
	for _, f := range feeds {
		st := VulnFeedStatus{Feed: f.name}
		if err := d.QueryRow(`SELECT count(*) FROM ` + f.table).Scan(&st.Count); err != nil {
			return nil, err
		}
		st.Updated, _, _ = d.GetSetting("vulnintel." + f.name + ".updated")
		out = append(out, st)
	}
	return out, nil
}

// MatchComponents returns every stored advisory that affects one of the
// components, joined with KEV and EPSS and ranked.
func (d *DB) MatchComponents(components []vulnintel.Component) ([]vulnintel.Match, error) {
	byPkg := map[string][]vulnintel.Component{}
	var names []any
	for _, c := range components {
		k := vulnintel.NormalizePackage(c.Name)
		if k == "" || strings.TrimSpace(c.Version) == "" {
			continue
		}
		if _, ok := byPkg[k]; !ok {
			names = append(names, k)
		}
		byPkg[k] = append(byPkg[k], c)
	}
	var matches []vulnintel.Match
	for start := 0; start < len(names); start += vulnBatch {
		end := min(start+vulnBatch, len(names))
		chunk := names[start:end]
		ph := make([]string, len(chunk))
		for i := range chunk {
			ph[i] = fmt.Sprintf("$%d", i+1)
		}
		rows, err := d.Query(`SELECT package_norm, data FROM vuln_advisories WHERE package_norm IN (`+strings.Join(ph, ",")+`)`, chunk...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var pkg string
			var raw []byte
			if err := rows.Scan(&pkg, &raw); err != nil {
				rows.Close()
				return nil, err
			}
			var adv vulnintel.Advisory
			if json.Unmarshal(raw, &adv) != nil {
				continue
			}
			for _, c := range byPkg[pkg] {
				if c.Ecosystem != "" && adv.Ecosystem != "" && !strings.EqualFold(c.Ecosystem, adv.Ecosystem) {
					continue
				}
				if ok, fix := adv.Affects(c.Version); ok {
					matches = append(matches, vulnintel.Match{Component: c, Advisory: adv, FixedIn: fix})
				}
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	if err := d.attachRiskSignals(matches); err != nil {
		return nil, err
	}
	for i := range matches {
		vulnintel.Prioritize(&matches[i])
	}
	vulnintel.SortMatches(matches)
	return matches, nil
}

// attachRiskSignals fills KEV and EPSS for each match from its CVE aliases.
func (d *DB) attachRiskSignals(matches []vulnintel.Match) error {
	var cves []any
	seen := map[string]bool{}
	for _, m := range matches {
		for _, c := range m.Advisory.CVEs {
			if !seen[c] {
				seen[c] = true
				cves = append(cves, c)
			}
		}
	}
	kev := map[string]vulnintel.KEVEntry{}
	epss := map[string]vulnintel.EPSSScore{}
	for start := 0; start < len(cves); start += vulnBatch {
		end := min(start+vulnBatch, len(cves))
		chunk := cves[start:end]
		ph := make([]string, len(chunk))
		for i := range chunk {
			ph[i] = fmt.Sprintf("$%d", i+1)
		}
		in := strings.Join(ph, ",")
		rows, err := d.Query(`SELECT cve, name, date_added, ransomware FROM vuln_kev WHERE cve IN (`+in+`)`, chunk...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var e vulnintel.KEVEntry
			if err := rows.Scan(&e.CVE, &e.Name, &e.DateAdded, &e.Ransomware); err == nil {
				kev[e.CVE] = e
			}
		}
		rows.Close()
		rows, err = d.Query(`SELECT cve, score, percentile FROM vuln_epss WHERE cve IN (`+in+`)`, chunk...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var s vulnintel.EPSSScore
			if err := rows.Scan(&s.CVE, &s.Score, &s.Percentile); err == nil {
				epss[s.CVE] = s
			}
		}
		rows.Close()
	}
	for i := range matches {
		for _, c := range matches[i].Advisory.CVEs {
			if e, ok := kev[c]; ok && matches[i].KEV == nil {
				e := e
				matches[i].KEV = &e
			}
			if s, ok := epss[c]; ok && (matches[i].EPSS == nil || s.Score > *matches[i].EPSS) {
				score, p := s.Score, s.Percentile
				matches[i].EPSS, matches[i].Percentile = &score, &p
			}
		}
	}
	return nil
}
