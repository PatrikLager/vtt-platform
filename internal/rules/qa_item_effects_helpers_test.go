package rules_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/engine"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

type qfxObj = map[string]any

const (
	qfxUsed = "used"
)

func qfxProperty(key, kind string, more qfxObj) qfxObj {
	p := qfxObj{"key": key, "type": kind, "name": key, "description": "A value."}
	maps.Copy(p, more)
	return p
}

func qfxPlace(key string, forms []any, more qfxObj) qfxObj {
	p := qfxObj{
		"key": key, "name": key, "description": "A place.",
		"forms": forms, "others_may_choose": true,
	}
	maps.Copy(p, more)
	return p
}

// qfxItemManifest is the manifest every test of item effects starts from.
func qfxItemManifest() qfxObj {
	heavy := func(condition string, own string) qfxObj {
		return qfxObj{"thresholds": []any{qfxObj{
			"when":            "max(0, @sway - #" + own + ")",
			"apply_condition": condition, "remove_when_false": true,
		}}}
	}
	return qfxObj{
		"id": "qa-items", "name": "QA Items", "format_version": "7", "version": "1",
		"properties": []any{
			qfxProperty("vim", "number", nil),
			qfxProperty("mass", "number", nil),
			qfxProperty("girth", "number", nil),
			qfxProperty("sway", "derived", qfxObj{"parts": []any{
				qfxObj{"name": "Own", "expression": "@vim"},
				qfxObj{"name": "Laden", "expression": "sum(mike, mass)"},
			}}),
			qfxProperty("pep", "resource", heavy("tired", "pep")),
			qfxProperty("zest", "resource", heavy("slack", "zest")),
		},
		"forms": []any{
			qfxObj{
				"key": "golf", "name": "Golf", "description": "Runs out.",
				"properties": []any{"mass"},
				"tally":      qfxObj{"name": "Charge", "description": "What is left."},
			},
			qfxObj{
				"key": "hotel", "name": "Hotel", "description": "Lasts.",
				"properties": []any{"girth"},
			},
		},
		"places": []any{
			qfxPlace("mike", []any{"golf"}, qfxObj{"states": []any{"up", "down"}}),
			qfxPlace("echo", []any{"golf", "hotel"}, qfxObj{"copies": true}),
			qfxPlace("zulu", []any{"golf", "hotel"}, nil),
			qfxPlace("victor", []any{"golf"}, qfxObj{
				"states": []any{"up", "far"}, "copies": true,
			}),
			qfxPlace("oscar", []any{"golf"}, qfxObj{"states": []any{"on"}}),
			qfxPlace("kilo", []any{"hotel"}, qfxObj{"states": []any{"in", "out"}}),
			qfxObj{
				"key": "lima", "name": "lima", "description": "Abilities.",
				"abilities": true,
			},
		},
	}
}

// qfxItemAbility is an ability through a golf item in mike, running steps.
func qfxItemAbility(steps ...any) qfxObj {
	return qfxObj{
		"id": "tango", "name": "Tango", "usage": "at_will",
		"item":      qfxObj{"place": "mike", "form": "golf"},
		"targeting": qfxObj{"range": 9, "max_targets": 3},
		"procedure": steps,
	}
}

func qfxEntry(id, name, form, key string, value int) qfxObj {
	return qfxObj{
		"id": id, "name": name, "description": "An entry.", "form": form,
		"values": qfxObj{key: value},
	}
}

// qfxItemFiles is every file of the ruleset, by its path, around ability.
func qfxItemFiles(ability qfxObj) map[string]any {
	marker := func(id string) qfxObj {
		return qfxObj{"id": id, "name": id, "description": "A marker."}
	}
	return map[string]any{
		"ruleset.json":           qfxItemManifest(),
		"abilities/tango.json":   ability,
		"catalogue/whiskey.json": qfxEntry("whiskey", "Whiskey", "golf", "mass", 3),
		"catalogue/xray.json":    qfxEntry("xray", "Xray", "golf", "mass", 5),
		"catalogue/yankee.json":  qfxEntry("yankee", "Yankee", "hotel", "girth", 2),
		"conditions/tired.json":  marker("tired"),
		"conditions/slack.json":  marker("slack"),
	}
}

func qfxWriteRuleset(t *testing.T, files map[string]any) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "guide.md"), []byte("Guide.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		raw, err := json.MarshalIndent(body, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func qfxMustLoad(t *testing.T, files map[string]any) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(qfxWriteRuleset(t, files))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return rs
}

