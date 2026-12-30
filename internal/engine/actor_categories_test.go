package engine_test

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
)

// VTT-1421
func TestAnActorsCategoriesAreBounded(t *testing.T) {
	long, longer, bound := strings.Repeat("k", 129), strings.Repeat("k", 200), strings.Repeat("k", 128)
	numbers := func(words ...string) *vttv1.PerValue {
		pv := &vttv1.PerValue{Numbers: map[string]int32{}}
		for _, w := range words {
			pv.Numbers[w] = 1
		}
		return pv
	}
	for _, c := range []struct {
		name  string
		actor *vttv1.Actor
		want  string
	}{
		{"a category's key", &vttv1.Actor{Categories: map[string]string{"golf": "alfa", long: "alfa"}},
			"engine: category name must be 1-128 bytes, got 129"},
		{"an empty category key", &vttv1.Actor{Categories: map[string]string{"golf": "alfa", "": "alfa"}},
			"engine: category name must be 1-128 bytes, got 0"},
		{"a category's word", &vttv1.Actor{Categories: map[string]string{"golf": "alfa", "kilo": long}},
			"engine: category value must be 1-128 bytes, got 129"},
		{"the longest word is named", &vttv1.Actor{Categories: map[string]string{"golf": long, "kilo": longer, "lima": "x"}},
			"engine: category value must be 1-128 bytes, got 200"},
		{"an empty word", &vttv1.Actor{Categories: map[string]string{"golf": "alfa", "kilo": ""}},
			"engine: category value must be 1-128 bytes, got 0"},
		{"a key before a word", &vttv1.Actor{Categories: map[string]string{long: ""}},
			"engine: category name must be 1-128 bytes, got 129"},
		{"a per-value key", &vttv1.Actor{PerValue: map[string]*vttv1.PerValue{"quebec": numbers("alfa"), long: numbers("alfa")}},
			"engine: per-value name must be 1-128 bytes, got 129"},
		{"an empty per-value key", &vttv1.Actor{PerValue: map[string]*vttv1.PerValue{"": numbers("alfa")}},
			"engine: per-value name must be 1-128 bytes, got 0"},
		{"a per-value word", &vttv1.Actor{PerValue: map[string]*vttv1.PerValue{"quebec": numbers("alfa"), "romeo": numbers("x", long)}},
			"engine: per-value word must be 1-128 bytes, got 129"},
		{"the longest per-value word is named", &vttv1.Actor{PerValue: map[string]*vttv1.PerValue{
			"quebec": numbers(long), "romeo": numbers(longer), "sierra": numbers("x")}},
			"engine: per-value word must be 1-128 bytes, got 200"},
		{"an empty per-value word", &vttv1.Actor{PerValue: map[string]*vttv1.PerValue{"quebec": numbers("alfa"), "romeo": numbers("x", "")}},
			"engine: per-value word must be 1-128 bytes, got 0"},
		{"a category before a number per value", &vttv1.Actor{Categories: map[string]string{"golf": ""},
			PerValue: map[string]*vttv1.PerValue{"": numbers()}},
			"engine: category value must be 1-128 bytes, got 0"},
		{"an attribute before a category", &vttv1.Actor{Attributes: map[string]int32{"": 1},
			Categories: map[string]string{"": "alfa"}},
			"engine: attribute name must be 1-128 bytes, got 0"},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.actor.ActorId = "a1"
			refusesUnchanged(t, seedScene(t), env(3, &vttv1.ActorAdded{Actor: c.actor}), c.want)
		})
	}
	t.Run("keys and words at the bound are held, apart from the event", func(t *testing.T) {
		st := seedScene(t)
		actor := &vttv1.Actor{ActorId: "a1", Categories: map[string]string{bound: bound},
			PerValue: map[string]*vttv1.PerValue{bound: numbers(bound), "quebec": nil, "romeo": numbers()}}
		want := proto.Clone(actor).(*vttv1.Actor)
		if err := engine.Apply(st, env(3, &vttv1.ActorAdded{Actor: actor})); err != nil {
			t.Fatalf("Apply: %v", err)
		}
		actor.Categories[bound], actor.PerValue[bound].Numbers[bound] = "changed", 9
		if got := st.Actors["a1"]; !proto.Equal(got, want) {
			t.Errorf("the actor held = %v, want %v", got, want)
		}
	})
}
