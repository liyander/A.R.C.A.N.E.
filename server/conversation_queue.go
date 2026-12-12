package server

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

// maxConversationQueue caps how many messages may wait behind a running turn.
const maxConversationQueue = 20

// maxPageContextRunes caps the agent-only page context sent with a message.
const maxPageContextRunes = 6000

// queuedMessage is a message sent while its conversation was busy. Text is what
// the user typed (shown in the queue and later in the transcript); Agent is the
// prepared message the agent receives (mentions resolved, attachment paths and
// page context appended).
type queuedMessage struct {
	ID          int64            `json:"id"`
	Text        string           `json:"text"`
	Attachments []chatAttachment `json:"attachments,omitempty"`
	Created     time.Time        `json:"created_at"`
	Agent       string           `json:"-"`
}

// enqueueLocked appends a message to a conversation's queue. Caller holds chatMu.
func (s *Server) enqueueLocked(convID int64, text, agentMsg string, atts []chatAttachment) (*queuedMessage, int, error) {
	if s.convQueue == nil {
		s.convQueue = map[int64][]*queuedMessage{}
	}
	if len(s.convQueue[convID]) >= maxConversationQueue {
		return nil, 0, errors.New("the queue is full (20 messages); wait for the agent or clear the queue")
	}
	s.convQSeq++
	item := &queuedMessage{ID: s.convQSeq, Text: text, Agent: agentMsg, Attachments: atts, Created: time.Now()}
	s.convQueue[convID] = append(s.convQueue[convID], item)
	return item, len(s.convQueue[convID]), nil
}

// dequeueLocked removes and returns the oldest queued message. Caller holds chatMu.
func (s *Server) dequeueLocked(convID int64) *queuedMessage {
	q := s.convQueue[convID]
	if len(q) == 0 {
		return nil
	}
	item := q[0]
	if len(q) == 1 {
		delete(s.convQueue, convID)
	} else {
		s.convQueue[convID] = q[1:]
	}
	return item
}

// queueSnapshot returns a copy of a conversation's queue for the client.
func (s *Server) queueSnapshot(convID int64) []queuedMessage {
	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	out := make([]queuedMessage, 0, len(s.convQueue[convID]))
	for _, q := range s.convQueue[convID] {
		out = append(out, *q)
	}
	return out
}

// startQueued runs a dequeued message. The conversation is already marked busy;
// if it no longer exists the mark and the rest of its queue are dropped.
func (s *Server) startQueued(convID int64, item *queuedMessage) {
	busyKey := s.convBusyKey(convID)
	pg := s.m.pg
	c, err := pg.GetConversation(convID)
	if err != nil || c == nil {
		if err != nil {
			log.Printf("[conv %d] queued message dropped: %v", convID, err)
		}
		s.chatMu.Lock()
		delete(s.chatBusy, busyKey)
		delete(s.convQueue, convID)
		s.chatMu.Unlock()
		return
	}
	s.launchConversationTurn(pg, c, item.Text, item.Agent, item.Attachments)
}

// withPageContext appends agent-only context (what the user is looking at).
func withPageContext(msg, ctx string) string {
	ctx = strings.TrimSpace(ctx)
	if ctx == "" {
		return msg
	}
	if utf8.RuneCountInString(ctx) > maxPageContextRunes {
		ctx = string([]rune(ctx)[:maxPageContextRunes]) + "…"
	}
	return msg + "\n\n<page_context>\n" + ctx + "\n</page_context>"
}

// pgDeleteQueuedMessage removes one waiting message: DELETE /api/conversations/{id}/queue/{qid}.
func (s *Server) pgDeleteQueuedMessage(w http.ResponseWriter, r *http.Request) {
	_, c, ok := s.convByID(w, r)
	if !ok {
		return
	}
	qid, ok := pathInt(r, "qid")
	if !ok {
		writeErr(w, 400, "bad queue id")
		return
	}
	s.chatMu.Lock()
	q := s.convQueue[c.ID]
	found := false
	for i, it := range q {
		if it.ID == qid {
			q = append(q[:i:i], q[i+1:]...)
			found = true
			break
		}
	}
	if len(q) == 0 {
		delete(s.convQueue, c.ID)
	} else {
		s.convQueue[c.ID] = q
	}
	s.chatMu.Unlock()
	if !found {
		writeErr(w, 404, "queued message not found (it may have started already)")
		return
	}
	writeJSON(w, 200, map[string]any{"queue": s.queueSnapshot(c.ID)})
}

// pgClearQueue drops every waiting message: DELETE /api/conversations/{id}/queue.
func (s *Server) pgClearQueue(w http.ResponseWriter, r *http.Request) {
	_, c, ok := s.convByID(w, r)
	if !ok {
		return
	}
	s.chatMu.Lock()
	n := len(s.convQueue[c.ID])
	delete(s.convQueue, c.ID)
	s.chatMu.Unlock()
	writeJSON(w, 200, map[string]any{"cleared": n})
}
