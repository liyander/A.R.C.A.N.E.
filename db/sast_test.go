package db

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/Autumn-27/artex/sast"
)

func TestSASTImportAndCorrelation(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v) - skipping", err)
	}
	defer d.Close()

	tag := fmt.Sprintf("t%d", time.Now().UnixNano())
	task, err := d.CreateTaskWithOptions("sast "+tag, "goal", TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(task.ID) })
	tid := task.ID

	in := []sast.Result{{
		Tool: "semgrep", RuleID: "sqli-" + tag, CWE: "CWE-89", Severity: "high", Message: "tainted SQL " + tag,
		FilePath: "src/Dao.java", StartLine: 12, EndLine: 12, RouteHint: "/api/orders/{id}", ParamHint: "id",
		CodeTrace: []string{"a:1 source", "b:2 sink"}, Fingerprint: "fp-" + tag,
	}}
	ins, skipped, err := d.ImportSASTResults(&tid, in)
	if err != nil || len(ins) != 1 || skipped != 0 {
		t.Fatalf("import: %v %d %v", ins, skipped, err)
	}
	t.Cleanup(func() { _ = d.DeleteSASTFinding(ins[0].ID) })
	if _, skipped, _ = d.ImportSASTResults(&tid, in); skipped != 1 {
		t.Fatalf("re-import must skip duplicates, skipped=%d", skipped)
	}

	// Runtime finding that proves the flaw, and an unrelated one.
	nodeID := int64(0)
	hit, err := d.AddFinding(tid, nodeID, "SQL Injection", "Orders SQLi", "high",
		"GET /api/orders/1002 injectable id", "id=1' returns a SQL error", "w", nil)
	if err != nil {
		t.Fatal(err)
	}
	miss, err := d.AddFinding(tid, nodeID, "XSS", "Search XSS", "medium", "reflected q", "alert(1)", "w", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.DeleteFinding(hit); _, _ = d.DeleteFinding(miss) })

	if _, err := d.AutoCorrelate(&tid); err != nil {
		t.Fatal(err)
	}
	all, err := d.ListCorrelations(ins[0].ID, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	// Other findings in a shared database may legitimately match too; assert
	// only on the two this test created.
	var link *Correlation
	for _, c := range all {
		if c.FindingID == miss {
			t.Fatalf("unrelated XSS finding must not be linked: %+v", c)
		}
		if c.FindingID == hit {
			link = c
		}
	}
	if link == nil || link.Status != CorrelationSuggested || link.Score < sast.MinSuggestScore {
		t.Fatalf("hit finding not linked as suggested: %+v (all=%d)", link, len(all))
	}
	links := []*Correlation{link}

	// Confirm: the static finding becomes confirmed.
	if _, err := d.SetCorrelationStatus(links[0].ID, CorrelationConfirmed); err != nil {
		t.Fatal(err)
	}
	list, _ := d.ListSASTFindings(&tid, 10)
	if len(list) != 1 || list[0].Status != SASTConfirmed || list[0].ConfirmedLinks < 1 {
		t.Fatalf("after confirm: %+v", list)
	}

	// Re-running auto must not downgrade a confirmed link.
	if _, err := d.AutoCorrelate(&tid); err != nil {
		t.Fatal(err)
	}
	again, _ := d.ListCorrelations(ins[0].ID, hit, CorrelationConfirmed)
	if len(again) != 1 {
		t.Fatalf("confirmed link lost: %+v", again)
	}

	// A rejected link is never resurrected.
	if _, err := d.SetCorrelationStatus(links[0].ID, CorrelationRejected); err != nil {
		t.Fatal(err)
	}
	_, _ = d.AutoCorrelate(&tid)
	if rej, _ := d.ListCorrelations(ins[0].ID, hit, CorrelationRejected); len(rej) != 1 {
		t.Fatalf("rejected link must stay rejected: %+v", rej)
	}

	// Manual link to the unrelated finding is confirmed with score 100.
	man, err := d.UpsertCorrelation(ins[0].ID, miss, 5, "manual", []string{"linked by analyst"})
	if err != nil || man.Status != CorrelationConfirmed || man.Score != 100 {
		t.Fatalf("manual=%+v err=%v", man, err)
	}
	if err := d.DeleteCorrelation(man.ID); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteCorrelation(man.ID); !errors.Is(err, ErrCorrelationNotFound) {
		t.Fatalf("second delete err=%v", err)
	}
	if err := d.SetSASTStatus(ins[0].ID, "bogus"); !errors.Is(err, ErrCorrelationInvalid) {
		t.Fatalf("bad status err=%v", err)
	}
}
