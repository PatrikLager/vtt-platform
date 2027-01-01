package engine_test

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

var qaEFBounds = []int32{math.MinInt32, math.MinInt32 + 1, -7, -1, 0, 1, 7, math.MaxInt32 - 1, math.MaxInt32}

func qaEFActor(r *vttv1.Resource) *vttv1.Envelope {
	return &vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{
		Actor: &vttv1.Actor{ActorId: "alba", Name: "Alba", Resources: map[string]*vttv1.Resource{"pool": r}}}}}
}

func qaEFState(t *testing.T, log ...*vttv1.Envelope) *engine.State {
	t.Helper()
	st := engine.NewState()
	for i, e := range log {
		e.Sequence = int64(i + 1)
		if err := engine.Apply(st, e); err != nil {
			t.Fatalf("entry %d is refused: %v", i, err)
		}
	}
	return st
}

func qaEFChange(delta, now int32, changed *int32) *vttv1.Envelope {
	return &vttv1.Envelope{Sequence: 9, Payload: &vttv1.Envelope_ResourceChanged{ResourceChanged: &vttv1.ResourceChanged{
		ActorId: "alba", Resource: "pool", Delta: delta, NewValue: now, Changed: changed}}}
}

func qaEFLands(r *vttv1.Resource, delta int32) int64 {
	v := max(int64(r.Current)+int64(delta), int64(r.Min))
	if r.Max > 0 {
		v = min(v, int64(r.Max))
	}
	return v
}

