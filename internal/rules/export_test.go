package rules

// EvalScoped evaluates e as a step's expression is evaluated, for the tests
// of package rules_test alone.
func EvalScoped(e *Expr, caster, target EvalContext, item map[string]int, roller Roller) (int, error) {
	r := &resolveState{item: item, rng: roller}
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
