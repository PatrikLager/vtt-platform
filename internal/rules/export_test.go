package rules

// EvalScoped evaluates e as a step's expression is evaluated, for the tests
// of package rules_test alone.
func EvalScoped(e *Expr, caster, target EvalContext, item map[string]int, roller Roller) (int, error) {
	r := &resolveState{rs: &Ruleset{}, item: &Entry{Values: item}, rng: roller}
	total, _, err := r.evalScoped(e, actorSheet{actor: "caster", ctx: caster},
		actorSheet{actor: "target", ctx: target})
	return total, err
}

// Readings answers each reading of e as written, in the order written, for
// the tests of package rules_test alone.
func Readings(e *Expr) []string {
	var out []string
	for _, n := range e.readings() {
		out = append(out, n.text)
	}
	return out
}

// ParseCategory is parseCategory, for the tests of package rules_test alone.
var ParseCategory = parseCategory

// WordReads answers each number read of e that holds a word, as written.
func WordReads(e *Expr) []string {
	var out []string
	for _, n := range e.nodes(nodeAttrRef) {
		if n.worded() {
			out = append(out, refDisplay(n))
		}
	}
	return out
}

// Lookups answers each lookup of e as its chart, its number and each key
// with the word or the category read given it, an expression as "(expr)".
func Lookups(e *Expr) []string {
	var out []string
	for _, n := range e.lookups() {
		shown := n.chart + "." + n.ident
		for _, key := range n.keys {
			given := "(expr)"
			if key.word != "" {
				given = key.word
			}
			if key.value != nil && key.value.kind == nodeCategoryRef {
				given = refDisplay(key.value)
			}
			shown += " " + key.name + "=" + given
		}
		out = append(out, shown)
	}
	return out
}
