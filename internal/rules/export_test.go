package rules

// EvalScoped evaluates e as a step's expression is evaluated, for the tests
// of package rules_test alone.
func EvalScoped(e *Expr, caster, target EvalContext, item map[string]int, roller Roller) (int, error) {
	r := &resolveState{item: item, rng: roller}
	total, _, err := r.evalScoped(e, reading{actor: "caster", ctx: caster},
		reading{actor: "target", ctx: target})
	return total, err
}
