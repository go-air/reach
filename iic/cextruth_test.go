package iic_test

import (
	"fmt"
	"math/rand"
	"testing"
	"time"

	"github.com/go-air/gini/logic"
	"github.com/go-air/gini/z"
	"github.com/go-air/reach/bmc"
	"github.com/go-air/reach/iic"
)

// explicit answers, by enumeration, the least depth at which bad can be
// true, or -1.
func explicit(s *logic.S, bad z.Lit) int {
	var ins, ls []z.Lit
	for i := 1; i < s.Len(); i++ {
		m := z.Var(i).Pos()
		switch s.Type(m) {
		case logic.SInput:
			ins = append(ins, m)
		case logic.SLatch:
			ls = append(ls, m)
		}
	}
	vs := make([]bool, s.Len())
	enc := func() uint { // latch state
		var x uint
		for i, m := range ls {
			if vs[m.Var()] {
				x |= 1 << uint(i)
			}
		}
		return x
	}
	seen := map[uint]bool{}
	var init uint
	for i, m := range ls {
		if s.Init(m) == s.T {
			init |= 1 << uint(i)
		}
	}
	frontier := []uint{init}
	seen[init] = true
	for depth := 0; len(frontier) > 0; depth++ {
		var next []uint
		for _, st := range frontier {
			for iv := uint(0); iv < 1<<uint(len(ins)); iv++ {
				for i, m := range ls {
					vs[m.Var()] = st>>uint(i)&1 == 1
				}
				for i, m := range ins {
					vs[m.Var()] = iv>>uint(i)&1 == 1
				}
				s.Eval(vs)
				b := vs[bad.Var()]
				if !bad.IsPos() {
					b = !b
				}
				if b {
					return depth
				}
				nx := make([]bool, len(ls))
				for i, m := range ls {
					n := s.Next(m)
					v := vs[n.Var()]
					if !n.IsPos() {
						v = !v
					}
					nx[i] = v
				}
				for i, m := range ls {
					vs[m.Var()] = nx[i]
				}
				if e := enc(); !seen[e] {
					seen[e] = true
					next = append(next, e)
				}
			}
		}
		frontier = next
	}
	return -1
}

// The smallest case found in which bad depends on an input that also feeds
// a latch: i is an input, m starts false and becomes i, bad is !i & m. It is
// reachable at depth 1 (i true, then i false).
func TestBadOverInput(t *testing.T) {
	s := logic.NewS()
	i := s.Lit()
	m := s.Latch(s.F)
	s.SetNext(m, i)
	bad := s.And(i.Not(), m)
	if r := iic.New(s, bad).Try(); r != 1 {
		t.Errorf("Try = %d, want 1", r)
	}
}

func TestCexTruth(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	type k struct {
		iic, bmc int
		truth    bool
	}
	counts := map[k]int{}
	first := map[k]string{}
	for it := 0; it < 3000; it++ {
		seed := r.Int63()
		mk := func() (*logic.S, z.Lit) {
			rr := rand.New(rand.NewSource(seed))
			nIn, nL, nG := rr.Intn(3), 1+rr.Intn(5), rr.Intn(8)
			return randSys(rr, nIn, nL, nG, false)
		}
		s, bad := mk()
		d := explicit(s, bad)
		s1, bad1 := mk()
		ir, _ := try(iic.New(s1, bad1))
		s2, bad2 := mk()
		b := bmc.New(s2, bad2)
		b.SetMaxDepth(70)
		br := b.Try(5 * time.Second)
		key := k{ir, br, d >= 0}
		counts[key]++
		if _, ok := first[key]; !ok {
			first[key] = fmt.Sprintf("seed %d depth %d", seed, d)
		}
	}
	for key, n := range counts {
		t.Logf("iic %2d  bmc %2d  truly reachable %-5t : %4d   first %s", key.iic, key.bmc, key.truth, n, first[key])
		if (key.iic == 1) != key.truth {
			t.Errorf("IIC wrong %d times", n)
		}
	}
}

func dump(s *logic.S, bad z.Lit) string {
	out := ""
	for i := 1; i < s.Len(); i++ {
		m := z.Var(i).Pos()
		switch s.Type(m) {
		case logic.SInput:
			out += fmt.Sprintf("  %s input\n", m)
		case logic.SLatch:
			out += fmt.Sprintf("  %s latch init %s next %s\n", m, s.Init(m), s.Next(m))
		case logic.SAnd:
			a, b := s.Ins(m)
			out += fmt.Sprintf("  %s = %s & %s\n", m, a, b)
		}
	}
	return out + fmt.Sprintf("  bad %s (F=%s T=%s)\n", bad, s.F, s.T)
}
