package eventgen_test

import (
	"math/rand"
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/eventgen"
)

// VTT-1493 VTT-1494
func TestQAEFEachLegalDrawOfAResourceChangeIsTheOneTheSheetTakes(t *testing.T) {
	stated, unstated, short, illegal := 0, 0, 0, 0
	for seed := range int64(40) {
		rng, m := rand.New(rand.NewSource(seed)), eventgen.New() //nolint:gosec // a seeded walk, not a secret
		sheets := map[string]map[string]*vttv1.Resource{}
		for i := range 1500 {
			a := m.Step(rng, i)
			if a.Env == nil {
				continue
			}
			if a.MustFail {
				if a.Env.GetResourceChanged() != nil {
					illegal++
				}
				continue
			}
			m.Accepted(a, int64(i+1))
			switch p := a.Env.Payload.(type) {
			case *vttv1.Envelope_ActorAdded:
				held := map[string]*vttv1.Resource{}
				for k, r := range p.ActorAdded.Actor.Resources {
					held[k] = &vttv1.Resource{Current: r.Current, Min: r.Min, Max: r.Max}
				}
				sheets[p.ActorAdded.Actor.ActorId] = held
			case *vttv1.Envelope_ActorRemoved:
				delete(sheets, p.ActorRemoved.ActorId)
			case *vttv1.Envelope_ResourceAdded:
				r := p.ResourceAdded.Value
				sheets[p.ResourceAdded.ActorId][p.ResourceAdded.Resource] =
					&vttv1.Resource{Current: r.Current, Min: r.Min, Max: r.Max}
			case *vttv1.Envelope_ResourceRemoved:
				delete(sheets[p.ResourceRemoved.ActorId], p.ResourceRemoved.Resource)
			case *vttv1.Envelope_ResourceChanged:
				c := p.ResourceChanged
				r := sheets[c.ActorId][c.Resource]
				if r == nil {
					t.Fatalf("seed %d: %v is called legal and names nothing held", seed, c)
				}
				want := max(int64(r.Current)+int64(c.Delta), int64(r.Min))
				if r.Max > 0 {
					want = min(want, int64(r.Max))
				}
				made := want - int64(r.Current)
				if int64(c.NewValue) != want || (c.Changed != nil && int64(*c.Changed) != made) {
					t.Errorf("seed %d: %v on %v, want %d by %d", seed, c, r, want, made)
				}
				if c.Changed == nil {
					unstated++
				} else {
					stated++
					if made != int64(c.Delta) {
						short++
					}
				}
				r.Current = c.NewValue
			}
		}
	}
	if stated == 0 || unstated == 0 || short == 0 || illegal == 0 {
		t.Errorf("stated %d, unstated %d, stopped short %d, illegal %d: one is never drawn", stated, unstated, short, illegal)
	}
}
