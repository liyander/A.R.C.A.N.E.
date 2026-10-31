package riskgraph

import (
	"strings"
	"testing"
)

// fixture:
//
//	acme.com (1) ── pay.acme.com (2) ── 10.0.0.5 (3) ── https://pay.acme.com (4) ── /api/charge (5)
//	                blog.acme.com (6) ── 10.0.0.9 (7)
//	unrelated.org (8)
func fixture() []Node {
	return []Node{
		{ID: 1, Type: "root_domain", Label: "acme.com", Domain: "acme.com"},
		{ID: 2, Type: "subdomain", Label: "pay.acme.com", Domain: "pay.acme.com", RootDomain: "acme.com", RecordValues: []string{"10.0.0.5"}},
		{ID: 3, Type: "ip", Label: "10.0.0.5", IP: "10.0.0.5"},
		{ID: 4, Type: "service", Label: "https://pay.acme.com", URL: "https://pay.acme.com", Domain: "pay.acme.com", IP: "10.0.0.5"},
		{ID: 5, Type: "endpoint", Label: "POST /api/charge", URL: "https://pay.acme.com/api/charge"},
		{ID: 6, Type: "subdomain", Label: "blog.acme.com", Domain: "blog.acme.com", RootDomain: "acme.com"},
		{ID: 7, Type: "ip", Label: "10.0.0.9", IP: "10.0.0.9", BoundDomains: []string{"blog.acme.com"}},
		{ID: 8, Type: "root_domain", Label: "unrelated.org", Domain: "unrelated.org"},
	}
}

func TestBuildInfersEdges(t *testing.T) {
	g := Build(fixture())
	want := [][2]int64{{1, 2}, {2, 3}, {3, 4}, {2, 4}, {4, 5}, {1, 6}, {6, 7}}
	for _, e := range want {
		found := false
		for _, nb := range g.adj[e[0]] {
			if nb == e[1] {
				found = true
			}
		}
		if !found {
			t.Errorf("missing edge %d-%d", e[0], e[1])
		}
	}
	if len(g.adj[8]) != 0 {
		t.Error("unrelated asset should be isolated")
	}
}

func TestRankPrefersCrownJewelProximity(t *testing.T) {
	g := Build(fixture())
	jewels := map[int64]bool{5: true} // the payment endpoint
	findings := []Finding{
		{ID: 100, Name: "Critical on blog", Severity: "critical", AssetIDs: []int64{7}},
		{ID: 101, Name: "Medium on pay service", Severity: "medium", AssetIDs: []int64{4}},
		{ID: 102, Name: "Low on charge endpoint", Severity: "low", AssetIDs: []int64{5}},
		{ID: 103, Name: "Orphan", Severity: "high", AssetIDs: []int64{999}},
	}
	ranked := g.Rank(findings, jewels, Options{})
	byID := map[int64]Ranked{}
	for _, r := range ranked {
		byID[r.Finding.ID] = r
	}
	if r := byID[102]; r.JewelHops != 0 || r.Jewel == nil || r.Jewel.ID != 5 {
		t.Fatalf("finding on the jewel should be 0 hops: %+v", r)
	}
	if r := byID[101]; r.JewelHops != 1 || len(r.Path) != 2 || r.Path[0].ID != 4 || r.Path[1].ID != 5 {
		t.Fatalf("1-hop path wrong: %+v", r)
	}
	if byID[102].Score <= byID[100].Score || byID[101].Score <= byID[100].Score {
		t.Fatalf("jewel proximity should outrank severity alone: low-on-jewel=%v medium-near=%v critical-far=%v",
			byID[102].Score, byID[101].Score, byID[100].Score)
	}
	if r := byID[103]; r.BlastRadius != 0 || !strings.Contains(strings.Join(r.Reasons, ";"), "not linked") {
		t.Fatalf("orphan finding: %+v", r)
	}
	if ranked[len(ranked)-1].Finding.ID == 102 {
		t.Fatal("ranking order inverted")
	}
}

func TestBlastRadiusRespectsHops(t *testing.T) {
	g := Build(fixture())
	r1 := g.Rank([]Finding{{ID: 1, Severity: "high", AssetIDs: []int64{1}}}, nil, Options{BlastHops: 1})
	r2 := g.Rank([]Finding{{ID: 1, Severity: "high", AssetIDs: []int64{1}}}, nil, Options{BlastHops: 3})
	if r1[0].BlastRadius >= r2[0].BlastRadius {
		t.Fatalf("larger radius should reach more assets: %d vs %d", r1[0].BlastRadius, r2[0].BlastRadius)
	}
	if r1[0].BlastRadius != 3 { // itself + pay + blog
		t.Fatalf("1-hop blast radius = %d, want 3", r1[0].BlastRadius)
	}
}
