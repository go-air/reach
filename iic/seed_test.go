package iic_test

import (
	"fmt"
	"math/rand"
	"testing"
	"time"

	"github.com/go-air/reach"
	"github.com/go-air/reach/iic"
)

// found is what one run of a checker found, as text to compare.
func found(mc *iic.T, res int) string {
	o := &reach.Output{}
	mc.FillOutput(o)
	s := fmt.Sprintf("res %d", res)
	for _, r := range o.Results() {
		s += fmt.Sprintf(" depth %d invariant %v", r.Depth, r.Invariant)
		if r.Trace != nil {
			s += fmt.Sprintf(" trace %v", r.Trace.Latches)
		}
	}
	return s
}

// The same problem under the same seed is searched the same way, whatever
// the process's shared source of random numbers gives meanwhile: a checker
// draws on a source of its own.
func TestASeedDecidesTheSearch(t *testing.T) {
	r := rand.New(rand.NewSource(11))
	run := func(seed, checkerSeed int64) string {
		rr := rand.New(rand.NewSource(seed))
		s, bad := randSys(rr, 3, 14, 60, true)
		mc := iic.New(s, bad)
		mc.Options().Duration = 20 * time.Second
		if checkerSeed != 0 {
			mc.Options().Seed = checkerSeed
		}
		res, ok := try(mc)
		if !ok {
			t.Fatalf("seed %d: the checker panicked", seed)
		}
		if res == 0 {
			t.Fatalf("seed %d: not decided", seed)
		}
		return found(mc, res)
	}
	proofs, varied := 0, 0
	for it := 0; it < 300; it++ {
		seed := r.Int63()
		rand.Seed(seed) //nolint:staticcheck // the shared source, put somewhere else for each run
		a := run(seed, 0)
		rand.Seed(seed + 1) //nolint:staticcheck
		for i := 0; i < it%7; i++ {
			rand.Int()
		}
		b := run(seed, 0)
		if a != b {
			t.Errorf("seed %d: two runs differ:\n%s\n%s", seed, a, b)
		}
		if a[:6] == "res -1" {
			proofs++
		}
		if c := run(seed, 1+int64(it)); c != a {
			varied++
			// Another seed may search another way, to the same answer.
			if c[:6] != a[:6] {
				t.Errorf("seed %d: the answer depends on the checker's seed:\n%s\n%s", seed, a, c)
			}
		}
	}
	t.Logf("300 problems, %d proved unreachable; another seed gave another search in %d", proofs, varied)
	// If no seed ever changes a search, the comparison above shows nothing.
	if varied == 0 {
		t.Errorf("no problem here is searched differently under another seed: the test compares nothing")
	}
}