func qaEFJSON(t *testing.T, st *engine.State) string {
	t.Helper()
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// VTT-1493 VTT-1494
func TestQAEFAChangeStopsAtTheSheetsBoundsAndStatesOnlyWhatItMade(t *testing.T) {
	stopped, unstatable, beyond := 0, 0, 0
	for _, low := range qaEFBounds {
		for _, top := range qaEFBounds {
			if top > 0 && low > top {
				continue
			}
			for _, cur := range qaEFBounds {
				for _, delta := range qaEFBounds {
					r := &vttv1.Resource{Current: cur, Min: low, Max: top}
					want := qaEFLands(r, delta)
					made := want - int64(cur)
					if want == int64(low) && int64(cur)+int64(delta) < want {
						stopped++
					}
					name := fmt.Sprintf("%d in %d..%d by %d", cur, low, top, delta)
					try := func(now int32, changed *int32, ok bool) {
						t.Helper()
						st := qaEFState(t, qaEFActor(proto.Clone(r).(*vttv1.Resource)))
						before := qaEFJSON(t, st)
						err := engine.Apply(st, qaEFChange(delta, now, changed))
						if (err == nil) != ok {
							t.Errorf("%s to %d stating %v: accepted %v, want %v (%v)", name, now, changed, err == nil, ok, err)
							return
						}
						got := st.Actors["alba"].Resources["pool"]
						if ok && !proto.Equal(got, &vttv1.Resource{Current: now, Min: low, Max: top}) {
							t.Errorf("%s: the sheet holds %v", name, got)
						}
						if !ok && qaEFJSON(t, st) != before {
							t.Errorf("%s: a refused change moved the state", name)
						}
					}
					if want > math.MaxInt32 {
						try(int32(uint32(want)), nil, false)
						try(math.MaxInt32, nil, false)
						try(cur, proto.Int32(0), false)
						beyond++
						continue
					}
					now := int32(want)
					try(now, nil, true)
					fits := made >= math.MinInt32 && made <= math.MaxInt32
					try(now, proto.Int32(int32(made)), fits)
					if !fits {
						unstatable++
					}
					if made+1 <= math.MaxInt32 && made >= math.MinInt32 {
						try(now, proto.Int32(int32(made+1)), false)
					}
					if int64(delta) != made {
						try(now, proto.Int32(delta), false)
					}
					if made != 0 {
						try(now, proto.Int32(0), false)
					}
					if want > math.MinInt32 {
						try(now-1, nil, false)
					}
					if want < math.MaxInt32 {
						try(now+1, nil, false)
					}
				}
			}
		}
	}
	if stopped == 0 || unstatable == 0 || beyond == 0 {
		t.Fatalf("stopped %d, unstatable %d, beyond %d: a side is not shown", stopped, unstatable, beyond)
	}
}

// VTT-1493 VTT-1526
func TestQAEFAMinimumHoldsThroughARunOfChanges(t *testing.T) {
	st := qaEFState(t,
		qaEFActor(&vttv1.Resource{Current: 9, Min: 3}),
		&vttv1.Envelope{Payload: &vttv1.Envelope_ResourceAdded{ResourceAdded: &vttv1.ResourceAdded{
			ActorId: "alba", Resource: "debt", Value: &vttv1.Resource{Current: 2, Min: -4, Max: 5}}}})
	for _, c := range []struct {
		name                string
		delta, now, changed int32
	}{
		{"pool", -4, 5, -4}, {"pool", -4, 3, -2}, {"pool", -1, 3, 0}, {"pool", 50, 53, 50},
		{"debt", -5, -3, -5}, {"debt", -5, -4, -1}, {"debt", 20, 5, 9},
	} {
		e := qaEFChange(c.delta, c.now, &c.changed)
		e.GetResourceChanged().Resource = c.name
		if err := engine.Apply(st, e); err != nil {
			t.Fatalf("%v: %v", c, err)
		}
	}
	want := map[string]*vttv1.Resource{"pool": {Current: 53, Min: 3}, "debt": {Current: 5, Min: -4, Max: 5}}
	for k, w := range want {
		if got := st.Actors["alba"].Resources[k]; !proto.Equal(got, w) {
			t.Errorf("%s is %v, want %v", k, got, w)
		}
	}
}

// VTT-1493 VTT-1494
func TestQAEFTheFoldReadsNoBufferAndNoSpill(t *testing.T) {
	plain := qaEFState(t, qaEFActor(&vttv1.Resource{Current: 5, Min: 1, Max: 6}), qaEFChange(-9, 1, proto.Int32(-4)))
	for _, name := range []string{"pool", "held by nobody"} {
		e := qaEFChange(-9, 1, proto.Int32(-4))
		e.GetResourceChanged().BufferOf, e.GetResourceChanged().SpilledFrom = name, name
		st := qaEFState(t, qaEFActor(&vttv1.Resource{Current: 5, Min: 1, Max: 6}), e)
		if got, want := qaEFJSON(t, st), qaEFJSON(t, plain); got != want {
			t.Errorf("%q:\n got %s\nwant %s", name, got, want)
		}
	}
}

func qaEFTallies() map[string]*int32 {
	return map[string]*int32{
		"none": nil, "zero": proto.Int32(0), "three": proto.Int32(3),
		"least": proto.Int32(math.MinInt32), "most": proto.Int32(math.MaxInt32),
	}
}

// VTT-1497
func TestQAEFAReferenceChangedSetsOrClearsTheTally(t *testing.T) {
	for from, a := range qaEFTallies() {
		for to, b := range qaEFTallies() {
			for _, onSheet := range []bool{true, false} {
				ref := &vttv1.Reference{EntryId: "rope", Place: "belt", State: "coiled", Tally: a}
				other := &vttv1.Reference{EntryId: "rope", Place: "belt", State: "coiled", Tally: proto.Int32(0)}
				actor := &vttv1.Actor{ActorId: "alba", References: map[string]*vttv1.Reference{"r-2": other}}
				log := []*vttv1.Envelope{{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{Actor: actor}}}}
				if onSheet {
					actor.References["r-1"] = ref
				} else {
					log = append(log, &vttv1.Envelope{Payload: &vttv1.Envelope_ReferenceAdded{
						ReferenceAdded: &vttv1.ReferenceAdded{ActorId: "alba", ReferenceId: "r-1", Reference: ref}}})
				}
				st := qaEFState(t, log...)
				if got := st.Actors["alba"].References["r-1"]; !proto.Equal(got, ref) {
					t.Errorf("%s: added as %v, want %v", from, got, ref)
				}
				held := st.Snapshot()
				kept := qaEFJSON(t, held)
				ev := &vttv1.Envelope{Sequence: 9, Payload: &vttv1.Envelope_ReferenceChanged{ReferenceChanged: &vttv1.ReferenceChanged{
					ActorId: "alba", ReferenceId: "r-1", Place: "bag", Tally: b}}}
				if err := engine.Apply(st, ev); err != nil {
					t.Fatal(err)
				}
				want := &vttv1.Reference{EntryId: "rope", Place: "bag", Tally: b}
				if got := st.Actors["alba"].References["r-1"]; !proto.Equal(got, want) {
					t.Errorf("%s to %s: %v, want %v", from, to, got, want)
				}
				if got := st.Actors["alba"].References["r-2"]; !proto.Equal(got, other) {
					t.Errorf("%s to %s: the other reference is %v", from, to, got)
				}
				if qaEFJSON(t, held) != kept {
					t.Errorf("%s to %s: a snapshot taken before moved", from, to)
				}
				if n := strings.Count(qaEFJSON(t, st), `"tally":`); n != map[bool]int{true: 2, false: 1}[b != nil] {
					t.Errorf("%s to %s: the dump states %d tallies", from, to, n)
				}
			}
		}
	}
}

