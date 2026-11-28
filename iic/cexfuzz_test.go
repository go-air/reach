package iic_test

import (
	"fmt"
	"math/rand"
	"testing"
	"time"

	"github.com/go-air/gini/logic"
	"github.com/go-air/gini/z"
	"github.com/go-air/reach"
	"github.com/go-air/reach/bmc"
	"github.com/go-air/reach/iic"
)

// randSys makes a small random sequential circuit and a bad literal.
func randSys(r *rand.Rand, nIn, nL, nG int, inits bool) (*logic.S, z.Lit) {
	s := logic.NewS()
	var ms, ls []z.Lit
	for i := 0; i < nIn; i++ {
		ms = append(ms, s.Lit())
	}
	for i := 0; i < nL; i++ {
		init := s.F
		if inits {
			switch r.Intn(3) {
			case 1:
				init = s.T
			}
		}
		m := s.Latch(init)
		ls = append(ls, m)
		ms = append(ms, m)
	}
	pick := func() z.Lit {
		m := ms[r.Intn(len(ms))]
		if r.Intn(2) == 0 {
			m = m.Not()
		}
		return m
	}
	for i := 0; i < nG; i++ {
		ms = append(ms, s.And(pick(), pick()))
	}
	for _, l := range ls {
		s.SetNext(l, pick())
	}
	// bad: a conjunction of a few, to make it rarer
	bad := s.And(pick(), s.And(pick(), pick()))
	return s, bad
}

// sim replays a trace by evaluation from the declared initial state and
// says whether bad is true at its last step.
func badAtEnd(s *logic.S, tr *reach.Trace, bad z.Lit) (bool, error) {
	vs := make([]bool, s.Len())
	for i, m := range tr.Latches {
		switch s.Init(m) {
		case s.T:
			vs[m.Var()] = true
		case s.F:
			vs[m.Var()] = false
		default:
			vs[m.Var()] = tr.LatchVal(i, 0)
		}
		if tr.LatchVal(i, 0) != vs[m.Var()] {
			return false, fmt.Errorf("latch %s starts %t in the trace, declared otherwise", m, tr.LatchVal(i, 0))
		}
	}
	for d := 0; d < tr.Len(); d++ {
		for i, m := range tr.Inputs {
			vs[m.Var()] = tr.InputVal(i, d)
		}
		for i, m := range tr.Latches {
			if tr.LatchVal(i, d) != vs[m.Var()] {
				return false, fmt.Errorf("depth %d: latch %s is %t in the trace, %t by simulation", d, m, tr.LatchVal(i, d), vs[m.Var()])
			}
		}
		s.Eval(vs)
		if d == tr.Len()-1 {
			b := vs[bad.Var()]
			if !bad.IsPos() {
				b = !b
			}
			return b, nil
		}
		nxt := make([]bool, len(tr.Latches))
		for i, m := range tr.Latches {
			n := s.Next(m)
			v := vs[n.Var()]
			if !n.IsPos() {
				v = !v
			}
			nxt[i] = v
		}
		for i, m := range tr.Latches {
			vs[m.Var()] = nxt[i]
		}
	}
	return false, nil
}

func fuzz(t *testing.T, inits bool, N int) {
	r := rand.New(rand.NewSource(1))
	kinds := map[string]int{}
	first := map[string]string{}
	note := func(k, d string) {
		kinds[k]++
		if _, ok := first[k]; !ok {
			first[k] = d
		}
	}
	reach1, longer := 0, 0
	for it := 0; it < N; it++ {
		seed := r.Int63()
		rr := rand.New(rand.NewSource(seed))
		nIn, nL, nG := rr.Intn(3), 1+rr.Intn(5), rr.Intn(8)
		s, bad := randSys(rr, nIn, nL, nG, inits)
		mc := iic.New(s, bad)
		res, _ := try(mc)
		// bmc as the reference, on a fresh copy
		rr2 := rand.New(rand.NewSource(seed))
		rr2.Intn(3)
		rr2.Intn(5)
		rr2.Intn(8)
		s2, bad2 := randSys(rr2, nIn, nL, nG, inits)
		b := bmc.New(s2, bad2)
		b.SetMaxDepth(1 << uint(nL+1))
		bres := b.Try(5 * time.Second)
		id := fmt.Sprintf("seed %d (in %d latches %d gates %d)", seed, nIn, nL, nG)
		if res == 1 != (bres == 1) {
			note("iic and bmc disagree", fmt.Sprintf("%s: iic %d bmc %d", id, res, bres))
			continue
		}
		if res != 1 {
			continue
		}
		reach1++
		out := &reach.Output{}
		mc.FillOutput(out)
		tr := out.Results()[0].Trace
		if tr == nil {
			note("reachable, no trace", id)
			continue
		}
		rr3 := rand.New(rand.NewSource(seed))
		rr3.Intn(3)
		rr3.Intn(5)
		rr3.Intn(8)
		s, bad = randSys(rr3, nIn, nL, nG, inits) // iic.New clears the inits of the one it was given
		if errs := tr.Verify(s); len(errs) != 0 {
			note("trace fails Verify", fmt.Sprintf("%s: %v", id, errs))
			continue
		}
		ok, err := badAtEnd(s, tr, bad)
		if err != nil {
			note("trace does not simulate", fmt.Sprintf("%s: %v", id, err))
			continue
		}
		if !ok {
			note("bad is false at the trace's end", fmt.Sprintf("%s: len %d", id, tr.Len()))
			continue
		}
		bo := &reach.Output{}
		b.FillOutput(bo)
		if btr := bo.Results()[0].Trace; btr != nil && tr.Len() > btr.Len() {
			longer++ // not a fault: IIC's trace need not be a shortest one
		}
	}
	t.Logf("%d systems, %d reachable, %d traces longer than bmc's", N, reach1, longer)
	for k, n := range kinds {
		t.Errorf("%s: %d times; first: %s", k, n, first[k])
	}
}

func TestCexFuzzInitFalse(t *testing.T) { fuzz(t, false, 3000) }
func TestCexFuzzInits(t *testing.T)     { fuzz(t, true, 3000) }
