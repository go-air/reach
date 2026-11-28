package iic_test

import (
	"math/rand"
	"testing"

	"github.com/go-air/gini/logic"
	"github.com/go-air/gini/z"
	"github.com/go-air/reach/iic"
)

// falseInits is s with every latch starting false: a latch that started
// true is replaced by one holding its negation. The two circuits have the
// same behaviour. Answers the circuit and what m became.
func falseInits(s *logic.S, bad z.Lit) (*logic.S, z.Lit) {
	d := logic.NewS()
	to := make([]z.Lit, s.Len())
	to[0] = d.F // var 0 unused
	tr := func(m z.Lit) z.Lit {
		r := to[m.Var()]
		if !m.IsPos() {
			r = r.Not()
		}
		return r
	}
	to[s.T.Var()] = d.T
	if !s.T.IsPos() {
		to[s.T.Var()] = d.F
	}
	for i := 1; i < s.Len(); i++ {
		m := z.Var(i).Pos()
		switch s.Type(m) {
		case logic.SInput:
			to[i] = d.Lit()
		case logic.SLatch:
			l := d.Latch(d.F)
			if s.Init(m) == s.T {
				l = l.Not()
			}
			to[i] = l
		case logic.SAnd:
			a, b := s.Ins(m)
			to[i] = d.And(tr(a), tr(b))
		}
	}
	for _, m := range s.Latches {
		l, n := tr(m), tr(s.Next(m))
		if !l.IsPos() {
			l, n = l.Not(), n.Not()
		}
		d.SetNext(l, n)
	}
	return d, tr(bad)
}

func siftCircuit() (*logic.S, z.Lit) {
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
	return s, bad
}

// TestInitWitness is the smallest circuit found on which Try panicked in
// sift ("wilma!"): a clause being pushed was not kept by a step. No input
// matters and bad is a latch; m6 is always true, so bad is never reached.
// The cause was an obligation whose witness against the initial states was
// a literal of the state and not of its justified cube (findInit). It did
// not depend on latches starting true: the same circuit with every latch
// starting false panicked as well.
func TestInitWitness(t *testing.T) {
	s, bad := siftCircuit()
	if res, ok := try(iic.New(s, bad)); !ok || res != -1 {
		t.Errorf("as found: Try = %d, answered %t; want -1", res, ok)
	}
	f, fbad := falseInits(s, bad)
	if res, ok := try(iic.New(f, fbad)); !ok || res != -1 {
		t.Errorf("with every latch starting false: Try = %d, answered %t; want -1", res, ok)
	}
}

// TestInitWitnessSearch looks for a panic among random circuits whose bad
// is a latch, as given and with every latch made to start false.
func TestInitWitnessSearch(t *testing.T) {
	n := 60000
	if testing.Short() {
		n = 2000
	}
	r := rand.New(rand.NewSource(13))
	for it := 0; it < n; it++ {
		seed := r.Int63()
		rr := rand.New(rand.NewSource(seed))
		nIn, nL, nG := rr.Intn(3), 1+rr.Intn(5), rr.Intn(8)
		s, bad := randSys(rr, nIn, nL, nG, true)
		b := s.Latch(s.F)
		s.SetNext(b, bad)
		res, ok := try(iic.New(s, b))
		f, fb := falseInits(s, b)
		fres, fok := try(iic.New(f, fb))
		if !ok || !fok {
			t.Errorf("seed %d: Try panicked (as given: answered %t; all starting false: answered %t)", seed, ok, fok)
		} else if res != fres {
			t.Errorf("seed %d: Try = %d as given, %d with every latch starting false", seed, res, fres)
		}
	}
}
