package engine_test

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

func qachAdded(a *vttv1.Actor) *vttv1.Envelope {
	a.ActorId = "a"
	a.Name = "A"
	a.Kind = vttv1.ActorKind_ACTOR_KIND_NON_PARTY
	return &vttv1.Envelope{Sequence: 1, Payload: &vttv1.Envelope_ActorAdded{
		ActorAdded: &vttv1.ActorAdded{Actor: a},
	}}
}

// VTT-1421
func TestQACHTheFoldBoundsACategorysKeyAndWord(t *testing.T) {
	at := strings.Repeat("k", 128)
	over := strings.Repeat("k", 129)
	wideAt := strings.Repeat("é", 64)
	wideOver := strings.Repeat("é", 65)
	per := func(key, word string) map[string]*vttv1.PerValue {
		return map[string]*vttv1.PerValue{key: {Numbers: map[string]int32{word: 7, "other": -1}}}
	}
	cases := map[string]struct {
		actor *vttv1.Actor
		folds bool
	}{
		"a category":                    {&vttv1.Actor{Categories: map[string]string{"golf": "kilo"}}, true},
		"a key at the bound":            {&vttv1.Actor{Categories: map[string]string{at: "kilo"}}, true},
		"a word at the bound":           {&vttv1.Actor{Categories: map[string]string{"golf": at}}, true},
		"a key of wide letters at it":   {&vttv1.Actor{Categories: map[string]string{wideAt: "kilo"}}, true},
		"a word of wide letters at it":  {&vttv1.Actor{Categories: map[string]string{"golf": wideAt}}, true},
		"a key over the bound":          {&vttv1.Actor{Categories: map[string]string{over: "kilo"}}, false},
		"a word over the bound":         {&vttv1.Actor{Categories: map[string]string{"golf": over}}, false},
		"a key of wide letters over":    {&vttv1.Actor{Categories: map[string]string{wideOver: "kilo"}}, false},
		"a word of wide letters over":   {&vttv1.Actor{Categories: map[string]string{"golf": wideOver}}, false},
		"an empty key":                  {&vttv1.Actor{Categories: map[string]string{"": "kilo"}}, false},
		"an empty word":                 {&vttv1.Actor{Categories: map[string]string{"golf": ""}}, false},
		"the second of two over":        {&vttv1.Actor{Categories: map[string]string{"golf": "kilo", "hotel": over}}, false},
		"a number per value":            {&vttv1.Actor{PerValue: per("golf", "kilo")}, true},
		"per value, a key at the bound": {&vttv1.Actor{PerValue: per(at, "kilo")}, true},
		"per value, a word at it":       {&vttv1.Actor{PerValue: per("golf", at)}, true},
		"per value, wide letters at it": {&vttv1.Actor{PerValue: per(wideAt, wideAt)}, true},
		"per value, a key over":         {&vttv1.Actor{PerValue: per(over, "kilo")}, false},
		"per value, a word over":        {&vttv1.Actor{PerValue: per("golf", over)}, false},
		"per value, a wide key over":    {&vttv1.Actor{PerValue: per(wideOver, "kilo")}, false},
		"per value, a wide word over":   {&vttv1.Actor{PerValue: per("golf", wideOver)}, false},
		"per value, an empty key":       {&vttv1.Actor{PerValue: per("", "kilo")}, false},
		"per value, an empty word":      {&vttv1.Actor{PerValue: per("golf", "")}, false},
		"both, the per-value word over": {&vttv1.Actor{Categories: map[string]string{"golf": "kilo"}, PerValue: per("hotel", over)}, false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			st := engine.NewState()
			sent := qachAdded(c.actor)
			kept := proto.Clone(sent).(*vttv1.Envelope)
			err := engine.Apply(st, sent)
			if !c.folds {
				if err == nil {
					t.Fatal("the fold took it")
				}
				if len(st.Actors) != 0 {
					t.Errorf("a refused event left %d actors folded", len(st.Actors))
				}
				return
			}
			if err != nil {
				t.Fatalf("the fold refused it: %v", err)
			}
			got := st.Actors["a"]
			want := kept.GetActorAdded().GetActor()
			if got == nil || !proto.Equal(got, want) {
				t.Errorf("folded %v, want %v", got, want)
			}
		})
	}
}
