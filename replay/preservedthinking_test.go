package replay

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/staysup/agentbus/body"
	"github.com/staysup/agentbus/event"
)

// Anthropic's "Prefix checks on thinking blocks" (platform.claude.com/docs/en/
// build-with-claude/preserved-thinking/prefix-checks, read 2026-11-29): "A
// prefix check fails if `system`, `tools`, or an earlier message changed after
// Claude produced a block." It runs on Claude Fable 5.2, Mythos 5.2, Mythos 5.1,
// Fable 5.1, Opus 5.5, Sonnet 5.5 and Haiku 5.5. Fable 5.2 and both Mythos
// models answer 400 ("Invalid `signature` in `thinking` block. The block is
// bound to a different conversation."); the others may.
//
// "Change tools or instructions without failing the prefix check" (same
// section): "If your own code summarizes or cuts older turns ... After your
// own summary or cut, a kept turn's thinking fails the prefix check, because
// the messages it followed are gone. Remove that thinking, or send drop_block."
// and "If your code clears, shortens, or re-encodes something it already sent,
// the thinking after it becomes invalid."
//
// A history step (budget.go) shortens tool results and inputs and replaces old
// turns with a summary, and keeps the newer turns' thinking blocks as they
// were. Those blocks come after the change.

// thinkingSigs are the signatures of m's thinking blocks.
func thinkingSigs(m json.RawMessage) []string {
	els, _ := body.Elements(field(m, "content"))
	var out []string
	for _, b := range els {
		if t := body.Label(b, "type"); t == "thinking" || t == "redacted_thinking" {
			out = append(out, textOf(field(b, "signature")))
		}
	}
	return out
}

// changedAt is the index of the first message a step made: a stub or the
// summary.
func changedAt(msgs []json.RawMessage) int {
	for i, m := range msgs {
		if isStub(m) || strings.Contains(string(m), summaryMark) {
			return i
		}
	}
	return -1
}

func TestAStepLeavesNoThinkingAfterTheChange(t *testing.T) {
	const model = "claude-fable-5-2"
	s := claudeSession
	s.model = model
	first, loop := s.first, s.loop
	s.first = func(n int, p string) string { return strings.ReplaceAll(first(n, p), "claude-x", model) }
	s.loop = func(n int, p string) string {
		// Each turn's thinking block carries a signature of its own, made
		// before any step.
		return strings.ReplaceAll(strings.ReplaceAll(loop(n, p), "claude-x", model), "U0lH", fmt.Sprintf("SIG%02d", n))
	}
	ps := s.run(t, 16, 12000)
	stepTurn := 0
	for i := 2; i < len(ps) && stepTurn == 0; i++ {
		for _, e := range ps[i].events {
			if e.Kind == event.HistoryShortened {
				stepTurn = i
			}
		}
	}
	if stepTurn == 0 {
		t.Fatal("no step was taken")
	}
	// Every request of the turn that took the first step, and of the turn
	// after it (which takes none and carries the step's bytes), holds only
	// thinking that came before the first changed message or was made after
	// the step (turn stepTurn's own).
	for _, i := range []int{stepTurn, stepTurn + 1} {
		for name, msgs := range map[string][]json.RawMessage{"first": ps[i].first, "loop": ps[i].loop} {
			at := changedAt(msgs)
			if at < 0 {
				t.Fatalf("t%d %s: no changed message", i, name)
			}
			for j := at + 1; j < len(msgs); j++ {
				for _, sig := range thinkingSigs(msgs[j]) {
					var from int
					fmt.Sscanf(sig, "SIG%d", &from)
					if from > 0 && from < stepTurn {
						t.Errorf("t%d %s request: message %d keeps turn %d's thinking block (made before the step at t%d), after message %d which the step changed: the prefix check fails on %s", i, name, j, from, stepTurn, at, model)
					}
				}
			}
		}
	}
}
