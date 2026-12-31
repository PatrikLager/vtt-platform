package rules_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

type qadrProp struct {
	key   string
	kind  string
	reads []string
	exprs []string
}

func qadrNum(key string) qadrProp { return qadrProp{key: key, kind: "number"} }

func qadrRes(key string) qadrProp { return qadrProp{key: key, kind: "resource"} }

// qadrDer declares a derived property; with no exprs it has one part that
// sums its reads.
func qadrDer(key string, reads []string, exprs ...string) qadrProp {
	if len(exprs) == 0 {
		terms := []string{"1"}
		for _, r := range reads {
			terms = append(terms, "@"+r)
		}
		exprs = []string{strings.Join(terms, " + ")}
	}
	return qadrProp{key: key, kind: "derived", reads: reads, exprs: exprs}
}

func qadrWrite(t *testing.T, props []qadrProp) string {
	t.Helper()
	list := make([]map[string]any, 0, len(props))
	for _, p := range props {
		m := map[string]any{
			"key":         p.key,
			"type":        p.kind,
			"name":        "Name of " + p.key,
			"description": "What " + p.key + " means.",
		}
		if p.kind == "derived" {
			parts := make([]map[string]string, 0, len(p.exprs))
			for i, e := range p.exprs {
				parts = append(parts, map[string]string{
					"name":       "part " + string(rune('a'+i)),
					"expression": e,
				})
			}
			m["parts"] = parts
		}
		list = append(list, m)
	}
	manifest := map[string]any{
		"id":             "qadr",
		"name":           "QADR",
		"format_version": "6",
		"version":        "1",
		"properties":     list,
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	dir := t.TempDir()
	write := func(name string, body []byte) {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	write("ruleset.json", data)
	write("guide.md", []byte("A guide.\n"))
	return dir
}

// qadrRefusal loads props and answers the refusal with the directory removed.
func qadrRefusal(t *testing.T, props []qadrProp) string {
	t.Helper()
	dir := qadrWrite(t, props)
	_, err := rules.Load(dir)
	if err == nil {
		t.Fatalf("Load: want a refusal, got none")
	}
	return strings.ReplaceAll(err.Error(), dir, "")
}

func qadrLoad(t *testing.T, props []qadrProp) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(qadrWrite(t, props))
	if err != nil {
		t.Fatalf("Load: want no refusal, got %v", err)
	}
	return rs
}

// qadrRingFault answers how msg fails to be the refusal of ring, or "".
func qadrRingFault(msg string, ring, outsiders []string) string {
	if !strings.Contains(msg, "ruleset.json") {
		return "does not name ruleset.json"
	}
	if !strings.Contains(msg, `field "properties"`) {
		return `does not hold field "properties"`
	}
	if strings.Contains(msg, "properties[") {
		return "holds an index after properties"
	}
	head := `property "` + ring[0] + `"`
	at := strings.Index(msg, head)
	if at < 0 {
		return "does not hold " + head
	}
	rest := msg[at+len(head):]
	last := -1
	for _, k := range ring {
		i := strings.Index(rest, `"`+k+`"`)
		if i < 0 {
			return `does not name "` + k + `" after ` + head
		}
		if i <= last {
			return `names "` + k + `" out of byte order`
		}
		last = i
	}
	for _, k := range outsiders {
		if strings.Contains(msg, k) {
			return "names " + k + ", which is no member"
		}
	}
	return ""
}

type qadrCut struct {
	key  string
	part int
	expr string
}

// qadrCheckRing pins the refusal of ring, and that props load once cut
// removes one read of the ring.
func qadrCheckRing(
	t *testing.T, props []qadrProp, ring, outsiders []string, cut qadrCut,
) string {
	t.Helper()
	if !slices.IsSorted(ring) {
		t.Fatalf("test fault: ring %q is not in byte order", ring)
	}
	msg := qadrRefusal(t, props)
	if fault := qadrRingFault(msg, ring, outsiders); fault != "" {
		t.Errorf("refusal %q %s", msg, fault)
	}
	control := make([]qadrProp, len(props))
	found := false
	for i, p := range props {
		control[i] = p
		if p.key == cut.key {
			control[i].exprs = slices.Clone(p.exprs)
			control[i].exprs[cut.part] = cut.expr
			found = true
		}
	}
	if !found {
		t.Fatalf("test fault: cut names no property %q", cut.key)
	}
	if _, err := rules.Load(qadrWrite(t, control)); err != nil {
		t.Errorf("control with one read removed: want a load, got %v", err)
	}
	return msg
}

// qadrCheckOrder pins each derived key once, after what it reads, the
// earliest-declared eligible key first.
func qadrCheckOrder(t *testing.T, props []qadrProp, got []string) {
	t.Helper()
	var declared []string
	reads := map[string][]string{}
	for _, p := range props {
		if p.kind == "derived" {
			declared = append(declared, p.key)
			reads[p.key] = p.reads
		}
	}
	if len(got) != len(declared) {
		t.Fatalf("DerivedOrder %q: want %d keys", got, len(declared))
	}
	placed := map[string]bool{}
	for i, k := range got {
		want := ""
		for _, d := range declared {
			if placed[d] {
				continue
			}
			ready := true
			for _, r := range reads[d] {
				ready = ready && placed[r]
			}
			if ready {
				want = d
				break
			}
		}
		if k != want {
			t.Fatalf("DerivedOrder %q: position %d want %q", got, i, want)
		}
		placed[k] = true
	}
}

func qadrWantOrder(t *testing.T, props []qadrProp, want []string) {
	t.Helper()
	got := qadrLoad(t, props).DerivedOrder
	if !slices.Equal(got, want) {
		t.Errorf("DerivedOrder = %q, want %q", got, want)
	}
	qadrCheckOrder(t, props, got)
}

// VTT-1171
func TestQADRAPropertyReadingItselfIsARingOfOne(t *testing.T) {
	props := []qadrProp{
		qadrNum("alfa"),
		qadrDer("uniform", []string{"uniform"}, "@alfa + @uniform"),
	}
	qadrCheckRing(t, props, []string{"uniform"}, []string{"alfa"},
		qadrCut{"uniform", 0, "@alfa + @alfa"})
}

// VTT-1171
func TestQADRARingOfTwoNamesBothKeys(t *testing.T) {
	props := []qadrProp{
		qadrNum("alfa"),
		qadrDer("whiskey", []string{"victor"}, "@victor + 1"),
		qadrDer("victor", []string{"whiskey"}, "@whiskey + @alfa"),
	}
	qadrCheckRing(t, props, []string{"victor", "whiskey"}, []string{"alfa"},
		qadrCut{"victor", 0, "@alfa"})
}

// VTT-1171
func TestQADRARingOfThreeNamesEveryKey(t *testing.T) {
	props := []qadrProp{
		qadrDer("victor", []string{"xray"}),
		qadrDer("xray", []string{"sierra"}),
		qadrDer("sierra", []string{"victor"}),
	}
	qadrCheckRing(t, props, []string{"sierra", "victor", "xray"}, nil,
		qadrCut{"xray", 0, "2"})
}

// VTT-1171
func TestQADRALongRingNamesEveryKey(t *testing.T) {
	props := []qadrProp{
		qadrDer("victor", []string{"whiskey"}),
		qadrDer("romeo", []string{"sierra"}),
		qadrDer("xray", []string{"romeo"}),
		qadrDer("uniform", []string{"victor"}),
		qadrDer("whiskey", []string{"xray"}),
		qadrDer("sierra", []string{"uniform"}),
	}
	ring := []string{"romeo", "sierra", "uniform", "victor", "whiskey", "xray"}
	qadrCheckRing(t, props, ring, nil, qadrCut{"whiskey", 0, "7"})
}

// VTT-1171
func TestQADRARingClosedThroughALaterPartIsRefused(t *testing.T) {
	props := []qadrProp{
		qadrNum("alfa"),
		qadrNum("bravo"),
		qadrDer("victor", []string{"whiskey"}, "@alfa", "@bravo", "@whiskey"),
		qadrDer("whiskey", []string{"victor"}, "@alfa * 2", "@victor"),
	}
	qadrCheckRing(t, props, []string{"victor", "whiskey"},
		[]string{"alfa", "bravo"}, qadrCut{"whiskey", 1, "@bravo"})
}

// VTT-1171
func TestQADRARingClosedThroughANestedReadIsRefused(t *testing.T) {
	props := []qadrProp{
		qadrNum("alfa"),
		qadrRes("tango"),
		qadrDer("uniform", []string{"victor"},
			"max(@alfa, floor(@victor) + 1)"),
		qadrDer("victor", []string{"whiskey"},
			"#tango + half(min(3, (@whiskey - 1) * 2)) / 2"),
		qadrDer("whiskey", []string{"uniform"},
			"^tango", "floor(max(1, 2, min(@alfa, (@uniform))))"),
	}
	qadrCheckRing(t, props, []string{"uniform", "victor", "whiskey"},
		[]string{"alfa", "tango"},
		qadrCut{"whiskey", 1, "floor(max(1, 2, min(@alfa, (@alfa))))"})
}

// VTT-1171
func TestQADRARingIsRefusedForItsLowestKeyDeclaredLast(t *testing.T) {
	props := []qadrProp{
		qadrDer("yankee", []string{"xray"}),
		qadrDer("xray", []string{"romeo"}),
		qadrDer("romeo", []string{"yankee"}),
	}
	qadrCheckRing(t, props, []string{"romeo", "xray", "yankee"}, nil,
		qadrCut{"yankee", 0, "0"})
}

// VTT-1171
func TestQADRARingsKeysAreNamedInByteOrder(t *testing.T) {
	props := []qadrProp{
		qadrDer("xray9", []string{"xray10"}),
		qadrDer("_xray", []string{"Xray"}),
		qadrDer("xray10", []string{"_xray"}),
		qadrDer("Xray", []string{"xray9"}),
	}
	qadrCheckRing(t, props, []string{"Xray", "_xray", "xray10", "xray9"}, nil,
		qadrCut{"_xray", 0, "4"})
}

// VTT-1171
func TestQADRAReaderOfARingDeclaredBeforeItIsNotNamed(t *testing.T) {
	props := []qadrProp{
		qadrDer("romeo", []string{"victor"}),
		qadrDer("victor", []string{"whiskey"}),
		qadrDer("whiskey", []string{"victor"}),
	}
	qadrCheckRing(t, props, []string{"victor", "whiskey"}, []string{"romeo"},
		qadrCut{"whiskey", 0, "1"})
}

// VTT-1171
func TestQADRAReaderOfARingDeclaredAfterItIsNotNamed(t *testing.T) {
	props := []qadrProp{
		qadrDer("victor", []string{"whiskey"}),
		qadrDer("whiskey", []string{"victor"}),
		qadrDer("romeo", []string{"whiskey"}),
		qadrDer("yankee", []string{"romeo"}),
	}
	qadrCheckRing(t, props, []string{"victor", "whiskey"},
		[]string{"romeo", "yankee"}, qadrCut{"victor", 0, "1"})
}

// A derived key the ring reads, which reads nothing back, is not named.
func TestQADRAKeyTheRingReadsIsNotNamed(t *testing.T) {
	props := []qadrProp{
		qadrDer("romeo", nil),
		qadrDer("victor", []string{"whiskey", "romeo"}),
		qadrDer("whiskey", []string{"victor"}),
	}
	qadrCheckRing(t, props, []string{"victor", "whiskey"}, []string{"romeo"},
		qadrCut{"whiskey", 0, "1"})
}

// VTT-1171
func TestQADRNumbersAndResourcesReadByARingAreNotNamed(t *testing.T) {
	props := []qadrProp{
		qadrDer("victor", []string{"whiskey"}, "@alfa + #tango + @whiskey"),
		qadrRes("tango"),
		qadrDer("whiskey", []string{"victor"}, "^tango - @bravo", "@victor"),
		qadrNum("alfa"),
		qadrNum("bravo"),
	}
	qadrCheckRing(t, props, []string{"victor", "whiskey"},
		[]string{"alfa", "bravo", "tango"}, qadrCut{"whiskey", 1, "@alfa"})
}

func qadrPermutations(keys []string) [][]string {
	if len(keys) <= 1 {
		return [][]string{slices.Clone(keys)}
	}
	var out [][]string
	for i := range keys {
		rest := slices.Delete(slices.Clone(keys), i, i+1)
		for _, p := range qadrPermutations(rest) {
			out = append(out, append([]string{keys[i]}, p...))
		}
	}
	return out
}

// VTT-1172
func TestQADREveryDeclaredOrderOfARingGivesTheSameText(t *testing.T) {
	next := map[string]string{
		"sierra": "xray", "xray": "uniform", "uniform": "whiskey",
		"whiskey": "sierra",
	}
	ring := []string{"sierra", "uniform", "whiskey", "xray"}
	first := ""
	for _, order := range qadrPermutations(ring) {
		props := []qadrProp{qadrNum("alfa")}
		for _, k := range order {
			props = append(props,
				qadrDer(k, []string{next[k]}, "@alfa", "@"+next[k]))
		}
		msg := qadrCheckRing(t, props, ring, []string{"alfa"},
			qadrCut{"uniform", 1, "@alfa"})
		if first == "" {
			first = msg
		}
		if msg != first {
			t.Errorf("order %q: refusal %q, want %q", order, msg, first)
		}
	}
}

// VTT-1172
func TestQADRARingWithAReaderGivesTheSameTextInEveryOrder(t *testing.T) {
	reads := map[string][]string{
		"victor": {"whiskey"}, "whiskey": {"victor"}, "romeo": {"victor"},
	}
	first := ""
	for _, order := range qadrPermutations(
		[]string{"romeo", "victor", "whiskey"}) {
		var props []qadrProp
		for _, k := range order {
			props = append(props, qadrDer(k, reads[k]))
		}
		msg := qadrCheckRing(t, props, []string{"victor", "whiskey"},
			[]string{"romeo"}, qadrCut{"victor", 0, "1"})
		if first == "" {
			first = msg
		}
		if msg != first {
			t.Errorf("order %q: refusal %q, want %q", order, msg, first)
		}
	}
}

// VTT-1172
func TestQADRARingIsRefusedInTheSameTextOnEveryLoad(t *testing.T) {
	dir := qadrWrite(t, []qadrProp{
		qadrDer("xray", []string{"sierra"}),
		qadrDer("victor", []string{"xray"}),
		qadrDer("sierra", []string{"victor"}),
		qadrDer("romeo", []string{"sierra"}),
	})
	first := ""
	for i := range 40 {
		_, err := rules.Load(dir)
		if err == nil {
			t.Fatalf("load %d: want a refusal, got none", i)
		}
		if first == "" {
			first = err.Error()
		}
		if err.Error() != first {
			t.Fatalf("load %d: refusal %q, want %q", i, err.Error(), first)
		}
	}
	fault := qadrRingFault(strings.ReplaceAll(first, dir, ""),
		[]string{"sierra", "victor", "xray"}, []string{"romeo"})
	if fault != "" {
		t.Errorf("refusal %q %s", first, fault)
	}
}

// VTT-1172
func TestQADROfTwoRingsOneIsRefusedTheSameOnEveryLoad(t *testing.T) {
	props := []qadrProp{
		qadrDer("xray", []string{"romeo"}),
		qadrDer("whiskey", []string{"sierra"}),
		qadrDer("romeo", []string{"xray"}),
		qadrDer("sierra", []string{"victor"}),
		qadrDer("victor", []string{"whiskey"}),
	}
	dir := qadrWrite(t, props)
	first := ""
	for i := range 60 {
		_, err := rules.Load(dir)
		if err == nil {
			t.Fatalf("load %d: want a refusal, got none", i)
		}
		if first == "" {
			first = err.Error()
		}
		if err.Error() != first {
			t.Fatalf("load %d: refusal %q, want %q", i, err.Error(), first)
		}
	}
	msg := strings.ReplaceAll(first, dir, "")
	one := qadrRingFault(msg, []string{"romeo", "xray"}, nil)
	other := qadrRingFault(msg, []string{"sierra", "victor", "whiskey"}, nil)
	if one != "" && other != "" {
		t.Errorf("refusal %q fits neither ring: %s; %s", msg, one, other)
	}
	for _, cut := range []qadrCut{{"xray", 0, "1"}, {"victor", 0, "1"}} {
		broken := slices.Clone(props)
		for i, p := range broken {
			if p.key == cut.key {
				broken[i].exprs = []string{cut.expr}
			}
		}
		if _, err := rules.Load(qadrWrite(t, broken)); err == nil {
			t.Errorf("with %q cut the other ring stands: want a refusal",
				cut.key)
		}
	}
	both := slices.Clone(props)
	both[0].exprs = []string{"1"}
	both[4].exprs = []string{"1"}
	if _, err := rules.Load(qadrWrite(t, both)); err != nil {
		t.Errorf("control with both rings cut: want a load, got %v", err)
	}
}

// Two rings sharing one key are refused, in the same text on every load.
func TestQADRTwoRingsSharingAKeyAreRefusedStably(t *testing.T) {
	props := []qadrProp{
		qadrDer("whiskey", []string{"victor"}),
		qadrDer("victor", []string{"whiskey", "uniform"}),
		qadrDer("uniform", []string{"victor"}),
	}
	dir := qadrWrite(t, props)
	first := ""
	for i := range 40 {
		_, err := rules.Load(dir)
		if err == nil {
			t.Fatalf("load %d: want a refusal, got none", i)
		}
		if first == "" {
			first = err.Error()
			t.Logf("refusal: %s", strings.ReplaceAll(first, dir, ""))
		}
		if err.Error() != first {
			t.Fatalf("load %d: refusal %q, want %q", i, err.Error(), first)
		}
	}
	props[1] = qadrDer("victor", nil)
	if _, err := rules.Load(qadrWrite(t, props)); err != nil {
		t.Errorf("control with the shared key's reads cut: got %v", err)
	}
}

// A part reading a key no property declares is refused for that key.
func TestQADRAPartReadingAnUndeclaredKeyIsRefusedForIt(t *testing.T) {
	props := []qadrProp{
		qadrNum("alfa"),
		qadrDer("uniform", nil, "@alfa + @zulu"),
	}
	msg := qadrRefusal(t, props)
	if !strings.Contains(msg, `"zulu"`) {
		t.Errorf("refusal %q does not name the undeclared key", msg)
	}
	if !strings.Contains(msg, "undeclared") {
		t.Errorf("refusal %q does not say the key is undeclared", msg)
	}
	ring := qadrRefusal(t, []qadrProp{
		qadrNum("alfa"),
		qadrDer("uniform", []string{"uniform"}, "@alfa + @uniform"),
	})
	if strings.ReplaceAll(msg, "zulu", "uniform") == ring {
		t.Errorf("refusal %q reads as the refusal of a ring", msg)
	}
	props[1] = qadrDer("uniform", nil, "@alfa + @alfa")
	if _, err := rules.Load(qadrWrite(t, props)); err != nil {
		t.Errorf("control with the key declared: want a load, got %v", err)
	}
}

// VTT-1211
func TestQADRAChainDeclaredInReverseIsKeptInReadOrder(t *testing.T) {
	qadrWantOrder(t, []qadrProp{
		qadrDer("sierra", []string{"xray"}),
		qadrDer("xray", []string{"romeo"}),
		qadrDer("romeo", nil),
	}, []string{"romeo", "xray", "sierra"})
}

// VTT-1211
func TestQADRAScrambledChainIsKeptInReadOrder(t *testing.T) {
	qadrWantOrder(t, []qadrProp{
		qadrDer("sierra", []string{"xray"}),
		qadrDer("uniform", []string{"whiskey"}),
		qadrDer("romeo", nil),
		qadrDer("whiskey", []string{"sierra"}),
		qadrDer("xray", []string{"romeo"}),
	}, []string{"romeo", "xray", "sierra", "whiskey", "uniform"})
}

// VTT-1211
func TestQADRADiamondKeepsItsMiddleKeysInDeclaredOrder(t *testing.T) {
	qadrWantOrder(t, []qadrProp{
		qadrDer("yankee", []string{"victor", "whiskey"}),
		qadrDer("whiskey", []string{"uniform"}),
		qadrDer("uniform", nil),
		qadrDer("victor", []string{"uniform"}),
	}, []string{"uniform", "whiskey", "victor", "yankee"})
}

// VTT-1211
func TestQADRANewlyEligibleEarlierKeyComesFirst(t *testing.T) {
	qadrWantOrder(t, []qadrProp{
		qadrDer("sierra", []string{"victor"}),
		qadrDer("romeo", nil),
		qadrDer("victor", nil),
		qadrDer("whiskey", nil),
	}, []string{"romeo", "victor", "sierra", "whiskey"})
}

// VTT-1211
func TestQADRAFanOutFollowsItsSourceInDeclaredOrder(t *testing.T) {
	qadrWantOrder(t, []qadrProp{
		qadrDer("xray", []string{"romeo"}),
		qadrDer("uniform", []string{"romeo"}),
		qadrDer("whiskey", []string{"romeo"}),
		qadrDer("sierra", []string{"romeo"}),
		qadrDer("romeo", nil),
	}, []string{"romeo", "xray", "uniform", "whiskey", "sierra"})
}

// VTT-1211
func TestQADRAFanInComesAfterAllItReads(t *testing.T) {
	qadrWantOrder(t, []qadrProp{
		qadrDer("uniform", []string{"xray", "victor", "sierra", "yankee"}),
		qadrDer("victor", nil),
		qadrDer("sierra", nil),
		qadrDer("yankee", nil),
		qadrDer("xray", nil),
	}, []string{"victor", "sierra", "yankee", "xray", "uniform"})
}

// VTT-1211
func TestQADRUnrelatedKeysAreKeptInDeclaredOrder(t *testing.T) {
	qadrWantOrder(t, []qadrProp{
		qadrNum("alfa"),
		qadrDer("whiskey", nil, "@alfa"),
		qadrDer("romeo", nil, "3"),
		qadrDer("yankee", nil, "@alfa * 2"),
		qadrDer("sierra", nil, "@alfa - 1"),
	}, []string{"whiskey", "romeo", "yankee", "sierra"})
}

// VTT-1211
func TestQADRNumbersAndResourcesPlayNoRoleInTheOrder(t *testing.T) {
	props := []qadrProp{
		qadrDer("whiskey", []string{"sierra"},
			"@bravo + #tango", "@sierra + ^tango"),
		qadrNum("bravo"),
		qadrDer("victor", nil, "@alfa + @bravo"),
		qadrRes("tango"),
		qadrDer("sierra", []string{"yankee"}, "#tango", "@yankee - @alfa"),
		qadrDer("yankee", nil, "^tango"),
		qadrNum("alfa"),
	}
	qadrWantOrder(t, props,
		[]string{"victor", "yankee", "sierra", "whiskey"})
}

// VTT-1211
func TestQADRAKeyReadSeveralTimesIsKeptOnce(t *testing.T) {
	qadrWantOrder(t, []qadrProp{
		qadrDer("xray", []string{"romeo", "victor"},
			"@romeo + @romeo", "max(@romeo, @victor)", "@victor * @romeo"),
		qadrDer("whiskey", []string{"romeo"}, "@romeo", "@romeo", "@romeo"),
		qadrDer("victor", []string{"romeo"}, "@romeo - @romeo"),
		qadrDer("romeo", nil, "5"),
	}, []string{"romeo", "whiskey", "victor", "xray"})
}

// A derived property may read one declared after it.
func TestQADRAPartReadsADerivedPropertyDeclaredAfterIt(t *testing.T) {
	rs := qadrLoad(t, []qadrProp{
		qadrDer("yankee", []string{"sierra"}),
		qadrDer("sierra", nil),
	})
	want := []string{"sierra", "yankee"}
	if !slices.Equal(rs.DerivedOrder, want) {
		t.Errorf("DerivedOrder = %q, want %q", rs.DerivedOrder, want)
	}
}

// VTT-1211
func TestQADRTheOrderIsEmptyWithNoDerivedProperty(t *testing.T) {
	rs := qadrLoad(t, []qadrProp{qadrNum("alfa"), qadrRes("tango")})
	if len(rs.DerivedOrder) != 0 {
		t.Errorf("DerivedOrder = %q, want none", rs.DerivedOrder)
	}
	rs = qadrLoad(t, nil)
	if len(rs.DerivedOrder) != 0 {
		t.Errorf("DerivedOrder = %q, want none", rs.DerivedOrder)
	}
}

// The kept order is the same on every load of one directory.
func TestQADRTheOrderIsTheSameOnEveryLoad(t *testing.T) {
	props := []qadrProp{
		qadrDer("yankee", []string{"victor", "whiskey"}),
		qadrDer("xray", nil),
		qadrDer("whiskey", []string{"uniform"}),
		qadrDer("sierra", nil),
		qadrDer("uniform", nil),
		qadrDer("victor", []string{"uniform"}),
		qadrDer("romeo", []string{"sierra", "xray"}),
	}
	want := []string{
		"xray", "sierra", "uniform", "whiskey", "victor", "yankee", "romeo",
	}
	dir := qadrWrite(t, props)
	for i := range 40 {
		rs, err := rules.Load(dir)
		if err != nil {
			t.Fatalf("load %d: %v", i, err)
		}
		if !slices.Equal(rs.DerivedOrder, want) {
			t.Fatalf("load %d: DerivedOrder = %q, want %q",
				i, rs.DerivedOrder, want)
		}
		qadrCheckOrder(t, props, rs.DerivedOrder)
	}
}

// The committed rulesets that declare no ring still load.
func TestQADRCommittedRulesetsStillLoad(t *testing.T) {
	dirs := []string{filepath.Join("testdata", "proving-grounds")}
	shipped, err := filepath.Glob(filepath.Join("..", "..", "rulesets", "*"))
	if err != nil || len(shipped) == 0 {
		t.Fatalf("no shipped ruleset found: %v", err)
	}
	for _, dir := range append(dirs, shipped...) {
		if _, err := os.Stat(filepath.Join(dir, "ruleset.json")); err != nil {
			continue
		}
		rs, err := rules.Load(dir)
		if err != nil {
			t.Errorf("Load(%s): %v", dir, err)
			continue
		}
		derived := 0
		for _, p := range rs.Properties {
			if p.Type == rules.PropertyDerived {
				derived++
			}
		}
		if len(rs.DerivedOrder) != derived {
			t.Errorf("Load(%s): DerivedOrder %q, want %d keys",
				dir, rs.DerivedOrder, derived)
		}
	}
}
