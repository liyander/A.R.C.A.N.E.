// Package riskgraph ranks findings by business impact instead of severity
// alone. It infers an undirected relationship graph over the asset inventory
// from shared attributes (no edges are stored), lets operators mark
// crown-jewel assets, and scores each finding by:
//
//   - severity,
//   - proximity to the nearest crown jewel (fewer hops = more urgent),
//   - blast radius: how many assets sit within a few hops of it.
//
// It is a prioritization aid for remediation: the output answers "which
// findings should be fixed first, and why".
package riskgraph

import (
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// Node is one asset, with the attributes used to infer relationships.
type Node struct {
	ID           int64    `json:"id"`
	Type         string   `json:"type"` // root_domain, subdomain, ip, service, endpoint, app
	Label        string   `json:"label"`
	Domain       string   `json:"-"`
	RootDomain   string   `json:"-"`
	IP           string   `json:"-"`
	URL          string   `json:"-"`
	BoundDomains []string `json:"-"`
	RecordValues []string `json:"-"`
}

// Finding is the subset of a finding the scorer needs.
type Finding struct {
	ID       int64   `json:"id"`
	TaskID   *int64  `json:"task_id"`
	Name     string  `json:"name"`
	Severity string  `json:"severity"`
	Status   string  `json:"status"`
	AssetIDs []int64 `json:"asset_ids"`
}

// Hop is one step on a path, for display.
type Hop struct {
	ID    int64  `json:"id"`
	Type  string `json:"type"`
	Label string `json:"label"`
}

// Ranked is a scored finding.
type Ranked struct {
	Finding     Finding  `json:"finding"`
	Score       float64  `json:"score"` // 0..100
	BlastRadius int      `json:"blast_radius"`
	JewelHops   int      `json:"jewel_hops"` // -1 when no crown jewel is reachable
	Jewel       *Hop     `json:"jewel,omitempty"`
	Path        []Hop    `json:"path,omitempty"` // finding asset → … → crown jewel
	Reasons     []string `json:"reasons"`
}

// Graph is the inferred asset graph.
type Graph struct {
	nodes map[int64]*Node
	adj   map[int64][]int64
	edges int
}

// Build infers edges between nodes. It indexes each attribute once, so the
// cost is linear in the number of nodes plus the edges it creates.
func Build(nodes []Node) *Graph {
	g := &Graph{nodes: map[int64]*Node{}, adj: map[int64][]int64{}}
	byDomain := map[string][]int64{} // subdomain + root_domain names
	byIP := map[string][]int64{}     // ip assets
	byOrigin := map[string][]int64{} // http services: scheme://host[:port]
	for i := range nodes {
		n := &nodes[i]
		g.nodes[n.ID] = n
		switch n.Type {
		case "root_domain", "subdomain":
			if d := norm(n.Domain); d != "" {
				byDomain[d] = append(byDomain[d], n.ID)
			}
		case "ip":
			if ip := norm(n.IP); ip != "" {
				byIP[ip] = append(byIP[ip], n.ID)
			}
		case "service":
			if o := origin(n.URL); o != "" {
				byOrigin[o] = append(byOrigin[o], n.ID)
			}
		}
	}
	seen := map[[2]int64]bool{}
	link := func(a, b int64) {
		if a == b {
			return
		}
		if a > b {
			a, b = b, a
		}
		k := [2]int64{a, b}
		if seen[k] {
			return
		}
		seen[k] = true
		g.adj[a] = append(g.adj[a], b)
		g.adj[b] = append(g.adj[b], a)
		g.edges++
	}
	linkAll := func(from int64, ids []int64) {
		for _, id := range ids {
			link(from, id)
		}
	}
	for i := range nodes {
		n := &nodes[i]
		switch n.Type {
		case "subdomain":
			linkAll(n.ID, byDomain[norm(n.RootDomain)]) // subdomain ↔ its root domain
			for _, v := range n.RecordValues {          // A/AAAA records ↔ ip assets
				linkAll(n.ID, byIP[norm(v)])
			}
		case "ip":
			for _, d := range n.BoundDomains { // reverse binding ↔ domains
				linkAll(n.ID, byDomain[norm(d)])
			}
		case "service":
			linkAll(n.ID, byIP[norm(n.IP)])
			host := norm(n.Domain)
			if host == "" {
				host = hostOf(n.URL)
			}
			linkAll(n.ID, byDomain[host])
			linkAll(n.ID, byIP[hostOf(n.URL)]) // service addressed by IP
		case "endpoint":
			linkAll(n.ID, byOrigin[origin(n.URL)]) // endpoint ↔ the service serving it
			linkAll(n.ID, byDomain[hostOf(n.URL)])
		}
	}
	return g
}

// Stats summarizes the graph.
func (g *Graph) Stats() (nodes, edges int) { return len(g.nodes), g.edges }

// hop returns the display form of a node.
func (g *Graph) hop(id int64) Hop {
	n := g.nodes[id]
	if n == nil {
		return Hop{ID: id, Label: "#" + strconv.FormatInt(id, 10)}
	}
	label := n.Label
	if label == "" {
		label = "#" + strconv.FormatInt(id, 10)
	}
	return Hop{ID: id, Type: n.Type, Label: label}
}

// bfs walks from the sources up to maxHops and returns each reached node's
// distance and predecessor.
func (g *Graph) bfs(sources []int64, maxHops int) (dist map[int64]int, prev map[int64]int64) {
	dist = map[int64]int{}
	prev = map[int64]int64{}
	var queue []int64
	for _, s := range sources {
		if _, ok := g.nodes[s]; !ok {
			continue
		}
		if _, ok := dist[s]; !ok {
			dist[s] = 0
			queue = append(queue, s)
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if dist[cur] >= maxHops {
			continue
		}
		for _, nb := range g.adj[cur] {
			if _, ok := dist[nb]; ok {
				continue
			}
			dist[nb] = dist[cur] + 1
			prev[nb] = cur
			queue = append(queue, nb)
		}
	}
	return dist, prev
}

// Options tunes scoring.
type Options struct {
	BlastHops int // radius used for blast radius (default 2)
	JewelHops int // how far to search for a crown jewel (default 4)
}

func (o Options) norm() Options {
	if o.BlastHops <= 0 {
		o.BlastHops = 2
	}
	if o.JewelHops <= 0 {
		o.JewelHops = 4
	}
	if o.BlastHops > 6 {
		o.BlastHops = 6
	}
	if o.JewelHops > 8 {
		o.JewelHops = 8
	}
	return o
}

var sevWeight = map[string]float64{"critical": 40, "high": 30, "medium": 18, "low": 8, "info": 2}

// Rank scores every finding and returns them highest first.
func (g *Graph) Rank(findings []Finding, jewels map[int64]bool, opt Options) []Ranked {
	opt = opt.norm()
	searchHops := max(opt.BlastHops, opt.JewelHops)
	out := make([]Ranked, 0, len(findings))
	for _, f := range findings {
		r := Ranked{Finding: f, JewelHops: -1}
		sev := strings.ToLower(f.Severity)
		score := sevWeight[sev]
		if score == 0 {
			score = 10
		}
		var reasons []string
		if sev != "" {
			reasons = append(reasons, sev+" severity")
		}

		dist, prev := g.bfs(f.AssetIDs, searchHops)
		if len(dist) == 0 {
			reasons = append(reasons, "not linked to any known asset")
		}
		for id, d := range dist {
			if d <= opt.BlastHops {
				r.BlastRadius++
			}
			if jewels[id] && d <= opt.JewelHops && (r.JewelHops < 0 || d < r.JewelHops || (d == r.JewelHops && id < r.Jewel.ID)) {
				r.JewelHops = d
				h := g.hop(id)
				r.Jewel = &h
			}
		}
		if r.Jewel != nil {
			r.Path = g.pathTo(r.Jewel.ID, prev)
			switch r.JewelHops {
			case 0:
				score += 50
				reasons = append(reasons, "directly affects crown jewel "+r.Jewel.Label)
			default:
				score += math.Max(0, 40-float64(r.JewelHops-1)*12)
				reasons = append(reasons, strconv.Itoa(r.JewelHops)+" hop(s) from crown jewel "+r.Jewel.Label)
			}
		}
		if r.BlastRadius > 1 {
			score += math.Min(20, math.Log2(float64(r.BlastRadius))*4)
			reasons = append(reasons, strconv.Itoa(r.BlastRadius)+" related assets within "+strconv.Itoa(opt.BlastHops)+" hops")
		}
		if score > 100 {
			score = 100
		}
		r.Score = math.Round(score*10) / 10
		r.Reasons = reasons
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Finding.ID < out[j].Finding.ID
	})
	return out
}

func (g *Graph) pathTo(target int64, prev map[int64]int64) []Hop {
	var rev []Hop
	cur := target
	for i := 0; i < 64; i++ {
		rev = append(rev, g.hop(cur))
		p, ok := prev[cur]
		if !ok {
			break
		}
		cur = p
	}
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	return rev
}

func norm(s string) string { return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), ".") }

func origin(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Scheme + "://" + u.Host)
}

func hostOf(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return norm(u.Hostname())
}