func qfxLoadSteps(t *testing.T, steps ...any) *rules.Ruleset {
	t.Helper()
	return qfxMustLoad(t, qfxItemFiles(qfxItemAbility(steps...)))
}

type qfxRefs = map[string]*vttv1.Reference

func qfxRef(entry, place, state string, tally int32) *vttv1.Reference {
	return &vttv1.Reference{EntryId: entry, Place: place, State: state, Tally: proto.Int32(tally)}
}

func qfxPlain(entry, place, state string) *vttv1.Reference {
	return &vttv1.Reference{EntryId: entry, Place: place, State: state}
}

func qfxFold(t *testing.T, st *engine.State, envs []*vttv1.Envelope) {
	t.Helper()
	for i, env := range envs {
		stamped := proto.Clone(env).(*vttv1.Envelope)
		stamped.Sequence = int64(i + 1)
		stamped.EventId = fmt.Sprintf("event-%d", i)
		if err := engine.Apply(st, stamped); err != nil {
			t.Fatalf("event %d of the batch does not fold: %v", i, err)
		}
	}
}

// qfxItemState seats alpha, bravo and carol with the given references each.
func qfxItemState(t *testing.T, sheets map[string]qfxRefs) *engine.State {
	t.Helper()
	st := engine.NewState()
	envs := []*vttv1.Envelope{{Payload: &vttv1.Envelope_SceneCreated{
		SceneCreated: &vttv1.SceneCreated{
			SceneId: "scene", Name: "Scene", GridWidth: 9, GridHeight: 9,
		},
	}}}
	for i, id := range []string{"alpha", "bravo", "carol"} {
		refs := sheets[id]
		if refs == nil {
			refs = qfxRefs{}
		}
		envs = append(envs, &vttv1.Envelope{Payload: &vttv1.Envelope_ActorAdded{
			ActorAdded: &vttv1.ActorAdded{Actor: &vttv1.Actor{
				ActorId: id, Name: id,
				Kind:       vttv1.ActorKind_ACTOR_KIND_PARTY_MEMBER,
				Attributes: map[string]int32{"vim": 1},
				Resources: map[string]*vttv1.Resource{
					"pep": {Current: 4, Max: 9}, "zest": {Current: 4, Max: 9},
				},
				References: refs,
			}},
		}}, &vttv1.Envelope{Payload: &vttv1.Envelope_TokenPlaced{
			TokenPlaced: &vttv1.TokenPlaced{
				TokenId: "token-" + id, SceneId: "scene", ActorId: id,
				Position: &vttv1.GridPosition{X: int32(i), Y: 0},
			},
		}})
	}
	qfxFold(t, st, envs)
	return st
}

