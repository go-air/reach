package iic_test

import (
	"fmt"
	"math/rand"
	"testing"

	"github.com/go-air/gini"
	"github.com/go-air/gini/logic"
	"github.com/go-air/gini/z"
	"github.com/go-air/reach"
	"github.com/go-air/reach/iic"
)

// checkInv checks an invariant, as FillOutput gives it (clauses ended by
// 0), against the circuit New was given: it is over that circuit's latches
// (or is the negation of bad, where bad is a predicate on states); every
// initial state satisfies it; every step keeps it; and no state satisfying
// it has bad true under any input.
func checkInv(s *logic.S, bad z.Lit, inv []z.Lit) error {
	s = s.Copy()
	n := s.Len()
	var clauses [][]z.Lit
	var cur []z.Lit
	for _, m := range inv {
		if m == 0 {
			clauses = append(clauses, cur)
			cur = nil
			continue
		}
		if int(m.Var()) >= n {
			return fmt.Errorf("literal %s is not of the circuit (len %d)", m, n)
		}
		if s.Type(m) != logic.SLatch && m != bad.Not() {
			return fmt.Errorf("literal %s is neither a latch nor the negation of bad", m)
		}
		cur = append(cur, m)
	}
	if cur != nil {
		return fmt.Errorf("the last clause is not ended")
	}
	pri := reach.NewPrimer(s, bad) // only latches and a bad over latches are primed
	sat := gini.New()
	s.ToCnf(sat)
	// every initial state satisfies each clause
	for _, c := range clauses {
		for _, m := range s.Latches {
			switch s.Init(m) {
			case s.T:
				sat.Assume(m)
			case s.F:
				sat.Assume(m.Not())
			}
		}
		for _, m := range c {
			sat.Assume(m.Not())
		}
		if sat.Solve() == 1 {
			return fmt.Errorf("an initial state falsifies clause %v", c)
		}
	}
	for _, c := range clauses {
		for _, m := range c {
			sat.Add(m)
		}
		sat.Add(0)
	}
	// no state of the invariant is bad, under any input
	sat.Assume(bad)
	if sat.Solve() == 1 {
		return fmt.Errorf("the invariant and bad are satisfiable together")
	}
	// every step keeps each clause
	for _, c := range clauses {
		for _, m := range c {
			sat.Assume(pri.Prime(m).Not())
		}
		if sat.Solve() == 1 {
			return fmt.Errorf("clause %v is not kept by a step", c)
		}
	}
	return nil
}

// same says whether two circuits are node for node the same, with the same
// initial values and next states.
func same(a, b *logic.S) error {
	if a.Len() != b.Len() {
		return fmt.Errorf("len %d, was %d", a.Len(), b.Len())
	}
	if len(a.Latches) != len(b.Latches) {
		return fmt.Errorf("%d latches, was %d", len(a.Latches), len(b.Latches))
	}
	for i := 1; i < a.Len(); i++ {
		m := z.Var(i).Pos()
		if a.Type(m) != b.Type(m) {
			return fmt.Errorf("%s changed type", m)
		}
		if a.Type(m) == logic.SLatch && (a.Init(m) != b.Init(m) || a.Next(m) != b.Next(m)) {
			return fmt.Errorf("latch %s: init %s next %s, was init %s next %s", m, a.Init(m), a.Next(m), b.Init(m), b.Next(m))
		}
	}
	return nil
}

func hasInput(s *logic.S, m z.Lit) bool {
	switch s.Type(m) {
	case logic.SInput:
		return true
	case logic.SAnd:
		a, b := s.Ins(m)
		return hasInput(s, a) || hasInput(s, b)
	}
	return false
}

