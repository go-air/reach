package reach_test

import (
	"testing"
	"time"

	"github.com/go-air/gini/logic"
	"github.com/go-air/reach"
	"github.com/go-air/reach/bmc"
)

// A latch that starts true and goes false; bad is "the latch is false".
// The only counterexample is: depth 0 true, depth 1 false.
func TestTraceLatchInitTrue(t *testing.T) {
	s := logic.NewS()
	m := s.Latch(s.T)
	s.SetNext(m, s.F)
	bad := m.Not()
	b := bmc.New(s, bad)
	b.SetMaxDepth(4)
	if r := b.Try(time.Second); r != 1 {
		t.Fatalf("bmc: got %d, want 1", r)
	}
	out := &reach.Output{}
	b.FillOutput(out)
	tr := out.Results()[0].Trace
	if tr == nil {
		t.Fatalf("no trace")
	}
	if !tr.LatchVal(0, 0) {
		t.Errorf("latch with Init == s.T is false at depth 0 of the trace")
	}
}
