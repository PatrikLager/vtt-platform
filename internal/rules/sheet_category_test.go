package rules_test

import (
	"testing"

	vttv1 "github.com/PatrikLager/vtt-platform/contract/gen/go/vtt/v1"
	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// sheetWordRuleset declares golf and quebec, a number per value of golf, for
// a sheet, and kilo and romeo, a number per value of kilo, for form oscar.
func sheetWordRuleset(t *testing.T) *rules.Ruleset {
	t.Helper()
	rs, err := rules.Load(wordRuleset(t, []any{"kilo", "romeo"},
		golfProp(), kiloProp(), perProp("quebec", "golf"), perProp("romeo", "kilo")))
	if err != nil {
		t.Fatalf("rules.Load: %v", err)
	}
	return rs
}

func numbersBy(words ...string) *vttv1.PerValue {
	pv := &vttv1.PerValue{Numbers: map[string]int32{}}
	for i, w := range words {
		pv.Numbers[w] = int32(i)
	}
	return pv
}

type wordFaultCase struct {
	name       string
	categories map[string]string
	perValue   map[string]*vttv1.PerValue
	want       *rules.SheetFault
}

func runWordFaultCases(t *testing.T, cases []wordFaultCase) {
	t.Helper()
	rs := sheetWordRuleset(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := rs.SheetCategoryFault(c.categories, c.perValue)
			if c.want == nil {
				if got != nil {
					t.Fatalf("SheetCategoryFault = %+v, want nil", *got)
				}
				return
			}
			if got == nil || *got != *c.want {
				t.Fatalf("SheetCategoryFault = %+v, want %+v", got, *c.want)
			}
		})
	}
}

func categoryFault(key, reason string) *rules.SheetFault {
	return &rules.SheetFault{Field: "categories", Key: key, Reason: reason}
}

func perValueFault(key, reason string) *rules.SheetFault {
	return &rules.SheetFault{Field: "per_value", Key: key, Reason: reason}
}

const (
	listedKilo  = `holds property "kilo", which form "oscar" lists for its entries`
	listedRomeo = `holds property "romeo", which form "oscar" lists for its entries`
)

// VTT-1406
func TestSheetCategoryFaultHoldsACategoryToItsValues(t *testing.T) {
	whole := map[string]*vttv1.PerValue{"quebec": numbersBy("charlie", "alfa", "bravo")}
	runWordFaultCases(t, []wordFaultCase{
		{name: "a sheet holding neither fits"},
		{name: "a value of the category fits", categories: map[string]string{"golf": "bravo"}, perValue: whole},
		{name: "a key no property declares", categories: map[string]string{"golf": "alfa", "zulu": "alfa"},
			want: categoryFault("zulu", `references undeclared property "zulu"`)},
		{name: "a number's key", categories: map[string]string{"brawn": "alfa"},
			want: categoryFault("brawn", `gives number property "brawn" a category's value`)},
		{name: "a key a form lists, before its word is read", categories: map[string]string{"kilo": "alfa"},
			want: &rules.SheetFault{Field: "categories", Key: "kilo", Form: "oscar", Reason: listedKilo}},
		{name: "a word that is no value", categories: map[string]string{"golf": "lima"},
			want: categoryFault("golf", `gives category property "golf" the value "lima", which is none of its values`)},
		{name: "no word", categories: map[string]string{"golf": ""},
			want: categoryFault("golf", `gives category property "golf" the value "", which is none of its values`)},
		{name: "the first key in byte order", categories: map[string]string{"zulu": "x", "golf": "lima", "brawn": "x"},
			want: categoryFault("brawn", `gives number property "brawn" a category's value`)},
		{name: "a category before a number per value", categories: map[string]string{"golf": "lima"},
			perValue: map[string]*vttv1.PerValue{"alfa": numbersBy()},
			want:     categoryFault("golf", `gives category property "golf" the value "lima", which is none of its values`)},
	})
}

