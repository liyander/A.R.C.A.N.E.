package db

import (
	"testing"
)

func TestNormalizeCouncil(t *testing.T) {
	zero := int64(0)
	c := NormalizeCouncil(TaskCouncil{MemberProfileIDs: []int64{3, 0, 3, -1, 7, 9}, ModeratorProfileID: &zero, DebateRounds: 99})
	if got, want := c.MemberProfileIDs, []int64{3, 7, 9}; len(got) != len(want) || got[0] != 3 || got[1] != 7 || got[2] != 9 {
		t.Fatalf("members = %v, want %v", got, want)
	}
	if c.ModeratorProfileID != nil {
		t.Fatalf("a zero moderator must normalize to nil")
	}
	if c.DebateRounds != MaxCouncilDebateRounds {
		t.Fatalf("rounds = %d, want clamp to %d", c.DebateRounds, MaxCouncilDebateRounds)
	}
	if NormalizeCouncil(TaskCouncil{}).DebateRounds != DefaultCouncilDebateRounds {
		t.Fatalf("unset rounds must default to %d", DefaultCouncilDebateRounds)
	}
}

func TestTaskCouncilActiveAndModerator(t *testing.T) {
	var nilC *TaskCouncil
	if nilC.Active() || nilC.Moderator() != 0 {
		t.Fatal("nil council must be inactive with no moderator")
	}
	one := &TaskCouncil{Enabled: true, MemberProfileIDs: []int64{4}}
	if one.Active() {
		t.Fatal("a one-member council is not a council")
	}
	c := &TaskCouncil{Enabled: true, MemberProfileIDs: []int64{4, 5}}
	if !c.Active() || c.Moderator() != 4 {
		t.Fatalf("active=%v moderator=%d, want true/4 (first member by default)", c.Active(), c.Moderator())
	}
	m := int64(9)
	c.ModeratorProfileID = &m
	if c.Moderator() != 9 {
		t.Fatalf("explicit moderator ignored")
	}
}

func TestCouncilPersistence(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer d.Close()
	tk, err := d.CreateTask("council persistence test", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(tk.ID) //nolint:errcheck
	var ids []int64
	for _, name := range []string{"council-test-a", "council-test-b"} {
		id, err := d.SaveProfile(&LLMProfile{Name: name, Format: "openai", Model: "m-" + name, APIKey: "k"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
		defer d.Exec(`DELETE FROM llm_profiles WHERE id=$1`, id) //nolint:errcheck
	}

	if c, err := d.TaskCouncil(tk.ID); err != nil || c != nil {
		t.Fatalf("unsaved council = %v, %v; want nil, nil", c, err)
	}
	saved, err := d.SaveTaskCouncil(TaskCouncil{TaskID: tk.ID, Enabled: true, MemberProfileIDs: []int64{ids[1], ids[0], ids[1]},
		ModeratorProfileID: &ids[0], DebateRounds: 3, CrossCheck: true, PeerHelp: false, PlanDebate: true})
	if err != nil {
		t.Fatal(err)
	}
	if !saved.Active() || len(saved.MemberProfileIDs) != 2 || saved.MemberProfileIDs[0] != ids[1] || saved.Moderator() != ids[0] ||
		saved.Rounds() != 3 || saved.PeerHelp || !saved.CrossCheck {
		t.Fatalf("round trip mismatch: %+v", saved)
	}
	// Update in place.
	saved.Enabled = false
	saved.ModeratorProfileID = nil
	again, err := d.SaveTaskCouncil(*saved)
	if err != nil || again.Enabled || again.ModeratorProfileID != nil {
		t.Fatalf("update: %+v, %v", again, err)
	}

	// Messages: append, list all, list by thread, incremental.
	pid := ids[0]
	m1, err := d.AppendCouncilMessage(CouncilMessage{TaskID: tk.ID, Thread: "plan", Kind: "proposal", Author: "A", ProfileID: &pid, Content: "split it"})
	if err != nil || m1.ID == 0 {
		t.Fatalf("append: %+v, %v", m1, err)
	}
	if _, err := d.AppendCouncilMessage(CouncilMessage{TaskID: tk.ID, Thread: "finding:1", Kind: "review", Author: "B", Content: "VERDICT: rejected"}); err != nil {
		t.Fatal(err)
	}
	all, _ := d.CouncilMessages(tk.ID, "", 0, 0)
	plan, _ := d.CouncilMessages(tk.ID, "plan", 0, 0)
	newer, _ := d.CouncilMessages(tk.ID, "", m1.ID, 0)
	if len(all) != 2 || len(plan) != 1 || plan[0].ProfileID == nil || *plan[0].ProfileID != pid || len(newer) != 1 || newer[0].Thread != "finding:1" {
		t.Fatalf("listing: all=%d plan=%d newer=%d", len(all), len(plan), len(newer))
	}
}

func TestSettleCouncilFindingKeepsHumanTriage(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer d.Close()
	tk, err := d.CreateTask("council settle test", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(tk.ID) //nolint:errcheck
	insert := func(status string) int64 {
		var id int64
		if err := d.QueryRow(`INSERT INTO findings(task_id, vulnclass, summary, worker, status) VALUES($1,'xss','s','work#1',$2) RETURNING id`, tk.ID, status).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	pending, triaged := insert("pending"), insert("ignored")
	if got, _ := d.UnreviewedCouncilFindings(tk.ID, 10); len(got) != 2 {
		t.Fatalf("unreviewed = %d, want 2", len(got))
	}
	if err := d.SettleCouncilFinding(pending, CouncilVerdictRejected); err != nil {
		t.Fatal(err)
	}
	if err := d.SettleCouncilFinding(triaged, CouncilVerdictConfirmed); err != nil {
		t.Fatal(err)
	}
	status := func(id int64) (s, v string) {
		_ = d.QueryRow(`SELECT status, council_verdict FROM findings WHERE id=$1`, id).Scan(&s, &v)
		return
	}
	if s, v := status(pending); s != "false_positive" || v != CouncilVerdictRejected {
		t.Fatalf("pending finding → %s/%s, want false_positive/rejected", s, v)
	}
	if s, v := status(triaged); s != "ignored" || v != CouncilVerdictConfirmed {
		t.Fatalf("human-triaged finding → %s/%s, want status kept as ignored", s, v)
	}
	if got, _ := d.UnreviewedCouncilFindings(tk.ID, 10); len(got) != 0 {
		t.Fatalf("settled findings still listed as unreviewed: %d", len(got))
	}
}
