package iic_test

import (
	"testing"

	"github.com/go-air/gini/logic"
	"github.com/go-air/gini/z"
	"github.com/go-air/reach"
	"github.com/go-air/reach/iic"
)

// shift builds a shift register of n latches, all starting false, fed by
// `in`: bad is "the last latch is true", first reachable at depth n.
// With n == 0 bad is the input itself, reachable at depth 0.
func shift(n int, free bool) (*logic.S, z.Lit) {
	s := logic.NewS()
	var prev z.Lit
	if free {
		prev = s.Lit()
	} else {
		prev = s.T
	}
	for i := 0; i < n; i++ {
		m := s.Latch(s.F)
		s.SetNext(m, prev)
		prev = m
	}
	return s, prev
}

func TestCexDepths(t *testing.T) {
	for _, free := range []bool{false, true} {
		for n := 0; n <= 6; n++ {
			s, bad := shift(n, free)
			mc := iic.New(s, bad)
			r := mc.Try()
			if r != 1 {
				t.Errorf("free=%t depth %d: Try = %d, want 1", free, n, r)
				continue
			}
			out := &reach.Output{}
			mc.FillOutput(out)
			res := out.Results()[0]
			if res.Trace == nil {
				t.Errorf("free=%t depth %d: reachable, no trace", free, n)
				continue
			}
			tr := res.Trace
			s, _ = shift(n, free) // iic.New clears the inits of the one it was given, and adds to it
			errs := tr.Verify(s)
			t.Logf("free=%t depth %d: trace len %d, verify errs %v", free, n, tr.Len(), errs)
			if tr.Len() != n+1 {
				t.Errorf("free=%t depth %d: trace has %d steps, want %d", free, n, tr.Len(), n+1)
			}
			if len(errs) != 0 {
				t.Errorf("free=%t depth %d: %v", free, n, errs)
			}
		}
	}
}