// VTT-1497
func TestQAEFAFaultyReferenceChangedIsRefusedActorFirst(t *testing.T) {
	sheet := func() *engine.State {
		return qaEFState(t, &vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{ActorAdded: &vttv1.ActorAdded{
			Actor: &vttv1.Actor{ActorId: "alba", References: map[string]*vttv1.Reference{"r-1": {EntryId: "rope"}}}}}})
	}
	for _, c := range []struct{ actor, ref, says, not string }{
		{"zed", "r-9", "zed", "r-9"}, {"zed", "r-1", "zed", "r-1"}, {"alba", "r-9", "r-9", "zed"},
	} {
		st := sheet()
		before := qaEFJSON(t, st)
		err := engine.Apply(st, &vttv1.Envelope{Sequence: 9, Payload: &vttv1.Envelope_ReferenceChanged{
			ReferenceChanged: &vttv1.ReferenceChanged{ActorId: c.actor, ReferenceId: c.ref, Tally: proto.Int32(0)}}})
		if err == nil || !strings.Contains(err.Error(), c.says) || strings.Contains(err.Error(), c.not) {
			t.Errorf("%s/%s: %v", c.actor, c.ref, err)
		}
		if qaEFJSON(t, st) != before {
			t.Errorf("%s/%s: a refused change moved the state", c.actor, c.ref)
		}
	}
}

// VTT-1506 VTT-1508
func TestQAEFTheWorldHoldsTheWholeQuestion(t *testing.T) {
	ask := &vttv1.UseAsked{
		UseId: "use-1",
		SoFar: &vttv1.AbilityUsed{ActorId: "bodil", AbilityId: "take", UseId: "use-1", TargetIds: []string{"alba"}, UntoldActorIds: []string{"alba"}},
		Given: []*vttv1.Given{{Ordinal: 1, ReferenceId: proto.String("r-1"), ChosenNames: []string{"Rope"}}},
		Question: &vttv1.Question{Ordinal: 2, Kind: vttv1.Question_KIND_ITEM, Wording: "Which?", AskedActorId: "bodil", SheetActorId: "alba",
			Items: []*vttv1.Question_Item{{ReferenceId: "r-1", EntryId: "rope", Name: "Rope", Place: "belt"}}},
	}
	st := qaEFState(t, &vttv1.Envelope{Payload: &vttv1.Envelope_UseAsked{UseAsked: proto.Clone(ask).(*vttv1.UseAsked)}})
	if !proto.Equal(st.Waiting, ask) {
		t.Errorf("the world holds %v, want %v", st.Waiting, ask)
	}
}