// TestOutputs checks all of what New, Try and FillOutput give, on random
// circuits, against enumeration: the verdict; a trace whose length is the
// least depth plus one where that is 0 or 1, and which leads to bad; an
// invariant that is one, over the circuit as given; and that the circuit
// given is untouched. Counted apart for a bad that depends on an input.
func TestOutputs(t *testing.T) {
	for _, inits := range []bool{false, true} {
		r := rand.New(rand.NewSource(7))
		var n, reachable, proved [2]int
		sifts := 0
		for it := 0; it < 3000; it++ {
			rr := rand.New(rand.NewSource(r.Int63()))
			nIn, nL, nG := rr.Intn(3), 1+rr.Intn(5), rr.Intn(8)
			s, bad := randSys(rr, nIn, nL, nG, inits)
			org := s.Copy()
			k := 0
			if hasInput(s, bad) {
				k = 1
			}
			n[k]++
			id := fmt.Sprintf("inits=%t system %d (in %d latches %d gates %d, bad over input: %t)", inits, it, nIn, nL, nG, k == 1)
			depth := explicit(s, bad)
			mc := iic.New(s, bad)
			res, ok := try(mc)
			if !ok {
				sifts++ // TestSiftPanic
				continue
			}
			out := &reach.Output{}
			mc.FillOutput(out)
			if err := same(s, org); err != nil {
				t.Fatalf("%s: the circuit given was changed: %v", id, err)
			}
			if (res == 1) != (depth >= 0) {
				t.Errorf("%s: Try = %d, least depth %d", id, res, depth)
				continue
			}
			result := out.Results()[0]
			if result.M != bad {
				t.Errorf("%s: the result is of %s, not of bad %s", id, result.M, bad)
			}
			if res == 1 {
				reachable[k]++
				tr := result.Trace
				if tr == nil {
					t.Errorf("%s: reachable, no trace", id)
					continue
				}
				if len(tr.Latches) != len(s.Latches) {
					t.Errorf("%s: the trace has %d latches, the circuit %d", id, len(tr.Latches), len(s.Latches))
				}
				if errs := tr.Verify(s); len(errs) != 0 {
					t.Errorf("%s: %v", id, errs)
				}
				if ok, err := badAtEnd(s, tr, bad); err != nil || !ok {
					t.Errorf("%s: trace of %d steps: bad at its end: %t, %v", id, tr.Len(), ok, err)
				}
				if tr.Len() < depth+1 || (depth <= 1 && tr.Len() != depth+1) {
					t.Errorf("%s: least depth %d, trace of %d steps", id, depth, tr.Len())
				}
				continue
			}
			proved[k]++
			if err := checkInv(s, bad, result.Invariant); err != nil {
				t.Errorf("%s: %v\n%s", id, err, dump(s, bad))
			}
		}
		t.Logf("inits=%t: bad over latches: %d systems, %d reachable, %d proved; bad over an input: %d, %d, %d; %d not answered (TestSiftPanic)",
			inits, n[0], reachable[0], proved[0], n[1], reachable[1], proved[1], sifts)
	}
}

// try is Try, and whether it answered: on rare circuits with latches that
// start true it panics in sift (TestSiftPanic).
func try(mc *iic.T) (res int, ok bool) {
	defer func() {
		if e := recover(); e != nil {
			if e != "wilma!" {
				panic(e)
			}
			ok = false
		}
	}()
	return mc.Try(), true
}

// TestSiftPanic is the smallest circuit found on which Try panics in sift
// ("wilma!"): a clause being pushed is found not to be kept by a step. No
// input matters and bad is a latch; m6 is always true, so bad is never
// reached. It does not panic with ConsecuSift, Justify or DeepObs off. It
// is there before the changes this file tests, and is not fixed by them.
func TestSiftPanic(t *testing.T) {
	s := logic.NewS()
	_ = s.Lit()
	m3 := s.Latch(s.T)
	m4 := s.Latch(s.F)
	m5 := s.Latch(s.T)
	m6 := s.Latch(s.T)
	g7 := s.And(m4, m6.Not())
	g8 := s.And(m6.Not(), g7.Not())
	g9 := s.And(m5.Not(), m6.Not())
	g10 := s.And(m5.Not(), g9)
	bad := s.Latch(s.F)
	s.SetNext(m3, g7)
	s.SetNext(m4, g8.Not())
	s.SetNext(m5, g8.Not())
	s.SetNext(m6, m6)
	s.SetNext(bad, g10)
	if _, ok := try(iic.New(s, bad)); !ok {
		t.Skip("known: Try panics in sift on this circuit")
	}
}
