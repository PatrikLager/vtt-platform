package conformance_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
	"github.com/PatrikLager/vtt-platform/internal/rules/conformance"
)

type qaicObj = map[string]any

type qaicFiles map[string]string

func (f qaicFiles) put(rel string, v any) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		panic(err)
	}
	f[rel] = string(b)
}

func qaicTitle(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

func qaicNumber(key string) qaicObj {
	return qaicObj{"key": key, "type": "number", "name": qaicTitle(key),
		"description": "The fixture's " + key + "."}
}

func qaicManifest() qaicObj {
	return qaicObj{
		"id": "qaic", "name": "QA item conformance", "format_version": "3", "version": "1",
		"properties": []any{
			qaicNumber("def"), qaicNumber("sierra"), qaicNumber("quebec"), qaicNumber("romeo"),
			qaicObj{"key": "pool", "type": "resource", "name": "Pool",
				"description": "The fixture's pool.", "default_max_expr": "5"},
		},
		"forms": []any{
			qaicObj{"key": "zulu", "name": "Zulu", "description": "The fixture's zulu.",
				"properties": []string{"quebec", "romeo"}},
			qaicObj{"key": "yankee", "name": "Yankee", "description": "The fixture's yankee.",
				"properties": []string{"quebec", "romeo"}},
		},
		"places": []any{
			qaicObj{"key": "mike", "name": "Mike", "description": "The fixture's mike.",
				"forms": []string{"zulu", "yankee"}, "copies": true},
			qaicObj{"key": "kilo", "name": "Kilo", "description": "The fixture's kilo.",
				"forms": []string{"yankee"}, "states": []string{"lima"}},
			qaicObj{"key": "november", "name": "November",
				"description": "The fixture's november.", "abilities": true},
		},
	}
}

func (f qaicFiles) entry(id, form, extends string, values map[string]int) {
	e := qaicObj{"id": id, "name": qaicTitle(id), "description": "The fixture's " + id + ".",
		"form": form, "values": values}
	if extends != "" {
		e["extends"] = extends
	}
	f.put("catalogue/"+id+".json", e)
}

type qaicAbility struct {
	ID, Name, Place, Form, Roll, Vs, Hit, Miss, Always, RangeFrom string
}

func (f qaicFiles) ability(a qaicAbility) {
	delivery, strike := a.ID+"-delivery", a.ID+"-strike"
	reach := a.ID + "-reach"
	targeting := qaicObj{"id": reach, "provides": []string{delivery},
		"contributes": []any{qaicObj{"kind": "targeting", "range": 1, "max_targets": 1}}}
	bind := qaicObj{}
	if a.RangeFrom != "" {
		targeting["params"] = []any{qaicObj{"name": "reach", "kind": "int"}}
		targeting["contributes"] = []any{
			qaicObj{"kind": "targeting", "range": "{reach}", "max_targets": 1}}
		bind["reach"] = "@item." + a.RangeFrom
	}
	f.put("atoms/"+reach+".json", targeting)
	compose := []any{qaicObj{"atom": reach, "bind": bind}}
	if a.Roll != "" {
		id := a.ID + "-roll"
		f.put("atoms/"+id+".json", qaicObj{"id": id, "provides": []string{strike},
			"consumes": []string{delivery}, "contributes": []any{qaicObj{
				"kind": "resolution", "key": strike, "roll": a.Roll, "vs": a.Vs,
				"branches": []string{"hit", "miss"}}}})
		compose = append(compose, qaicObj{"atom": id, "bind": qaicObj{}})
	}
	for _, o := range []struct{ branch, delta string }{
		{"hit", a.Hit}, {"miss", a.Miss}, {"always", a.Always},
	} {
		if o.delta == "" {
			continue
		}
		id := a.ID + "-" + o.branch
		c := qaicObj{"kind": "outcome", "branch": o.branch, "key": nil, "effects": []any{
			qaicObj{"resource_change": qaicObj{"resource": "pool", "delta_expr": o.delta}}}}
		atom := qaicObj{"id": id, "contributes": []any{c}}
		if o.branch != "always" {
			c["key"] = strike
			atom["consumes"] = []string{strike}
		}
		f.put("atoms/"+id+".json", atom)
		compose = append(compose, qaicObj{"atom": id, "bind": qaicObj{}})
	}
	ab := qaicObj{"id": a.ID, "name": a.Name, "usage": "at_will", "compose": compose}
	if a.Place != "" {
		ab["item"] = qaicObj{"place": a.Place, "form": a.Form}
	}
	f.put("abilities/"+a.ID+".json", ab)
}

// Keep papa's ref-alpha and ref-bravo in byte order and naming delta and
// foxtrot, the first and the last of zulu's entries: the goldens lean on it.
const qaicPapa = `{"id": "papa", "x": 0, "y": 0, "attributes": {"sierra": 3}, "references": {
  "ref-alpha": {"entry_id": "delta", "place": "mike"},
  "ref-bravo": {"entry_id": "foxtrot", "place": "mike"},
  "ref-charlie": {"entry_id": "india", "place": "kilo", "state": "lima"},
  "ref-xray": {"entry_id": "golf", "place": "kilo", "state": "lima"}}}`

const qaicQuinn = `{"id": "quinn", "x": 0, "y": 0, "attributes": {"quebec": 4, "sierra": 4},
  "references": {"ref-alpha": {"entry_id": "delta", "place": "mike"}}}`

const qaicOscar = `{"id": "oscar", "x": 1, "y": 0, "attributes": {"def": 8},
  "resources": {"pool": {"current": 10, "max": 20}}}`

const qaicOneRoll = `[{"results": [10]}]`

func qaicGolden(name, abilityID, caster, referenceID, rolls, want string) string {
	ref := ""
	if referenceID != "" {
		ref = fmt.Sprintf(`"reference_id": %q,`, referenceID)
	}
	var c struct{ ID string }
	if err := json.Unmarshal([]byte(caster), &c); err != nil {
		panic(err)
	}
	return fmt.Sprintf(`{"name": %q, "ability_id": %q, "actors": [%s, %s],
  "actor_id": %q, %s "target_ids": ["oscar"], "rolls": %s, %s}`,
		name, abilityID, caster, qaicOscar, c.ID, ref, rolls, want)
}

type qaicChange struct{ roll, event string }

func qaicEvents(caster, abilityID, expr string, total int, summary string, vs int, changes ...qaicChange) string {
	rolls := []string{fmt.Sprintf(`{"expression": %q, "results": [10], "total": %d}`, expr, total)}
	var events []string
	for _, c := range changes {
		rolls, events = append(rolls, c.roll), append(events, c.event)
	}
	used := fmt.Sprintf(`{"type": "AbilityUsed", "actor_id": %q, "ability_id": %q,
  "target_ids": ["oscar"], "rolls": [%s], "outcome_summary": %q,
  "compared": [{"target_id": "oscar", "total": %d}]}`,
		caster, abilityID, strings.Join(rolls, ", "), summary, vs)
	return `"want_events": [` + strings.Join(append([]string{used}, events...), ", ") + `]`
}

func qaicPoolChanged(abilityID, hit string, delta, newValue int) qaicChange {
	return qaicChange{
		roll: fmt.Sprintf(`{"expression": %q, "results": [], "total": %d}`, hit, delta),
		event: fmt.Sprintf(`{"type": "ResourceChanged", "actor_id": "oscar", "resource": "pool",
  "delta": %d, "new_value": %d, "reason": "ability:%s:hit"}`, delta, newValue, abilityID)}
}

var qaicPoke = qaicAbility{ID: "poke", Name: "Poke",
	Roll: "1d20 + @caster.sierra", Vs: "@target.def", Hit: "1"}

var qaicJab = qaicAbility{ID: "jab", Name: "Jab", Place: "mike", Form: "zulu",
	Roll: "1d20 + @item.quebec", Vs: "@target.def + @item.romeo", Hit: "0 - @item.romeo"}

var qaicKick = qaicAbility{ID: "kick", Name: "Kick", Place: "kilo", Form: "yankee",
	Roll: "1d20 + @item.quebec", Vs: "@target.def", Hit: "0 - @item.romeo"}

var qaicPokeGolden = qaicGolden("poke-none", "poke", qaicPapa, "", qaicOneRoll,
	qaicEvents("papa", "poke", "1d20 + @caster.sierra", 13, "Poke on oscar: hit, rolled 13", 8,
		qaicPoolChanged("poke", "1", 1, 11)))

var qaicJabThroughFoxtrot = qaicEvents("papa", "jab", "1d20 + @item.quebec", 19,
	"Jab on oscar: hit, rolled 19", 15, qaicPoolChanged("jab", "0 - @item.romeo", -7, 3))

var qaicJabThroughDelta = qaicEvents("papa", "jab", "1d20 + @item.quebec", 12,
	"Jab on oscar: miss, rolled 12", 14)

var qaicKickGolden = qaicGolden("kick-charlie", "kick", qaicPapa, "ref-charlie", qaicOneRoll,
	qaicEvents("papa", "kick", "1d20 + @item.quebec", 13, "Kick on oscar: hit, rolled 13", 8,
		qaicPoolChanged("kick", "0 - @item.romeo", -5, 5)))

// Keep delta, echo and foxtrot zulu's entries in that byte order, foxtrot
// holding romeo through echo alone, and golf of yankee holding zeros.
func qaicBase() qaicFiles {
	f := qaicFiles{"guide.md": "# QA item conformance\n\nA fixture ruleset.\n"}
	f.put("ruleset.json", qaicManifest())
	f.entry("delta", "zulu", "", map[string]int{"quebec": 2, "romeo": 6})
	f.entry("echo", "zulu", "", map[string]int{"quebec": 4, "romeo": 7})
	f.entry("foxtrot", "zulu", "echo", map[string]int{"quebec": 9})
	f.entry("golf", "yankee", "", map[string]int{"quebec": 0, "romeo": 0})
	f.entry("india", "yankee", "", map[string]int{"quebec": 3, "romeo": 5})
	f.ability(qaicPoke)
	f.ability(qaicJab)
	f["goldens/poke.json"] = qaicPokeGolden
	f["goldens/jab.json"] = qaicGolden("jab-bravo", "jab", qaicPapa, "ref-bravo", qaicOneRoll,
		qaicJabThroughFoxtrot)
	return f
}

func (f qaicFiles) jab(a qaicAbility, golden string) {
	f.ability(a)
	f["goldens/jab.json"] = golden
}

func (f qaicFiles) kick(a qaicAbility, golden string) {
	f.ability(a)
	f["goldens/kick.json"] = golden
}

func qaicDir(t *testing.T, f qaicFiles) string {
	t.Helper()
	dir := t.TempDir()
	for rel, body := range f {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "goldens", "compiled"), 0o755); err != nil {
		t.Fatal(err)
	}
	for id, cp := range rs.Compiled {
		b, err := conformance.DumpCompiledPower(cp)
		if err != nil {
			t.Fatalf("DumpCompiledPower(%s): %v", id, err)
		}
		if err := os.WriteFile(filepath.Join(dir, "goldens", "compiled", id+".json"), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func qaicConforms(t *testing.T, f qaicFiles) {
	t.Helper()
	if err := conformance.Run(qaicDir(t, f)); err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}
}

func qaicFailsNaming(t *testing.T, f qaicFiles, names ...string) {
	t.Helper()
	err := conformance.Run(qaicDir(t, f))
	if err == nil {
		t.Fatalf("Run = nil, want an error naming %v", names)
	}
	for _, n := range names {
		if !regexp.MustCompile(`\b` + regexp.QuoteMeta(n) + `\b`).MatchString(err.Error()) {
			t.Errorf("Run = %v, want it to name %q", err, n)
		}
	}
}

// VTT-1096 VTT-1066 VTT-1097
func TestQAICItemAbilityConformsThroughEveryEntryOfItsForm(t *testing.T) {
	qaicConforms(t, qaicBase())
}

var qaicDividedJab = qaicAbility{ID: "jab", Name: "Jab", Place: "mike", Form: "zulu",
	Roll: "1d20 + 10 / @item.quebec", Vs: "@target.def + @item.romeo", Hit: "0 - @item.romeo"}

var qaicDividedJabGolden = qaicGolden("jab-alpha", "jab", qaicPapa, "ref-alpha", qaicOneRoll,
	qaicEvents("papa", "jab", "1d20 + 10 / @item.quebec", 15, "Jab on oscar: hit, rolled 15", 14,
		qaicPoolChanged("jab", "0 - @item.romeo", -6, 4)))

// VTT-1096
func TestQAICAnEntryOfAnotherFormIsNotResolvedThrough(t *testing.T) {
	f := qaicBase()
	f.jab(qaicDividedJab, qaicDividedJabGolden)
	qaicConforms(t, f)
}

// VTT-1096
func TestQAICADivisionByZeroInTheRollThroughTheLastEntryFails(t *testing.T) {
	f := qaicBase()
	f.jab(qaicDividedJab, qaicDividedJabGolden)
	f.entry("foxtrot", "zulu", "echo", map[string]int{"quebec": 0})
	qaicFailsNaming(t, f, "jab", "foxtrot")
}

// VTT-1096
func TestQAICADieOfZeroThroughTheLastEntryFails(t *testing.T) {
	f := qaicBase()
	jab := qaicJab
	jab.Roll = "10 + 1d(@item.romeo)"
	f.jab(jab, qaicGolden("jab-alpha", "jab", qaicPapa, "ref-alpha", `[{"results": [3]}]`,
		`"want_events": [{"type": "AbilityUsed", "actor_id": "papa", "ability_id": "jab",
  "target_ids": ["oscar"], "rolls": [{"expression": "10 + 1d(@item.romeo)",
  "results": [3], "total": 13}], "outcome_summary": "Jab on oscar: miss, rolled 13",
  "compared": [{"target_id": "oscar", "total": 14}]}]`))
	f.entry("foxtrot", "zulu", "echo", map[string]int{"quebec": 9, "romeo": 0})
	qaicFailsNaming(t, f, "jab", "foxtrot")
}

// VTT-1096 VTT-1089
func TestQAICAValueAnEntryHoldsThroughWhatItExtendsIsTheOneRead(t *testing.T) {
	f := qaicBase()
	jab := qaicJab
	jab.Roll = "1d20 + 10 / (@item.romeo - @item.quebec)"
	f.jab(jab, qaicGolden("jab-alpha", "jab", qaicPapa, "ref-alpha", qaicOneRoll,
		qaicEvents("papa", "jab", jab.Roll, 12, "Jab on oscar: miss, rolled 12", 14)))
	f.entry("foxtrot", "zulu", "echo", map[string]int{"quebec": 7})
	qaicFailsNaming(t, f, "jab", "foxtrot")
}

// VTT-1096
func TestQAICABadValueInTheVsFails(t *testing.T) {
	f := qaicBase()
	jab := qaicJab
	jab.Vs = "@target.def + 10 / @item.romeo"
	f.jab(jab, qaicGolden("jab-alpha", "jab", qaicPapa, "ref-alpha", qaicOneRoll,
		qaicEvents("papa", "jab", jab.Roll, 12, "Jab on oscar: hit, rolled 12", 9,
			qaicPoolChanged("jab", "0 - @item.romeo", -6, 4))))
	f.entry("foxtrot", "zulu", "echo", map[string]int{"quebec": 9, "romeo": 0})
	qaicFailsNaming(t, f, "jab", "foxtrot")
}

// VTT-1096
func TestQAICABadValueInAnEffectThatAlwaysRunsFails(t *testing.T) {
	f := qaicBase()
	jab := qaicJab
	jab.Always = "0 - 10 / @item.romeo"
	f.ability(jab)
	f.entry("foxtrot", "zulu", "echo", map[string]int{"quebec": 9, "romeo": 0})
	qaicFailsNaming(t, f, "jab", "foxtrot")
}

var qaicSureJab = qaicAbility{ID: "jab", Name: "Jab", Place: "mike", Form: "zulu",
	Roll: "1d20", Vs: "0"}

// VTT-1096
func TestQAICABadValueOnTheBranchEveryRollTakesFails(t *testing.T) {
	f := qaicBase()
	jab := qaicSureJab
	jab.Hit = "0 - 10 / @item.romeo"
	f.jab(jab, qaicGolden("jab-alpha", "jab", qaicPapa, "ref-alpha", qaicOneRoll,
		qaicEvents("papa", "jab", "1d20", 10, "Jab on oscar: hit, rolled 10", 0,
			qaicPoolChanged("jab", "0 - 10 / @item.romeo", -1, 9))))
	f.entry("foxtrot", "zulu", "echo", map[string]int{"quebec": 9, "romeo": 0})
	qaicFailsNaming(t, f, "jab", "foxtrot")
}

// VTT-1156
func TestQAICABadValueOnABranchNoRollTakesFails(t *testing.T) {
	f := qaicBase()
	jab := qaicSureJab
	jab.Hit, jab.Miss = "1", "0 - 10 / @item.romeo"
	f.jab(jab, qaicGolden("jab-alpha", "jab", qaicPapa, "ref-alpha", qaicOneRoll,
		qaicEvents("papa", "jab", "1d20", 10, "Jab on oscar: hit, rolled 10", 0,
			qaicPoolChanged("jab", "1", 1, 11))))
	f.entry("foxtrot", "zulu", "echo", map[string]int{"quebec": 9, "romeo": 0})
	qaicFailsNaming(t, f, "jab", "foxtrot")
}

// VTT-1096
func TestQAICASecondItemAbilityIsResolvedThroughEachEntry(t *testing.T) {
	f := qaicBase()
	f.ability(qaicAbility{ID: "lunge", Name: "Lunge", Place: "mike", Form: "zulu",
		Roll: "1d20 + 10 / (9 - @item.quebec)", Vs: "@target.def"})
	f["goldens/lunge.json"] = qaicGolden("lunge-alpha", "lunge", qaicPapa, "ref-alpha",
		qaicOneRoll, qaicEvents("papa", "lunge", "1d20 + 10 / (9 - @item.quebec)", 11,
			"Lunge on oscar: hit, rolled 11", 8))
	qaicFailsNaming(t, f, "lunge", "foxtrot")
}

// VTT-1096 VTT-1097
func TestQAICAnItemInAPlaceNotTheFirstHoldingItsFormConforms(t *testing.T) {
	f := qaicBase()
	f.kick(qaicKick, qaicKickGolden)
	qaicConforms(t, f)
}

// VTT-1096
func TestQAICAnItemInAPlaceNotTheFirstHoldingItsFormFailsNamingTheEntry(t *testing.T) {
	f := qaicBase()
	kick := qaicKick
	kick.Vs = "@target.def + 10 / @item.romeo"
	f.kick(kick, qaicGolden("kick-xray", "kick", qaicPapa, "ref-xray", qaicOneRoll,
		qaicEvents("papa", "kick", "1d20 + @item.quebec", 10, "Kick on oscar: miss, rolled 10", 13)))
	f.entry("golf", "yankee", "", map[string]int{"quebec": 0, "romeo": 2})
	f.entry("india", "yankee", "", map[string]int{"quebec": 3, "romeo": 0})
	qaicFailsNaming(t, f, "kick", "india")
}

var qaicVault = qaicAbility{ID: "vault", Name: "Vault", Place: "mike", Form: "zulu",
	RangeFrom: "romeo", Roll: "1d20 + @item.quebec", Vs: "@target.def"}

// VTT-1096 VTT-1097
func TestQAICAnItemAbilityWhoseReachIsItsItemsConforms(t *testing.T) {
	f := qaicBase()
	f.ability(qaicVault)
	f["goldens/vault.json"] = qaicGolden("vault-alpha", "vault", qaicPapa, "ref-alpha",
		qaicOneRoll, qaicEvents("papa", "vault", "1d20 + @item.quebec", 12,
			"Vault on oscar: hit, rolled 12", 8))
	qaicConforms(t, f)
}

func qaicBadJab(f qaicFiles) {
	f.jab(qaicDividedJab, qaicDividedJabGolden)
	f.entry("foxtrot", "zulu", "echo", map[string]int{"quebec": 0})
}

func (f qaicFiles) casterReader(id, key string) {
	roll := "1d20 + @caster." + key
	f.ability(qaicAbility{ID: id, Name: qaicTitle(id), Roll: roll, Vs: "@target.def"})
	f["goldens/"+id+".json"] = qaicGolden(id+"-quinn", id, qaicQuinn, "", qaicOneRoll,
		qaicEvents("quinn", id, roll, 14, qaicTitle(id)+" on oscar: hit, rolled 14", 8))
}

// VTT-1066
func TestQAICAFormKeyReadFromAnActorBeforeAFailingItemAbilityIsNamed(t *testing.T) {
	f := qaicBase()
	qaicBadJab(f)
	f.casterReader("alfa", "quebec")
	qaicFailsNaming(t, f, "alfa")
}

// VTT-1096 VTT-1066
func TestQAICAFailingItemAbilityBeforeAFormKeyReadFromAnActorIsNamed(t *testing.T) {
	f := qaicBase()
	qaicBadJab(f)
	f.casterReader("whiskey", "quebec")
	qaicFailsNaming(t, f, "jab", "foxtrot")
}

// VTT-1066
func TestQAICAnItemAbilityReadingAFormKeyFromItsCasterFails(t *testing.T) {
	f := qaicBase()
	jab := qaicJab
	jab.Roll = "1d20 + @caster.quebec + @item.quebec"
	f.jab(jab, qaicGolden("jab-quinn", "jab", qaicQuinn, "ref-alpha", qaicOneRoll,
		qaicEvents("quinn", "jab", jab.Roll, 16, "Jab on oscar: hit, rolled 16", 14,
			qaicPoolChanged("jab", "0 - @item.romeo", -6, 4))))
	qaicFailsNaming(t, f, "jab")
}

// VTT-1097
func TestQAICAGoldenResolvesThroughTheReferenceItNames(t *testing.T) {
	f := qaicBase()
	f["goldens/jab-alpha.json"] = qaicGolden("jab-alpha", "jab", qaicPapa, "ref-alpha",
		qaicOneRoll, qaicJabThroughDelta)
	qaicConforms(t, f)
}

// VTT-1097
func TestQAICAGoldenExpectingAnotherReferencesOutcomeFails(t *testing.T) {
	f := qaicBase()
	f["goldens/jab.json"] = qaicGolden("jab-bravo", "jab", qaicPapa, "ref-alpha", qaicOneRoll,
		qaicJabThroughFoxtrot)
	if err := conformance.Run(qaicDir(t, f)); err == nil {
		t.Fatal("Run = nil, want the golden through ref-alpha to fail on foxtrot's outcome")
	}
}

// VTT-1097
func TestQAICAGoldenWithAStatedReferenceResolvesThroughIt(t *testing.T) {
	f := qaicBase()
	f.kick(qaicKick, qaicKickGolden)
	qaicConforms(t, f)
	f["goldens/kick.json"] = qaicGolden("kick-charlie", "kick", qaicPapa, "ref-xray",
		qaicOneRoll, qaicEvents("papa", "kick", "1d20 + @item.quebec", 13,
			"Kick on oscar: hit, rolled 13", 8, qaicPoolChanged("kick", "0 - @item.romeo", -5, 5)))
	if err := conformance.Run(qaicDir(t, f)); err == nil {
		t.Fatal("Run = nil, want the golden through ref-xray to fail on india's outcome")
	}
}

// VTT-1097 VTT-1090
func TestQAICAGoldensReferenceReachesTheUseOfAnAbilityWithNoItem(t *testing.T) {
	f := qaicBase()
	f["goldens/poke-alpha.json"] = qaicGolden("poke-alpha", "poke", qaicPapa, "ref-alpha",
		qaicOneRoll, `"want_error": "actor \"papa\" uses ability \"poke\" through reference \"ref-alpha\", and the ability draws no item"`)
	qaicConforms(t, f)
	f = qaicBase()
	f["goldens/poke.json"] = qaicGolden("poke-alpha", "poke", qaicPapa, "ref-alpha",
		qaicOneRoll, qaicEvents("papa", "poke", "1d20 + @caster.sierra", 13,
			"Poke on oscar: hit, rolled 13", 8, qaicPoolChanged("poke", "1", 1, 11)))
	if err := conformance.Run(qaicDir(t, f)); err == nil {
		t.Fatal("Run = nil, want a use of poke through ref-alpha refused")
	}
}

// VTT-1097 VTT-1090
func TestQAICAGoldenOfAnItemAbilityNamingNoReferenceIsRefused(t *testing.T) {
	f := qaicBase()
	f["goldens/jab-none.json"] = qaicGolden("jab-none", "jab", qaicPapa, "", qaicOneRoll,
		`"want_error": "actor \"papa\" uses ability \"jab\" naming no reference, and the ability draws an item of form \"zulu\" from place \"mike\""`)
	qaicConforms(t, f)
	f = qaicBase()
	f["goldens/jab.json"] = qaicGolden("jab-none", "jab", qaicPapa, "", qaicOneRoll,
		qaicJabThroughFoxtrot)
	if err := conformance.Run(qaicDir(t, f)); err == nil {
		t.Fatal("Run = nil, want a use of jab naming no reference refused")
	}
}

// VTT-1097 VTT-1090
func TestQAICAGoldenNamingAReferenceTheSheetDoesNotHoldIsRefused(t *testing.T) {
	f := qaicBase()
	f["goldens/jab-tango.json"] = qaicGolden("jab-tango", "jab", qaicPapa, "ref-tango",
		qaicOneRoll, `"want_error": "actor \"papa\" uses ability \"jab\" through reference \"ref-tango\", which the actor's sheet does not hold"`)
	qaicConforms(t, f)
}

func TestQAICTheCompiledDumpNamesTheItem(t *testing.T) {
	dir := qaicDir(t, qaicBase())
	rs, err := rules.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := conformance.DumpCompiledPower(rs.Compiled["jab"])
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{`"mike"`, `"zulu"`} {
		if !bytes.Contains(b, []byte(s)) {
			t.Errorf("jab's dump %s does not name %s", b, s)
		}
	}
	if err := conformance.Run(dir); err != nil {
		t.Fatalf("Run = %v, want nil before the compiled golden is changed", err)
	}
	moved := bytes.ReplaceAll(b, []byte(`"zulu"`), []byte(`"yankee"`))
	if err := os.WriteFile(filepath.Join(dir, "goldens", "compiled", "jab.json"), moved, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := conformance.Run(dir); err == nil {
		t.Fatal("Run = nil, want a compiled golden naming another form refused")
	}
}
