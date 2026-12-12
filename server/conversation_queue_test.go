package server

import (
	"strings"
	"testing"
)

func TestConversationQueueOrderAndCap(t *testing.T) {
	s := &Server{}
	for i := 0; i < maxConversationQueue; i++ {
		if _, pos, err := s.enqueueLocked(7, "m", "agent m", nil); err != nil || pos != i+1 {
			t.Fatalf("enqueue %d: pos=%d err=%v", i, pos, err)
		}
	}
	if _, _, err := s.enqueueLocked(7, "overflow", "", nil); err == nil {
		t.Fatal("queue accepted more than the cap")
	}
	first := s.dequeueLocked(7)
	second := s.dequeueLocked(7)
	if first == nil || second == nil || first.ID >= second.ID {
		t.Fatalf("not FIFO: %+v %+v", first, second)
	}
	if got := len(s.queueSnapshot(7)); got != maxConversationQueue-2 {
		t.Fatalf("snapshot len = %d", got)
	}
	for s.dequeueLocked(7) != nil {
	}
	if _, ok := s.convQueue[7]; ok {
		t.Fatal("empty queue not removed")
	}
	if s.dequeueLocked(99) != nil {
		t.Fatal("dequeue on unknown conversation returned an item")
	}
}

func TestWithPageContext(t *testing.T) {
	if got := withPageContext("hi", "  "); got != "hi" {
		t.Fatalf("blank context changed the message: %q", got)
	}
	got := withPageContext("explain this", "File: reverse/a.out\nTab: disassembly")
	if !strings.HasPrefix(got, "explain this\n\n<page_context>\n") || !strings.HasSuffix(got, "</page_context>") {
		t.Fatalf("unexpected: %q", got)
	}
	long := withPageContext("x", strings.Repeat("a", maxPageContextRunes+50))
	if !strings.Contains(long, "…") || len([]rune(long)) > maxPageContextRunes+60 {
		t.Fatal("context not capped")
	}
}