func qfxDump(t *testing.T, st *engine.State) string {
	t.Helper()
	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func qfxTally(n *int32) string {
	if n == nil {
		return "-"
	}
	return fmt.Sprint(*n)
}

func qfxLine(t *testing.T, env *vttv1.Envelope) string {
	t.Helper()
	if env.GetAbilityUsed() != nil {
		return qfxUsed
	}
	if env.GetUseReplied() != nil {
		return "replied"
	}
	if env.GetUseAsked() != nil {
		return "asked"
	}
	if e := env.GetReferenceAdded(); e != nil {
		r := e.GetReference()
		return fmt.Sprintf("add %s/%s %s %s/%s %s", e.GetActorId(), e.GetReferenceId(),
			r.GetEntryId(), r.GetPlace(), r.GetState(), qfxTally(r.Tally))
	}
	if e := env.GetReferenceChanged(); e != nil {
		return fmt.Sprintf("change %s/%s %s/%s %s", e.GetActorId(), e.GetReferenceId(),
			e.GetPlace(), e.GetState(), qfxTally(e.Tally))
	}
	if e := env.GetReferenceRemoved(); e != nil {
		return fmt.Sprintf("remove %s/%s", e.GetActorId(), e.GetReferenceId())
	}
	if e := env.GetResourceChanged(); e != nil {
		return fmt.Sprintf("resource %s/%s %d", e.GetActorId(), e.GetResource(), e.GetNewValue())
	}
	if e := env.GetConditionApplied(); e != nil {
		return fmt.Sprintf("apply %s/%s", e.GetActorId(), e.GetConditionId())
	}
	if e := env.GetConditionRemoved(); e != nil {
		return fmt.Sprintf("lift %s/%s", e.GetActorId(), e.GetConditionId())
	}
	t.Fatalf("an event no use appends: %v", env)
	return ""
}

func qfxLines(t *testing.T, envs []*vttv1.Envelope) []string {
	t.Helper()
	lines := make([]string, 0, len(envs))
	for _, env := range envs {
		lines = append(lines, qfxLine(t, env))
	}
	return lines
}

// qfxTango aims at bravo when it is given nobody: a use names a target.
func qfxTango(targets ...string) *vttv1.UseAbility {
	if len(targets) == 0 {
		targets = []string{"bravo"}
	}
	return &vttv1.UseAbility{
		ActorId: "alpha", AbilityId: "tango", ReferenceId: "ref", TargetIds: targets,
	}
}

func qfxCheckSheets(t *testing.T, rs *rules.Ruleset, st *engine.State) {
	t.Helper()
	for id, actor := range st.Actors {
		if fault := rs.SheetReferenceFault(actor.GetReferences()); fault != nil {
			t.Errorf("the folded sheet of %s has a fault: %+v", id, fault)
		}
	}
}

// qfxUseItem resolves cmd, folds its batch and answers both, holding st unchanged.
func qfxUseItem(
	t *testing.T, rs *rules.Ruleset, st *engine.State, cmd *vttv1.UseAbility, rng rules.Roller,
) ([]*vttv1.Envelope, *engine.State) {
	t.Helper()
	before := qfxDump(t, st)
	envs, err := rules.Resolve(rs, st, cmd, rng)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	after := st.Snapshot()
	qfxFold(t, after, envs)
	qfxCheckSheets(t, rs, after)
	if got := qfxDump(t, st); got != before {
		t.Errorf("the state given changed:\n got %s\nwant %s", got, before)
	}
	return envs, after
}

func qfxWantLines(t *testing.T, envs []*vttv1.Envelope, want ...string) {
	t.Helper()
	if got := qfxLines(t, envs); !slices.Equal(got, want) {
		t.Errorf("the batch is\n  %q\nwant\n  %q", got, want)
	}
}

// qfxRefuse holds that a use answers no event, and want as its words.
func qfxRefuse(
	t *testing.T, rs *rules.Ruleset, st *engine.State, cmd *vttv1.UseAbility,
	rng rules.Roller, want string,
) {
	t.Helper()
	before := qfxDump(t, st)
	envs, err := rules.Resolve(rs, st, cmd, rng)
	if err == nil {
		t.Fatalf("the use went through as %q, want it refused", qfxLines(t, envs))
	}
	if len(envs) != 0 {
		t.Errorf("a refused use answers %q, want nothing", qfxLines(t, envs))
	}
	if want != "" && err.Error() != want {
		t.Errorf("refused as %q, want %q", err, want)
	}
	if got := qfxDump(t, st); got != before {
		t.Errorf("a refused use changed the state given")
	}
}

func qfxCompared(envs []*vttv1.Envelope) []int32 {
	var totals []int32
	for _, c := range envs[0].GetAbilityUsed().GetCompared() {
		totals = append(totals, c.GetTotal())
	}
	return totals
}

func qfxEffect(name string, more qfxObj) qfxObj {
	step := qfxObj{"effect": name}
	maps.Copy(step, more)
	return step
}

func qfxChange(more qfxObj) qfxObj {
	step := qfxEffect("change_item", more)
	step["item"] = qfxUsed
	return step
}

func qfxMove(to, place, state string) qfxObj {
	step := qfxEffect("move_item", qfxObj{"item": qfxUsed, "to": to, "place": place})
	if state != "" {
		step["state"] = state
	}
	return step
}

func qfxDrop() qfxObj { return qfxEffect("remove_item", qfxObj{"item": qfxUsed}) }

func qfxAdd(entry, place, state, tally, on string) qfxObj {
	step := qfxEffect("add_item", qfxObj{"entry": entry, "place": place, "on": on})
	if state != "" {
		step["state"] = state
	}
	if tally != "" {
		step["tally"] = tally
	}
	return step
}

func qfxLet(expr, as string) qfxObj { return qfxObj{"let": expr, "as": as} }

func qfxPep(on, by string) qfxObj {
	return qfxEffect("resource_change", qfxObj{"resource": "pep", "by": by, "on": on})
}

func qfxEach(steps ...any) qfxObj { return qfxObj{"each": "target", "steps": steps} }