// VTT-1412
func TestSheetCategoryFaultHoldsANumberPerValueToItsCategory(t *testing.T) {
	per := func(key string, words ...string) map[string]*vttv1.PerValue {
		return map[string]*vttv1.PerValue{key: numbersBy(words...)}
	}
	runWordFaultCases(t, []wordFaultCase{
		{name: "a key no property declares", perValue: per("zulu", "alfa"),
			want: perValueFault("zulu", `references undeclared property "zulu"`)},
		{name: "a number that states no per", perValue: per("brawn", "alfa"),
			want: perValueFault("brawn", `holds number property "brawn" per value of a category, and it states none`)},
		{name: "a category's key", perValue: per("golf", "alfa"),
			want: perValueFault("golf", `holds category property "golf" per value of a category, and it states none`)},
		{name: "a key a form lists, before its words are read", perValue: per("romeo", "alfa"),
			want: &rules.SheetFault{Field: "per_value", Key: "romeo", Form: "oscar", Reason: listedRomeo}},
		{name: "a word that is no value", perValue: per("quebec", "charlie", "alfa", "bravo", "lima"),
			want: perValueFault("quebec", `gives property "quebec" a number for "lima", which is no value of category "golf"`)},
		{name: "a word that is no value, before a value left out", perValue: per("quebec", "lima"),
			want: perValueFault("quebec", `gives property "quebec" a number for "lima", which is no value of category "golf"`)},
		{name: "the first such word in byte order", perValue: per("quebec", "mike", "charlie", "lima"),
			want: perValueFault("quebec", `gives property "quebec" a number for "lima", which is no value of category "golf"`)},
		{name: "a value left out", perValue: per("quebec", "charlie", "alfa"),
			want: perValueFault("quebec", `gives property "quebec" no number for value "bravo" of category "golf"`)},
		{name: "the first value left out, in the category's order", perValue: per("quebec", "bravo"),
			want: perValueFault("quebec", `gives property "quebec" no number for value "charlie" of category "golf"`)},
		{name: "no numbers", perValue: map[string]*vttv1.PerValue{"quebec": nil},
			want: perValueFault("quebec", `gives property "quebec" no number for value "charlie" of category "golf"`)},
		{name: "the first key in byte order", perValue: map[string]*vttv1.PerValue{
			"zulu": numbersBy(), "quebec": numbersBy("charlie", "alfa", "bravo"), "brawn": numbersBy()},
			want: perValueFault("brawn", `holds number property "brawn" per value of a category, and it states none`)},
	})
}

// VTT-1412
func TestSheetKeyFaultRefusesANumberPerValueHeldAsOneNumber(t *testing.T) {
	rs := sheetWordRuleset(t)
	for name, c := range map[string]struct {
		attributes []string
		want       rules.SheetFault
	}{
		"one plain number": {[]string{"brawn", "quebec"}, rules.SheetFault{Field: "attributes", Key: "quebec",
			Reason: `holds property "quebec" as one number, and it is written per value of category "golf"`}},
		"after a key a form lists": {[]string{"quebec", "romeo"}, rules.SheetFault{Field: "attributes", Key: "romeo",
			Form: "oscar", Reason: listedRomeo}},
		"after an undeclared key": {[]string{"quebec", "zulu"}, rules.SheetFault{Field: "attributes", Key: "zulu",
			Reason: `references undeclared property "zulu"`}},
		"a category among the numbers": {[]string{"golf"}, rules.SheetFault{Field: "attributes", Key: "golf",
			Reason: `gives category property "golf" a number's value`}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := rs.SheetKeyFault(c.attributes, nil); got == nil || *got != c.want {
				t.Fatalf("SheetKeyFault = %+v, want %+v", got, c.want)
			}
		})
	}
	if got := rs.SheetKeyFault([]string{"brawn"}, []string{"pool_a"}); got != nil {
		t.Fatalf("SheetKeyFault = %+v, want nil for a sheet of plain numbers", *got)
	}
}
