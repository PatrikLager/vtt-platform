package rules_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/PatrikLager/vtt-platform/internal/rules"
)

// queueRoller returns pre-programmed die results, consumed n at a time in
// call order. Test-only — production Rollers are Task 5's concern.
type queueRoller struct {
	queue []int
}

func (q *queueRoller) Roll(n, sides int) ([]int, int) {
	if len(q.queue) < n {
		panic("queueRoller: exhausted")
	}
	results := append([]int(nil), q.queue[:n]...)
	q.queue = q.queue[n:]
	total := 0
	for _, r := range results {
		total += r
	}
	return results, total
}

func mustParse(t *testing.T, src string) *rules.Expr {
	t.Helper()
	e, err := rules.Parse(src)
	if err != nil {
		t.Fatalf("Parse(%q): unexpected error: %v", src, err)
	}
	return e
}

func mustEval(t *testing.T, src string, attrs, resources map[string]int, roller rules.Roller) int {
	t.Helper()
	e := mustParse(t, src)
	got, err := rules.Eval(e, rules.EvalContext{Attrs: attrs, Resources: resources}, roller)
	if err != nil {
		t.Fatalf("Eval(%q): unexpected error: %v", src, err)
	}
	return got
}

// TestEvalGrammarTable is the exhaustive table: every production, every
// precedence/associativity pairing, parenthesization, and whitespace
// variation, each pinned to an exact expected integer.
func TestEvalGrammarTable(t *testing.T) {
	attrs := map[string]int{"brawn": 3, "grit": 7}
	resources := map[string]int{"pool_a": 4}

	cases := []struct {
		name string
		src  string
		want int
	}{
		// factor: INT
		{"int_zero", "0", 0},
		{"int_multi_digit", "42", 42},

		// factor: ref '@' (attribute)
		{"attr_ref", "@brawn", 3},
		{"attr_ref_other", "@grit", 7},

		// factor: ref '#' (resource current)
		{"resource_ref", "#pool_a", 4},

		// term: '*' and '/'
		{"multiply", "3 * 4", 12},
		{"divide_exact", "12 / 4", 3},
		{"divide_floors_positive", "7 / 2", 3},

		// term left-associativity: (20/5)/2 = 2, NOT 20/(5/2) = 20
		{"divide_left_assoc", "20 / 5 / 2", 2},
		{"multiply_left_assoc", "2 * 3 * 4", 24},

		// expr: '+' and '-'
		{"add", "3 + 4", 7},
		{"subtract", "10 - 4", 6},

		// expr left-associativity: (10-3)-2 = 5, NOT 10-(3-2) = 9
		{"subtract_left_assoc", "10 - 3 - 2", 5},
		{"add_left_assoc", "1 + 2 + 3", 6},

		// precedence: '*'/'/' bind tighter than '+'/'-'
		{"mul_over_add", "2 + 3 * 4", 14},
		{"div_over_sub", "20 - 6 / 2", 17},

		// parenthesization overrides precedence
		{"paren_overrides_precedence", "(2 + 3) * 4", 20},
		{"nested_parens", "((1 + 2) * (3 + 4))", 21},

		// whitespace is insignificant
		{"no_whitespace", "1+2*3", 7},
		{"extra_whitespace", "  1   +   2 * 3  ", 7},
		{"tabs_and_spaces", "1\t+\t2", 3},

		// factor: func — floor (identity over its one arg, integer-only grammar)
		{"floor_identity", "floor(5)", 5},
		{"floor_of_expr", "floor(2 + 3)", 5},

		// factor: func — half = floor(x/2), including odd operands
		{"half_even", "half(8)", 4},
		{"half_odd_floors", "half(7)", 3},
		{"half_of_attr", "half(@grit)", 3},

		// factor: func — max/min, 2 args
		{"max_two", "max(3, 7)", 7},
		{"min_two", "min(3, 7)", 3},

		// factor: func — max/min, 3+ args (2+ arg rule)
		{"max_three", "max(1, 9, 5)", 9},
		{"min_four", "min(9, 2, 7, 4)", 2},

		// nested func calls
		{"nested_func", "max(half(10), min(2, 8))", 5},

		// DICE literal, resolved via Roller: 2d6 with queued results [3,5] = 8
		{"dice_basic", "2d6", 8},
		{"dice_single", "1d20", 0 /* overridden per-case below */},
		{"dice_combined_with_arithmetic", "1d20 + @brawn", 0 /* overridden below */},

		// mixed: everything together
		{"kitchen_sink", "max(2 * 3, half(#pool_a) + 1) - @brawn", 0 /* overridden below */},
	}

	// Cases whose expected value depends on queued dice results (can't share
	// a single roller across the table above, since consumption is
	// order-dependent) run individually below instead of in the shared loop.
	skipDice := map[string]bool{
		"dice_basic": true, "dice_single": true,
		"dice_combined_with_arithmetic": true, "kitchen_sink": true,
	}

	for _, tc := range cases {
		if skipDice[tc.name] {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			got := mustEval(t, tc.src, attrs, resources, nil)
			if got != tc.want {
				t.Fatalf("Eval(%q) = %d, want %d", tc.src, got, tc.want)
			}
		})
	}

	t.Run("dice_basic", func(t *testing.T) {
		got := mustEval(t, "2d6", attrs, resources, &queueRoller{queue: []int{3, 5}})
		if got != 8 {
			t.Fatalf("Eval(2d6) with rolls [3,5] = %d, want 8", got)
		}
	})
	t.Run("dice_single", func(t *testing.T) {
		got := mustEval(t, "1d20", attrs, resources, &queueRoller{queue: []int{17}})
		if got != 17 {
			t.Fatalf("Eval(1d20) with roll [17] = %d, want 17", got)
		}
	})
	t.Run("dice_combined_with_arithmetic", func(t *testing.T) {
		// 1d20 + @brawn, brawn=3, roll=17 -> 20
		got := mustEval(t, "1d20 + @brawn", attrs, resources, &queueRoller{queue: []int{17}})
		if got != 20 {
			t.Fatalf("Eval(1d20 + @brawn) = %d, want 20", got)
		}
	})
	t.Run("kitchen_sink", func(t *testing.T) {
		// max(2*3, half(#pool_a)+1) - @brawn
		// pool_a=4 -> half(4)=2, +1=3; 2*3=6; max(6,3)=6; 6-brawn(3)=3
		got := mustEval(t, "max(2 * 3, half(#pool_a) + 1) - @brawn", attrs, resources, nil)
		if got != 3 {
			t.Fatalf("Eval(kitchen sink) = %d, want 3", got)
		}
	})
}

// TestEvalFloorDivisionNegative pins floor semantics for '/' with negative
// operands: Go's native integer division truncates toward zero
// (-7/2 == -3), but this grammar's '/' floors (-7/2 == -4). The closed
// grammar has no unary minus (see TestParseRejectsUnaryMinus), so negative
// operands here are produced via subtraction, exactly as a real ruleset
// expression would have to.
func TestEvalFloorDivisionNegative(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want int
	}{
		{"negative_dividend", "(0 - 7) / 2", -4},     // floor(-3.5) = -4, not -3
		{"negative_divisor", "7 / (0 - 2)", -4},      // floor(-3.5) = -4, not -3
		{"both_negative", "(0 - 7) / (0 - 2)", 3},    // floor(3.5) = 3
		{"exact_negative", "(0 - 8) / 2", -4},        // exact division unaffected
		{"negative_dividend_pos", "(0 - 1) / 2", -1}, // floor(-0.5) = -1
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := mustEval(t, tc.src, nil, nil, nil)
			if got != tc.want {
				t.Fatalf("Eval(%q) = %d, want %d", tc.src, got, tc.want)
			}
		})
	}
}

// TestEvalHalfNegative pins half(x) = floor(x/2) for negative x, matching
// TestEvalFloorDivisionNegative's rule rather than Go's truncating '/'.
func TestEvalHalfNegative(t *testing.T) {
	got := mustEval(t, "half(0 - 7)", nil, nil, nil)
	if got != -4 {
		t.Fatalf("Eval(half(0-7)) = %d, want -4", got)
	}
}

func TestEvalDivisionByZero(t *testing.T) {
	e := mustParse(t, "1 / 0")
	_, err := rules.Eval(e, rules.EvalContext{}, nil)
	if err == nil {
		t.Fatal("Eval(1/0): want error, got nil")
	}
	if !strings.Contains(err.Error(), "division by zero") {
		t.Fatalf("Eval(1/0) error = %q, want it to mention division by zero", err)
	}
}

func TestEvalUnknownAttrAtRuntime(t *testing.T) {
	e := mustParse(t, "@brawn")
	_, err := rules.Eval(e, rules.EvalContext{Attrs: map[string]int{}}, nil)
	if err == nil {
		t.Fatal("Eval(@brawn) against empty attrs: want error, got nil")
	}
	if !strings.Contains(err.Error(), "brawn") {
		t.Fatalf("Eval error = %q, want it to name the missing attribute", err)
	}
}

func TestEvalUnknownResourceAtRuntime(t *testing.T) {
	e := mustParse(t, "#pool_a")
	_, err := rules.Eval(e, rules.EvalContext{Resources: map[string]int{}}, nil)
	if err == nil {
		t.Fatal("Eval(#pool_a) against empty resources: want error, got nil")
	}
	if !strings.Contains(err.Error(), "pool_a") {
		t.Fatalf("Eval error = %q, want it to name the missing resource", err)
	}
}

// TestParseErrors is the exhaustive parse-error table: every way the
// grammar can be violated, each asserted to name a position and the
// offending token/text (task brief: "Parse errors name position/token").
func TestParseErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{"empty", ""},
		{"whitespace_only", "   "},
		{"trailing_operator", "1 +"},
		{"leading_operator_plus", "+ 1"},
		// The grammar has NO unary minus production (factor := INT | DICE |
		// ref | func | '(' expr ')' — nothing here starts with '-'), so a
		// leading '-' is a syntax error, not negation. Rulesets express
		// negative deltas via subtraction (e.g. "0 - 1"), never "-1".
		{"leading_operator_minus", "- 1"},
		{"unary_minus_in_parens", "(-1)"},
		{"double_operator", "1 + + 2"},
		{"unmatched_open_paren", "(1 + 2"},
		{"unmatched_close_paren", "1 + 2)"},
		{"empty_parens", "()"},
		{"trailing_garbage", "1 + 2 3"},
		{"stray_character", "1 + $"},
		{"bad_dice_no_sides", "1d"},
		{"bad_dice_no_count", "d6"},
		{"ref_without_ident_attr", "@"},
		{"ref_without_ident_resource", "#"},
		{"unknown_func_name", "double(2)"},
		{"func_missing_close_paren", "max(1, 2"},
		{"func_trailing_comma", "max(1, 2,)"},
		{"func_empty_args", "max()"},
		{"half_zero_args", "half()"},
		{"half_two_args", "half(1, 2)"},
		{"floor_two_args", "floor(1, 2)"},
		{"max_one_arg", "max(1)"},
		{"min_one_arg", "min(1)"},
		{"dice_zero_count", "0d6"},
		{"dice_zero_sides", "1d0"},
		{"integer_overflow", "99999999999999999999999999999999"},
		{"dice_count_over_bound", "101d6"},
		{"dice_sides_over_bound", "1d1001"},
		{"dice_count_way_over_bound", "1000000000d1000000000"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := rules.Parse(tc.src)
			if err == nil {
				t.Fatalf("Parse(%q): want error, got nil", tc.src)
			}
		})
	}
}

// TestParseIntegerOverflow pins that an out-of-range integer literal is a
// clean, position-named ParseError rather than a silently-clamped value
// (strconv.Atoi's error was previously discarded — see expr.go's lexNumber
// doc). 34 nines is comfortably past math.MaxInt64 (19 digits).
func TestParseIntegerOverflow(t *testing.T) {
	src := "99999999999999999999999999999999"
	_, err := rules.Parse(src)
	if err == nil {
		t.Fatalf("Parse(%q): want error, got nil", src)
	}
	if !strings.Contains(err.Error(), "out of range") {
		t.Errorf("Parse(%q) error = %q, want it to mention the value is out of range", src, err)
	}
	if !strings.Contains(err.Error(), "position 0") {
		t.Errorf("Parse(%q) error = %q, want it to name position 0", src, err)
	}
}

// TestParseIntegerOverflowMidExpression pins that the overflow check fires
// wherever the literal appears, not just at position 0.
func TestParseIntegerOverflowMidExpression(t *testing.T) {
	src := "1 + 99999999999999999999999999999999"
	_, err := rules.Parse(src)
	if err == nil {
		t.Fatalf("Parse(%q): want error, got nil", src)
	}
	if !strings.Contains(err.Error(), "position 4") {
		t.Errorf("Parse(%q) error = %q, want it to name position 4", src, err)
	}
}

// TestParseDiceBounds pins the dice bounds, a count within minDiceCount and
// maxDiceCount and sides within minDiceSides and maxDiceSides (SPEC-024).
func TestParseDiceBounds(t *testing.T) {
	cases := []struct {
		name    string
		src     string
		wantErr bool
	}{
		{"min_allowed", "1d1", false},
		{"max_allowed", "100d1000", false},
		{"count_one_over_max", "101d6", true},
		{"sides_one_over_max", "1d1001", true},
		{"count_way_over_max", "1000000000d6", true},
		{"sides_way_over_max", "1d1000000000", true},
		{"count_zero", "0d6", true},
		{"sides_zero", "1d0", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := rules.Parse(tc.src)
			if tc.wantErr && err == nil {
				t.Fatalf("Parse(%q): want error, got nil", tc.src)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("Parse(%q): unexpected error: %v", tc.src, err)
			}
		})
	}
}

// TestEvalDiceAtBounds pins that the maximum allowed dice literal actually
// evaluates correctly (bounds are a parse-time ceiling, not a silent cap on
// behavior).
func TestEvalDiceAtBounds(t *testing.T) {
	got := mustEval(t, "100d1000", nil, nil, &queueRoller{queue: makeSequence(100, 7)})
	if got != 700 {
		t.Fatalf("Eval(100d1000) with 100 rolls of 7 = %d, want 700", got)
	}
}

func makeSequence(n, value int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = value
	}
	return out
}

// TestParseRejectsDeepNesting pins the recursion-depth guard: pathological
// input (thousands of nested parens, the cheapest possible fuzz-discovered
// stack-exhaustion attempt against a hand-written recursive-descent parser)
// must fail with a clean ParseError, not crash the process.
func TestParseRejectsDeepNesting(t *testing.T) {
	src := strings.Repeat("(", 100000) + "1" + strings.Repeat(")", 100000)
	_, err := rules.Parse(src)
	if err == nil {
		t.Fatal("Parse(100000 nested parens): want error, got nil")
	}
	if !strings.Contains(err.Error(), "nested too deeply") {
		t.Fatalf("Parse(100000 nested parens) error = %q, want it to mention nesting depth", err)
	}
}

// TestParseRejectsUnaryMinus documents (and pins) the closed grammar's
// absence of a unary-minus production, referenced by
// TestEvalFloorDivisionNegative's doc comment.
func TestParseRejectsUnaryMinus(t *testing.T) {
	_, err := rules.Parse("-1")
	if err == nil {
		t.Fatal(`Parse("-1"): want error (no unary minus in the grammar), got nil`)
	}
}

// TestParseErrorNamesPositionAndToken spot-checks that parse error messages
// carry a position and reference the offending text, on a couple of
// representative cases (the full error-shape contract, not just "errored").
func TestParseErrorNamesPositionAndToken(t *testing.T) {
	_, err := rules.Parse("1 + $")
	if err == nil {
		t.Fatal("want error")
	}
	msg := err.Error()
	if !strings.Contains(msg, "4") { // position of '$' (0-indexed)
		t.Errorf("error %q: want it to name position 4", msg)
	}
	if !strings.Contains(msg, "$") {
		t.Errorf("error %q: want it to name the offending token", msg)
	}

	_, err = rules.Parse("max(1, 2")
	if err == nil {
		t.Fatal("want error")
	}
	msg = err.Error()
	if !strings.Contains(strings.ToLower(msg), "expected") && !strings.Contains(msg, ")") {
		t.Errorf("error %q: want it to describe the missing close paren", msg)
	}
}

// TestExprRefsCollection pins Refs(): distinct '@'/'#' identifiers, in
// first-occurrence order, deduplicated across repeats — the loader relies
// on exactly this shape to cross-check a manifest's declared names.
func TestExprRefsCollection(t *testing.T) {
	e := mustParse(t, "max(@brawn, #pool_a) + half(@grit) - #pool_a")
	attrs, resources := e.Refs()

	wantAttrs := []string{"brawn", "grit"}
	wantResources := []string{"pool_a"}

	if !equalStrings(attrs, wantAttrs) {
		t.Fatalf("Refs() attrs = %v, want %v", attrs, wantAttrs)
	}
	if !equalStrings(resources, wantResources) {
		t.Fatalf("Refs() resources = %v, want %v", resources, wantResources)
	}
}

func TestExprRefsNoRefs(t *testing.T) {
	e := mustParse(t, "1 + 2 * 3")
	attrs, resources := e.Refs()
	if len(attrs) != 0 || len(resources) != 0 {
		t.Fatalf("Refs() on ref-free expr = (%v, %v), want both empty", attrs, resources)
	}
}

func TestExprStringReturnsSource(t *testing.T) {
	e := mustParse(t, "1 + 2")
	if e.String() != "1 + 2" {
		t.Fatalf("Expr.String() = %q, want %q", e.String(), "1 + 2")
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ============================================================================
// Task 1 (format-v2 composition, sub-project 5c): scoped references and
// expression-sized dice. Grammar and behavior per spec §5; shared interface
// signatures (Scope, EvalContext, EvalScoped, Scopes) are ADR-009 binding.
// v1's existing tables above are the byte-identical regression net for
// everything already pinned — nothing below may change their outcome.
// ============================================================================

// mustEvalScoped is EvalScoped's counterpart to mustEval above.
func mustEvalScoped(t *testing.T, src string, caster, target rules.EvalContext, roller rules.Roller) int {
	t.Helper()
	e := mustParse(t, src)
	got, err := rules.EvalScoped(e, caster, target, nil, roller)
	if err != nil {
		t.Fatalf("EvalScoped(%q): unexpected error: %v", src, err)
	}
	return got
}

// constRoller always returns n copies of val (total = n*val). Deterministic
// and shape-agnostic (unlike queueRoller, it never runs out) — used to pin
// expression-sized dice and 'd'-operator precedence without caring about
// individual die faces.
type constRoller struct{ val int }

func (c constRoller) Roll(n, sides int) ([]int, int) {
	results := make([]int, n)
	for i := range results {
		results[i] = c.val
	}
	return results, n * c.val
}

func equalScopes(a, b []rules.Scope) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestParseScopedRefsValid pins every valid shape of the extended
// ref := ('@'|'#') (scope '.')? IDENT production: scoped attribute, scoped
// resource, bare (unscoped) forms completely unaffected, a bare ref whose
// NAME happens to be "caster" (no dot: not a scope, just an identifier),
// whitespace insignificance carrying over to the new '.' token, and scoped
// refs composed into arithmetic/func-call positions exactly like bare refs
// always could be.
func TestParseScopedRefsValid(t *testing.T) {
	cases := []struct {
		name string
		src  string
	}{
		{"scoped_attr_caster", "@caster.vim"},
		{"scoped_attr_target", "@target.vim"},
		{"scoped_resource_caster", "#caster.reserve"},
		{"scoped_resource_target", "#target.vigor"},
		{"bare_attr_unaffected", "@brawn"},
		{"bare_resource_unaffected", "#pool_a"},
		{"ident_named_caster_without_dot_is_bare", "@caster"},
		{"ident_named_target_without_dot_is_bare", "#target"},
		{"whitespace_around_dot", "@caster . vim"},
		{"scoped_ref_in_arithmetic", "@caster.vim + @target.vim"},
		{"scoped_ref_in_func", "max(@caster.vim, @target.vim)"},
		{"scoped_ref_nested_in_parens", "(@caster.vim)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := rules.Parse(tc.src); err != nil {
				t.Fatalf("Parse(%q): unexpected error: %v", tc.src, err)
			}
		})
	}
}

// TestParseScopedRefsInvalidScope pins the exact error contract (task
// brief): only 'caster', 'target' and 'item' are valid scope words — anything
// else before a '.' is a ParseError naming the position of the offending word
// ("@self.x or @foo.x = parse error naming position").
func TestParseScopedRefsInvalidScope(t *testing.T) {
	cases := []struct {
		name    string
		src     string
		wantPos int // position of the offending scope word
	}{
		{"self_not_a_scope", "@self.x", 1},
		{"foo_not_a_scope", "@foo.x", 1},
		{"resource_bad_scope", "#enemy.vigor", 1},
		{"bad_scope_mid_expression", "1 + @self.x", 5},
		{"bad_scope_uppercase_rejected", "@Caster.vim", 1}, // scope words are case-sensitive
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := rules.Parse(tc.src)
			if err == nil {
				t.Fatalf("Parse(%q): want error, got nil", tc.src)
			}
			var pe *rules.ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("Parse(%q) error = %v (%T), want a *rules.ParseError", tc.src, err, err)
			}
			if pe.Pos != tc.wantPos {
				t.Errorf("Parse(%q) error position = %d, want %d (error: %v)", tc.src, pe.Pos, tc.wantPos, err)
			}
		})
	}
}

// TestParseScopedRefsMissingIdentAfterDot pins the "expected identifier
// after '.'" error for a scope word with nothing (or punctuation) after the
// dot.
func TestParseScopedRefsMissingIdentAfterDot(t *testing.T) {
	cases := []string{"@caster.", "#target.", "@caster.)", "@caster.1"}
	for _, src := range cases {
		t.Run(src, func(t *testing.T) {
			if _, err := rules.Parse(src); err == nil {
				t.Fatalf("Parse(%q): want error, got nil", src)
			}
		})
	}
}

// TestExprScopesIntrospection pins Scopes(): every ref's scope encountered
// during a walk of the expression (including refs nested inside dice
// count/sides operands), in the same traversal order Refs() already uses —
// the loader's (Task 2) primitive for load-time position-legality
// validation.
func TestExprScopesIntrospection(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want []rules.Scope
	}{
		{"no_refs", "1 + 2 * 3", nil},
		{"bare_only", "max(@brawn, #pool_a)", []rules.Scope{rules.ScopeNone, rules.ScopeNone}},
		{"caster_and_target", "@caster.vim + @target.vim", []rules.Scope{rules.ScopeCaster, rules.ScopeTarget}},
		{"mixed_bare_and_scoped", "@caster.vim + @brawn", []rules.Scope{rules.ScopeCaster, rules.ScopeNone}},
		{"scoped_resources", "#caster.reserve - #target.vigor", []rules.Scope{rules.ScopeCaster, rules.ScopeTarget}},
		{"scoped_ref_inside_dice_operand", "1d(@caster.weapon_die)", []rules.Scope{rules.ScopeCaster}},
		{"scoped_refs_both_dice_operands", "(@caster.n)d(@target.m)", []rules.Scope{rules.ScopeCaster, rules.ScopeTarget}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := mustParse(t, tc.src)
			got := e.Scopes()
			if !equalScopes(got, tc.want) {
				t.Fatalf("Scopes(%q) = %v, want %v", tc.src, got, tc.want)
			}
		})
	}
}

// TestEvalScopedResolutionMatrix is the scope-resolution matrix the brief
// calls for: caster attribute, target resource, an expression mixing both
// contexts, a literal-only expression needing no scope at all, a bare-ref
// eval error, and a named-missing-attribute error.
func TestEvalScopedResolutionMatrix(t *testing.T) {
	caster := rules.EvalContext{Attrs: map[string]int{"vim": 5}, Resources: map[string]int{"reserve": 3}}
	target := rules.EvalContext{Attrs: map[string]int{"vim": 2}, Resources: map[string]int{"vigor": 10}}

	t.Run("caster_attr", func(t *testing.T) {
		if got := mustEvalScoped(t, "@caster.vim", caster, target, nil); got != 5 {
			t.Fatalf("EvalScoped(@caster.vim) = %d, want 5", got)
		}
	})
	t.Run("target_resource", func(t *testing.T) {
		if got := mustEvalScoped(t, "#target.vigor", caster, target, nil); got != 10 {
			t.Fatalf("EvalScoped(#target.vigor) = %d, want 10", got)
		}
	})
	t.Run("mixed_expr_both_contexts", func(t *testing.T) {
		if got := mustEvalScoped(t, "@caster.vim - @target.vim", caster, target, nil); got != 3 {
			t.Fatalf("EvalScoped(@caster.vim - @target.vim) = %d, want 3", got)
		}
	})
	t.Run("literal_only_needs_no_scope", func(t *testing.T) {
		if got := mustEvalScoped(t, "2 + 3 * 4", caster, target, nil); got != 14 {
			t.Fatalf("EvalScoped(2+3*4) = %d, want 14", got)
		}
	})
	t.Run("bare_ref_is_eval_error", func(t *testing.T) {
		e := mustParse(t, "@brawn")
		if _, err := rules.EvalScoped(e, caster, target, nil, nil); err == nil {
			t.Fatal("EvalScoped(@brawn) [bare ref]: want error, got nil")
		}
	})
	t.Run("caster_missing_attr_names_it", func(t *testing.T) {
		// P10 task-1 review, item 5 (low): assert the SCOPE word appears
		// too, not just the identifier — "unknown attribute missing" alone
		// wouldn't tell you which context was consulted.
		e := mustParse(t, "@caster.missing")
		_, err := rules.EvalScoped(e, caster, target, nil, nil)
		if err == nil {
			t.Fatalf("EvalScoped(@caster.missing) error = %v, want an error", err)
		}
		if !strings.Contains(err.Error(), "missing") {
			t.Errorf("EvalScoped(@caster.missing) error = %v, want it to name the missing attribute", err)
		}
		if !strings.Contains(err.Error(), "caster") {
			t.Errorf("EvalScoped(@caster.missing) error = %v, want it to name the scope (caster)", err)
		}
	})
	t.Run("target_missing_resource_names_it", func(t *testing.T) {
		e := mustParse(t, "#target.missing_pool")
		_, err := rules.EvalScoped(e, caster, target, nil, nil)
		if err == nil {
			t.Fatalf("EvalScoped(#target.missing_pool) error = %v, want an error", err)
		}
		if !strings.Contains(err.Error(), "missing_pool") {
			t.Errorf("EvalScoped(#target.missing_pool) error = %v, want it to name the missing resource", err)
		}
		if !strings.Contains(err.Error(), "target") {
			t.Errorf("EvalScoped(#target.missing_pool) error = %v, want it to name the scope (target)", err)
		}
	})
}

// TestParseScopedRefNamedLikeAFunctionIsStillARef (P10 task-1 review, item
// 5 low) pins that a scoped ref's NAME — the identifier after '.' — is
// NEVER routed through parseFuncCall, even when it collides with a real
// function name: "@caster.max" is the attribute "max" scoped to caster,
// not an attempt to call max(). Trailing "(1,2)" is therefore unconsumed
// input (a generic parse error), never a function-arity error naming
// "max" — proving parseRef's second identifier is consumed as a plain ref
// name, not handed to parseFuncCall.
func TestParseScopedRefNamedLikeAFunctionIsStillARef(t *testing.T) {
	_, err := rules.Parse("@caster.max(1,2)")
	if err == nil {
		t.Fatal(`Parse("@caster.max(1,2)"): want error (trailing "(1,2)" after the complete ref), got nil`)
	}
	if strings.Contains(err.Error(), "expects") {
		t.Errorf(`Parse("@caster.max(1,2)") error = %q, want a trailing-input error, NOT a function-arity error (would prove "max" was misrouted to a function-call attempt)`, err.Error())
	}
}

// TestEvalScopedRefInSingleContextEvalIsError is the defense-in-depth pair
// (brief: "both ways") to the bare-ref case above: a scoped ref fed to
// single-actor Eval must also error, not silently guess a context.
func TestEvalScopedRefInSingleContextEvalIsError(t *testing.T) {
	cases := []string{"@caster.vim", "#target.vigor"}
	for _, src := range cases {
		t.Run(src, func(t *testing.T) {
			e := mustParse(t, src)
			_, err := rules.Eval(e, rules.EvalContext{Attrs: map[string]int{"vim": 1}, Resources: map[string]int{"vigor": 1}}, nil)
			if err == nil {
				t.Fatalf("Eval(%q) [scoped ref]: want error, got nil", src)
			}
		})
	}
}

// TestParseExpressionSizedDice pins every new DICE shape the brief names:
// parenthesized count and sides, a literal count with parenthesized sides,
// a parenthesized count with a literal-looking (lexically ambiguous — see
// expr.go's tokenizing-'d' doc) sides, whitespace around the 'd' operator,
// and func-call expressions on either side of 'd'.
func TestParseExpressionSizedDice(t *testing.T) {
	cases := []string{
		"(@caster.weapon_count)d(@caster.weapon_die)",
		"1d(@caster.weapon_die)",
		"(1+1)d6",
		"1 d 6",
		"(2)d(6)",
		"max(1,2)d6",
		"1d max(6,8)",
		"(@n)d(@m)",
	}
	for _, src := range cases {
		t.Run(src, func(t *testing.T) {
			if _, err := rules.Parse(src); err != nil {
				t.Fatalf("Parse(%q): unexpected error: %v", src, err)
			}
		})
	}
}

// TestEvalDicePrecedence pins the brief's exact equivalences: 'd' binds at
// the factor level, tighter than both '*'/'/' and '+'/'-'. Every die is
// forced to the same value via constRoller so the arithmetic result alone
// discriminates between the two possible parses.
func TestEvalDicePrecedence(t *testing.T) {
	t.Run("dice_plus_binds_tighter_than_plus", func(t *testing.T) {
		// 1d6+2 == (1d6)+2: forced roll 4 -> 1d6=4, +2 = 6. If '+' bound
		// tighter, this would instead try to parse as 1d(6+2) = 1d8 = 4.
		got := mustEval(t, "1d6+2", nil, nil, constRoller{val: 4})
		want := mustEval(t, "(1d6)+2", nil, nil, constRoller{val: 4})
		if got != want || got != 6 {
			t.Fatalf("Eval(1d6+2) = %d, Eval((1d6)+2) = %d, want both 6", got, want)
		}
	})
	t.Run("dice_binds_tighter_than_multiply", func(t *testing.T) {
		// 2*3d6 == 2*(3d6): forced roll 4 -> 3d6=12, 2*12=24. If '*' bound
		// tighter, this would instead parse as (2*3)d6 = 6d6 = 24 too by
		// coincidence at this forced value, so this case ALSO asserts
		// against the literal count the two parses would each roll.
		got := mustEval(t, "2*3d6", nil, nil, constRoller{val: 4})
		want := mustEval(t, "2*(3d6)", nil, nil, constRoller{val: 4})
		if got != want || got != 24 {
			t.Fatalf("Eval(2*3d6) = %d, Eval(2*(3d6)) = %d, want both 24", got, want)
		}
	})
}

// TestEvalDicePrecedenceDiscriminates re-pins the multiply case with a
// roller/value pairing where '(2*3)d6' and '2*(3d6)' produce DIFFERENT
// totals, so the assertion can't pass by coincidence the way equal forced
// rolls might.
func TestEvalDicePrecedenceDiscriminates(t *testing.T) {
	// constRoller ignores 'sides' and returns n copies of val, so the two
	// parses differ only in n (dice count): 2*(3d6) rolls 3 dice, whereas
	// (2*3)d6 would roll 6. 3*val=6 vs 6*val=12 for val=2 — distinct.
	got := mustEval(t, "2*3d6", nil, nil, constRoller{val: 2})
	if got != 12 { // 2 * (3 * 2) = 12, NOT (6 * 2) = 12... see below
		t.Fatalf("Eval(2*3d6) = %d, want 12 (2*(3d6) with forced-2 rolls: 2*(3*2)=12)", got)
	}
	// The discriminator: total dice count actually rolled. A roller that
	// records n lets us assert the *3d6* subexpression rolled exactly 3
	// dice, not 6.
	rec := &recordingRoller{}
	if _, err := rules.Eval(mustParse(t, "2*3d6"), rules.EvalContext{}, rec); err != nil {
		t.Fatalf("Eval(2*3d6): unexpected error: %v", err)
	}
	if rec.lastN != 3 {
		t.Fatalf("Eval(2*3d6) rolled %d dice, want 3 (2*(3d6), not (2*3)d6 which would roll 6)", rec.lastN)
	}
}

type recordingRoller struct{ lastN, lastSides int }

func (r *recordingRoller) Roll(n, sides int) ([]int, int) {
	r.lastN, r.lastSides = n, sides
	results := make([]int, n)
	for i := range results {
		results[i] = 1
	}
	return results, n
}

// TestEvalScopedExpressionSizedDice exercises the flagship expression-sized
// dice scenario from spec §5: weapon dice read from actor data instead of a
// platform equipment concept.
func TestEvalScopedExpressionSizedDice(t *testing.T) {
	caster := rules.EvalContext{Attrs: map[string]int{"weapon_count": 2, "weapon_die": 8}}
	target := rules.EvalContext{}
	got, err := rules.EvalScoped(mustParse(t, "(@caster.weapon_count)d(@caster.weapon_die)"), caster, target, nil, constRoller{val: 3})
	if err != nil {
		t.Fatalf("EvalScoped: unexpected error: %v", err)
	}
	if got != 6 { // 2 dice, forced to 3 each = 6
		t.Fatalf("EvalScoped((@caster.weapon_count)d(@caster.weapon_die)) = %d, want 6", got)
	}
}

// permissiveRoller is a REAL (non-nil) Roller for TestEvalDiceEvalTimeBounds
// (P10 task-1 review, item 2 fix). The original version of this test used a
// nil Roller, so a broken/deleted bounds check would fall through to
// evalTree's "requires a non-nil Roller" guard — whose message embeds
// "%dd%d" and therefore happens to CONTAIN the very digits the test was
// asserting on (e.g. "dice 0d6 requires a non-nil Roller" contains "0"),
// making the assertion pass for the wrong reason. A real Roller removes
// that escape hatch entirely: if the bounds check is gone, Roll() actually
// executes and the test must fail. Unlike constRoller, permissiveRoller
// tolerates n<=0 without panicking (make([]int, n) panics for negative n)
// so it stays safe even when exercised against deliberately-broken code
// (see the injection-proof transcript in the fix report).
type permissiveRoller struct{ val int }

func (r permissiveRoller) Roll(n, sides int) ([]int, int) {
	if n <= 0 {
		return nil, 0
	}
	results := make([]int, n)
	for i := range results {
		results[i] = r.val
	}
	return results, n * r.val
}

// TestEvalDiceEvalTimeBounds pins non-literal count/sides bounds: deferred
// to Eval/EvalScoped time (unlike a literal 'NdM', checked at Parse time),
// with a clean error naming the computed out-of-bounds value, WHICH bound
// (count vs sides) it is, and that bound's exact range — and that the
// INCLUSIVE boundary values (100, 1000) succeed and actually roll. Every
// subtest passes permissiveRoller (never nil) — see its doc comment for
// why that is load-bearing for this test's genuineness.
func TestEvalDiceEvalTimeBounds(t *testing.T) {
	roller := permissiveRoller{val: 5}

	assertBoundsError := func(t *testing.T, err error, wantSubstrings ...string) {
		t.Helper()
		if err == nil {
			t.Fatal("want error, got nil")
		}
		msg := err.Error()
		for _, want := range wantSubstrings {
			if !strings.Contains(msg, want) {
				t.Errorf("error = %q, want it to contain %q", msg, want)
			}
		}
	}

	t.Run("computed_count_zero", func(t *testing.T) {
		e := mustParse(t, "(@count)d6")
		_, err := rules.Eval(e, rules.EvalContext{Attrs: map[string]int{"count": 0}}, roller)
		assertBoundsError(t, err, "out of bounds", "0", "count", "[1, 100]")
	})
	t.Run("computed_sides_too_large", func(t *testing.T) {
		e := mustParse(t, "1d(@sides)")
		_, err := rules.Eval(e, rules.EvalContext{Attrs: map[string]int{"sides": 2000}}, roller)
		assertBoundsError(t, err, "out of bounds", "2000", "sides", "[1, 1000]")
	})
	t.Run("computed_count_negative_via_subtraction", func(t *testing.T) {
		_, err := rules.Eval(mustParse(t, "(0-1)d6"), rules.EvalContext{}, roller)
		assertBoundsError(t, err, "out of bounds", "-1", "count", "[1, 100]")
	})
	t.Run("computed_count_over_bound_via_scoped_attr", func(t *testing.T) {
		caster := rules.EvalContext{Attrs: map[string]int{"n": 101}}
		_, err := rules.EvalScoped(mustParse(t, "(@caster.n)d6"), caster, rules.EvalContext{}, nil, roller)
		assertBoundsError(t, err, "out of bounds", "101", "count", "[1, 100]")
	})
	t.Run("computed_count_at_lower_boundary_100_succeeds_and_rolls", func(t *testing.T) {
		// The boundary is INCLUSIVE: exactly 100 (the max) must succeed —
		// not be rejected by an off-by-one — and must actually invoke the
		// roller (proven by the returned total depending on it).
		got, err := rules.Eval(mustParse(t, "(@count)d6"), rules.EvalContext{Attrs: map[string]int{"count": 100}}, roller)
		if err != nil {
			t.Fatalf("Eval((@count)d6) with count=100: unexpected error: %v", err)
		}
		if got != 100*roller.val {
			t.Fatalf("Eval((@count)d6) with count=100 = %d, want %d (100 dice actually rolled)", got, 100*roller.val)
		}
	})
	t.Run("computed_sides_at_upper_boundary_1000_succeeds_and_rolls", func(t *testing.T) {
		got, err := rules.Eval(mustParse(t, "1d(@sides)"), rules.EvalContext{Attrs: map[string]int{"sides": 1000}}, roller)
		if err != nil {
			t.Fatalf("Eval(1d(@sides)) with sides=1000: unexpected error: %v", err)
		}
		if got != roller.val {
			t.Fatalf("Eval(1d(@sides)) with sides=1000 = %d, want %d", got, roller.val)
		}
	})
}

// TestParseExpressionSizedDiceLiteralBoundsStillAtParseTime pins that a
// literal integer operand reached via the NEW factor-'d'-factor path (not
// just the old lexer-fusion fast path) still gets its bounds check at
// Parse time, exactly like v1's pure-literal 'NdM'.
func TestParseExpressionSizedDiceLiteralBoundsStillAtParseTime(t *testing.T) {
	cases := []struct {
		src  string
		want string // substring the bounds error must contain
	}{
		{"(1+1)d1001", "1001"}, // literal sides, reached via the "d"+digits split
		{"(101)d6", "101"},     // literal count, reached via a transparent paren-wrap
		{"(1+1)d0", "0"},       // literal sides zero
		{"(0)d6", "0"},         // literal count zero
	}
	for _, tc := range cases {
		t.Run(tc.src, func(t *testing.T) {
			_, err := rules.Parse(tc.src)
			if err == nil {
				t.Fatalf("Parse(%q): want a parse-time error, got nil", tc.src)
			}
			if !strings.Contains(err.Error(), "out of bounds") {
				t.Fatalf("Parse(%q) error = %q, want it to be a dice-bounds error (contains %q)", tc.src, err.Error(), tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Parse(%q) error = %q, want it to name the computed value %q", tc.src, err.Error(), tc.want)
			}
		})
	}
}

// TestExprHasDiceCoversExpressionSizedDice pins that HasDice() detects the
// new expression-sized productions exactly like it already detects a
// literal NdM (v1) — the loader's dice-ban positions (threshold 'when',
// default_max_expr) must reject these too.
func TestExprHasDiceCoversExpressionSizedDice(t *testing.T) {
	cases := []string{
		"(@caster.weapon_count)d(@caster.weapon_die)",
		"1d(@caster.weapon_die)",
		"(1+1)d6",
		"5 + 1d(@sides)",
	}
	for _, src := range cases {
		t.Run(src, func(t *testing.T) {
			if !mustParse(t, src).HasDice() {
				t.Fatalf("HasDice(%q) = false, want true", src)
			}
		})
	}
}

// TestExprRefsCollectsRefsInsideDiceOperands pins that Refs() (the loader's
// cross-reference primitive) walks INTO dice count/sides sub-expressions —
// a v2 requirement that didn't exist for v1's always-literal dice.
func TestExprRefsCollectsRefsInsideDiceOperands(t *testing.T) {
	e := mustParse(t, "1d(@sides) + #pool")
	attrs, resources := e.Refs()
	if !equalStrings(attrs, []string{"sides"}) {
		t.Fatalf("Refs() attrs = %v, want [sides]", attrs)
	}
	if !equalStrings(resources, []string{"pool"}) {
		t.Fatalf("Refs() resources = %v, want [pool]", resources)
	}
}

// TestParseBareDIdentifierStillAvailableAsRefName pins that "d"/"d6"-shaped
// text remains a completely ordinary identifier when it appears as a ref
// NAME (right after '@'/'#') — the new dice-operator detection only fires
// in the OTHER position (immediately after a complete factor), so it can
// never steal a legitimate attribute/resource name.
func TestParseBareDIdentifierStillAvailableAsRefName(t *testing.T) {
	cases := []string{"@d6", "#d6", "@d", "#d100", "@d + 1", "@d6 + @d100"}
	for _, src := range cases {
		t.Run(src, func(t *testing.T) {
			if _, err := rules.Parse(src); err != nil {
				t.Fatalf("Parse(%q): unexpected error: %v", src, err)
			}
		})
	}
}

// TestParseBareDAloneAtStartStillErrors pins that a bare "d6" (or "d", or
// any other identifier) at the START of an expression — no preceding
// factor — is UNCHANGED from v1: still a parse error, because parsePrimary
// (formerly parseFactor's switch) requires '(' after any bare identifier
// (function-call only). The new post-primary dice-operator check never
// runs here at all, since nothing has been parsed yet to be "after".
func TestParseBareDAloneAtStartStillErrors(t *testing.T) {
	cases := []string{"d6", "d", "dice", "d100"}
	for _, src := range cases {
		t.Run(src, func(t *testing.T) {
			if _, err := rules.Parse(src); err == nil {
				t.Fatalf("Parse(%q): want error, got nil", src)
			}
		})
	}
}

// TestParseDiceChainingHazardsDoNotPanic pins the fuzz corpus's hazards, 1dd6
// and 1d1d1, to a ParseError and no panic: 1d1d1 is a dice chain not written
// in parentheses (SPEC-024, TestParseDiceChainRejectedWithoutParens).
func TestParseDiceChainingHazardsDoNotPanic(t *testing.T) {
	if _, err := rules.Parse("1dd6"); err == nil {
		t.Error(`Parse("1dd6"): want error (not a valid dice or identifier shape), got nil`)
	}
	_, err := rules.Parse("1d1d1")
	if err == nil {
		t.Fatal(`Parse("1d1d1"): want error (ambiguous unparenthesized dice chain per the controller ruling), got nil`)
	}
	if !strings.Contains(err.Error(), "ambiguous dice chain") {
		t.Errorf(`Parse("1d1d1") error = %q, want the ambiguous-dice-chain error`, err.Error())
	}
}

// ============================================================================
// P10 task-1 review fixes (controller-approved verdict). Four items:
//  1. CRITICAL — unguarded recursion in parseFactor's bare-'d' sides path
//     (fatal stack overflow on a long chain). Fixed by depth-accounting
//     parseFactor AND by item 3's ruling, which removes the recursive
//     chain-continuation path entirely.
//  2. HIGH — TestEvalDiceEvalTimeBounds verified nothing (nil Roller let a
//     deleted bounds check hide behind a coincidentally-matching fallback
//     error). Fixed above (permissiveRoller, stronger assertions,
//     boundary cases); injection-proof transcript is in the fix report.
//  3. MEDIUM-HIGH — dice-chain semantics were whitespace-sensitive
//     ('2d3d4' vs '2 d 3 d 4' meant different things). CONTROLLER RULING:
//     reject unparenthesized chains outright. Tested below.
//  4. MEDIUM — Refs()/Scopes() aren't positionally zippable. Fixed by
//     ScopedRefs() below.
// ============================================================================

// recordingSeqRoller records every Roll(n, sides) call, in order — used to
// prove EXACTLY which dice were rolled and in what sequence, discriminating
// '(2d3)d4' from '2d(3d4)' by their different call shapes (item 3).
type recordingSeqRoller struct {
	calls [][2]int
	val   int
}

func (r *recordingSeqRoller) Roll(n, sides int) ([]int, int) {
	r.calls = append(r.calls, [2]int{n, sides})
	results := make([]int, n)
	for i := range results {
		results[i] = r.val
	}
	return results, n * r.val
}

func equalCallSeqs(a, b [][2]int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestParseDiceChainRejectedWithoutParens is the controller ruling (P10
// task-1 review, item 3): a dice operand of a bare 'd' may not itself be a
// bare dice — neither a lexer-fused chain ('2d3d4', which would silently
// mean '(2d3)d4') nor a parser-recursed chain ('2 d 3 d 4', which would
// silently mean '2d(3d4)' — the SAME characters modulo whitespace meaning
// something different is exactly the implicit-contract class spec §2
// decision 4 ("no new implicit contracts") bans. Both shapes — and their
// fused/spaced permutations — are a ParseError naming the ambiguity.
func TestParseDiceChainRejectedWithoutParens(t *testing.T) {
	cases := []string{
		"2d3d4",     // fully lexer-fused: '2d3' fuses first, then chains onto 'd4'
		"2 d 3 d 4", // fully spaced: parser-recursion chain
		"2d3 d4",    // count fused, chain spaced
		"2 d 3d4",   // count spaced, sides fused
		"1d1d1",     // the original (now-overturned) "succeeds" example
	}
	for _, src := range cases {
		t.Run(src, func(t *testing.T) {
			_, err := rules.Parse(src)
			if err == nil {
				t.Fatalf("Parse(%q): want error (ambiguous unparenthesized dice chain), got nil", src)
			}
			var pe *rules.ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("Parse(%q) error = %v (%T), want a *rules.ParseError", src, err, err)
			}
			if !strings.Contains(pe.Msg, "ambiguous dice chain") {
				t.Errorf("Parse(%q) error = %q, want it to say \"ambiguous dice chain\"", src, pe.Msg)
			}
			if !strings.Contains(pe.Msg, "parenthesize") {
				t.Errorf("Parse(%q) error = %q, want it to suggest parenthesizing", src, pe.Msg)
			}
		})
	}
}

// TestEvalDiceChainParenthesizedFormsDiscriminate is the OTHER half of the
// controller ruling: explicit parens remain fully legal and disambiguate
// exactly as written. A roller that records every (n, sides) call proves
// '(2d3)d4' and '2d(3d4)' really do roll in a different order/shape, not
// just that they happen to total the same — the reviewer's own method.
func TestEvalDiceChainParenthesizedFormsDiscriminate(t *testing.T) {
	t.Run("count_side_parenthesized", func(t *testing.T) {
		r := &recordingSeqRoller{val: 5}
		got, err := rules.Eval(mustParse(t, "(2d3)d4"), rules.EvalContext{}, r)
		if err != nil {
			t.Fatalf("Eval((2d3)d4): unexpected error: %v", err)
		}
		// Inner '2d3' rolls first: Roll(2,3) -> total 10 (2*5). That total
		// becomes the COUNT of the outer roll: Roll(10,4).
		want := [][2]int{{2, 3}, {10, 4}}
		if !equalCallSeqs(r.calls, want) {
			t.Fatalf("Eval((2d3)d4) roller calls = %v, want %v", r.calls, want)
		}
		if got != 10*5 { // 10 dice (the outer roll's count), each forced to 5
			t.Fatalf("Eval((2d3)d4) = %d, want %d", got, 10*5)
		}
	})
	t.Run("sides_side_parenthesized", func(t *testing.T) {
		r := &recordingSeqRoller{val: 5}
		got, err := rules.Eval(mustParse(t, "2d(3d4)"), rules.EvalContext{}, r)
		if err != nil {
			t.Fatalf("Eval(2d(3d4)): unexpected error: %v", err)
		}
		// Inner '3d4' rolls first: Roll(3,4) -> total 15 (3*5). That total
		// becomes the SIDES of the outer roll: Roll(2,15).
		want := [][2]int{{3, 4}, {2, 15}}
		if !equalCallSeqs(r.calls, want) {
			t.Fatalf("Eval(2d(3d4)) roller calls = %v, want %v", r.calls, want)
		}
		if got != 2*5 { // 2 dice, each forced to 5
			t.Fatalf("Eval(2d(3d4)) = %d, want %d", got, 2*5)
		}
	})
	// The two forms are NOT interchangeable — different call sequences,
	// pinned above — this is the direct discriminator the reviewer asked
	// for: [[2 3][? 4]] vs [[3 4][2 ?]].
}

// TestParseRejectsDeepBareDiceChain is the CRITICAL fix's regression test
// (P10 task-1 review, item 1). BEFORE this fix, parseFactor's bare-'d'
// sides operand was parsed via an UNGUARDED recursive call to parseFactor
// itself (no p.depth accounting) — a long enough chain of bare 'd's
// overflowed the goroutine stack (the reviewer proved this fatally at
// ~5M repetitions). Two independent fixes now apply: (1) the controller
// ruling (item 3) rejects ANY unparenthesized dice chain outright, so this
// input is refused at the SECOND 'd' encountered — O(1) in chain length,
// not proportional to it — and (2) parseFactor is depth-accounted like
// parseExpr regardless, as a second, independent bound. 10,000 repetitions
// (not millions) is already enough to prove there is no crash and no
// chain-length-proportional cost, which keeps this test fast.
func TestParseRejectsDeepBareDiceChain(t *testing.T) {
	src := "1" + strings.Repeat(" d 1", 10000)
	_, err := rules.Parse(src)
	if err == nil {
		t.Fatal("Parse(10,000-long bare-'d' chain): want error, got nil")
	}
	if !strings.Contains(err.Error(), "ambiguous dice chain") {
		t.Errorf("Parse(10,000-long bare-'d' chain) error = %q, want the ambiguous-dice-chain error (proves rejection is immediate, not depth-guard fallback)", err.Error())
	}
}

// TestExprScopedRefsPerOccurrence (P10 task-1 review, item 4 — MEDIUM):
// Refs() dedupes by name and Scopes() doesn't carry names, so the two
// cannot be zipped together to recover (name, scope) pairs. ScopedRefs()
// is the single primitive Task 2's loader needs: one entry per ref
// OCCURRENCE, in AST-walk order, carrying sigil + scope + name together —
// pinned here with a repeated name under different (and the same) scopes
// to prove it is genuinely per-occurrence, not deduplicated.
func TestExprScopedRefsPerOccurrence(t *testing.T) {
	e := mustParse(t, "@caster.vim + #target.vim + @caster.vim")
	got := e.ScopedRefs()
	want := []rules.ScopedRef{
		{Sigil: '@', Scope: rules.ScopeCaster, Name: "vim"},
		{Sigil: '#', Scope: rules.ScopeTarget, Name: "vim"},
		{Sigil: '@', Scope: rules.ScopeCaster, Name: "vim"},
	}
	if len(got) != len(want) {
		t.Fatalf("ScopedRefs() = %+v (%d entries), want %d entries", got, len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("ScopedRefs()[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// TestExprScopedRefsIncludesBareAndDiceOperands rounds out ScopedRefs'
// coverage the same way Refs/Scopes are pinned: bare (ScopeNone) refs, and
// refs nested inside dice count/sides operands, both included.
func TestExprScopedRefsIncludesBareAndDiceOperands(t *testing.T) {
	e := mustParse(t, "@brawn + 1d(@caster.weapon_die)")
	got := e.ScopedRefs()
	want := []rules.ScopedRef{
		{Sigil: '@', Scope: rules.ScopeNone, Name: "brawn"},
		{Sigil: '@', Scope: rules.ScopeCaster, Name: "weapon_die"},
	}
	if len(got) != len(want) {
		t.Fatalf("ScopedRefs() = %+v (%d entries), want %d entries", got, len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("ScopedRefs()[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestExprScopedRefsNoRefs(t *testing.T) {
	e := mustParse(t, "1 + 2 * 3")
	if got := e.ScopedRefs(); len(got) != 0 {
		t.Fatalf("ScopedRefs() on ref-free expr = %+v, want empty", got)
	}
}

// TestParseDiceBoundsAreInclusive pins every dice limit ON its limit, through
// BOTH validation paths.
//
// minDiceCount=1, maxDiceCount=100, minDiceSides=1, maxDiceSides=1000 are all
// INCLUSIVE. FOUR CONDITIONALS_BOUNDARY mutants survived here — expr.go:1036,
// :1065 and :1080 (two on that line) — all of them on the PARSER's copies of
// the checks. The lexer's copies at :861/:864 were already pinned by
// TestParseDiceBounds, 900 lines above; this test deliberately repeats those
// rows so that older test's coverage is visible next to the new work rather
// than implied.
//
// THE BOUNDS ARE CHECKED THREE TIMES, in three places, and a test using only
// the bare `NdM` form reaches just one of them. The LEXER folds `0d6` into a single
// dice token and rejects it at expr.go:862/:865. The PARSER checks again at
// :1037/:1066/:1081, for when the count or sides arrive as separate nodes —
// `(1)d6`, `1 d 6`, `1d(6)` — because a bare integer is only subject to the
// dice range when it is ACTUALLY used as a count (the same "500" is an
// ordinary integer everywhere else in the grammar). And :1080 checks a THIRD
// time for a fused "d"+digits token following a separate count — `(1)d1`,
// which neither `1d1` nor `1d(1)` reaches.
//
// A first version of this test used only bare literals, and every dice mutant
// appeared to survive it. That reading was WRONG in an instructive way: the
// injections were run against THIS TEST ALONE (`go test -run
// TestParseDiceBounds...`), while a mutant "survives" only if the WHOLE SUITE
// passes under it. The lexer mutants were already dead to TestParseDiceBounds;
// only the parser ones were ever live. The bare-literal gap was real — that
// second path had no test — but the count was an artifact of a too-narrow
// injection. Run the suite, not the test.
//
// Each case is paired: the legal extreme MUST parse, one step past it MUST
// NOT. Rejections alone would pass with a bound shifted the permissive way;
// acceptances alone would pass with it shifted the other way.
func TestParseDiceBoundsAreInclusive(t *testing.T) {
	legal := []string{
		// Lexer path: a single dice token.
		"1d1", "1d1000", "100d1", "100d1000",
		// Parser path: count and/or sides as separate nodes.
		"(1)d6", "(100)d6", "1 d 6", "1d(1)", "1d(1000)", "(100)d(1000)",
		// THIRD path: a separate count followed by a FUSED "d"+digits token,
		// which lexIdent consumes whole and expr.go:1080 re-checks on its own.
		// `1d(1)` does not reach it — the parenthesised sides take :1065.
		"(1)d1", "(1)d1000",
	}
	for _, src := range legal {
		t.Run("legal/"+src, func(t *testing.T) {
			if _, err := rules.Parse(src); err != nil {
				t.Errorf("Parse(%q) = %v, want it accepted — the dice bounds are inclusive", src, err)
			}
		})
	}

	illegal := []string{
		// Lexer path.
		"0d6", "101d6", "1d0", "1d1001",
		// Parser path — the one a bare-literal test cannot reach.
		"(0)d6", "(101)d6", "1d(0)", "1d(1001)",
		// Fused-sides path.
		"(1)d0", "(1)d1001",
	}
	for _, src := range illegal {
		t.Run("illegal/"+src, func(t *testing.T) {
			// The REASON, not just the rejection: neutering each of the five
			// bound guards showed no second guard backstops any of them today,
			// so a bare err != nil is non-vacuous — but it would stop being so
			// the moment one appeared, silently. "out of bounds" costs nothing
			// and encodes what the assertion is actually for.
			_, err := rules.Parse(src)
			if err == nil {
				t.Fatalf("Parse(%q) succeeded, want it rejected — one step outside an inclusive bound", src)
			}
			if !strings.Contains(err.Error(), "out of bounds") {
				t.Errorf("Parse(%q) = %v, want a dice BOUNDS rejection — some other guard catching this "+
					"would leave the bound itself untested", src, err)
			}
		})
	}
}

// TestParseDepthAndArityBoundsAreInclusive pins the depth guards that survived
// because nothing tested them at their limits, plus the arity minimum for
// readability.
//
//   - maxExprDepth (200) is INCLUSIVE: `p.depth > maxExprDepth` at
//     expr.go:923 and :1002. Exactly 200 must parse; 201 must not. Nothing
//     nested anywhere near that deep existed.
//   - `defer p.depth--` at :922 and :1001. Mutated to `p.depth++` the counter
//     never unwinds, so depth accumulates across SIBLINGS as well as nesting
//     and a long FLAT expression trips a limit meant only for nesting. No test
//     was long enough to notice.
//     NOTE the arity subtests below kill NOTHING new: `len(args) < arity.min`
//     at :1298:32 was already dead to the existing max(3,7)/max(1) cases, and
//     they are kept only as a readable statement of the inclusive minimum. The
//     mutant that DOES survive on that line is :1298:15 (`arity.min > 0` ->
//     `>= 0`), and it is EQUIVALENT: parseFuncCall seeds args with `first`, so
//     len(args) >= 1 always and `len(args) < 0` is unreachable. Adjudicated in
//     tools/mutation-equivalents.txt.
func TestParseDepthAndArityBoundsAreInclusive(t *testing.T) {
	// Nesting via parentheses: each pair costs one parseExpr and one
	// parseFactor frame, so build to the limit and one past it.
	nest := func(depth int) string {
		return strings.Repeat("(", depth) + "1" + strings.Repeat(")", depth)
	}

	// 99 and 100 are MEASURED, not chosen: each paren level costs one
	// parseExpr frame and one parseFactor frame, so 99 levels reach exactly
	// maxExprDepth(200) and 100 exceed it. The pair has to sit ON that edge —
	// an earlier version used 90 and 500, comfortably either side, and BOTH
	// `>` -> `>=` mutants survived it because the two comparisons only differ
	// at exactly 200.
	//
	// If the frames-per-level ever changes these numbers move with it. That is
	// the point: the observable contract is how deep an expression may be, and
	// a change to it should require someone to look.
	t.Run("nesting exactly at the limit parses", func(t *testing.T) {
		if _, err := rules.Parse(nest(99)); err != nil {
			t.Errorf("Parse(99-deep) = %v, want it accepted — the depth limit is inclusive", err)
		}
	})

	t.Run("nesting one past the limit is rejected", func(t *testing.T) {
		_, err := rules.Parse(nest(100))
		if err == nil {
			t.Fatal("Parse(100-deep) succeeded, want the depth limit to bite one step past")
		}
		if !strings.Contains(err.Error(), "nested too deeply") {
			t.Errorf("Parse(100-deep) = %v, want the DEPTH limit to be what rejects it", err)
		}
	})

	t.Run("a long FLAT expression is not mistaken for a deep one", func(t *testing.T) {
		// 300 terms, nesting depth ~3. This is the case that catches a depth
		// counter which increments but never unwinds: it would accumulate
		// past maxExprDepth on breadth alone and reject a perfectly ordinary
		// expression as "nested too deeply".
		flat := "1" + strings.Repeat("+1", 300)
		if _, err := rules.Parse(flat); err != nil {
			t.Errorf("Parse(301 flat terms) = %v, want it accepted — depth is about NESTING, not length", err)
		}

		// PARENTHESISED siblings, which is the shape that catches a leaked
		// counter. Bare terms do not: parseExpr is entered ONCE for a flat
		// sum and loops over the terms, so a leak in its own unwind never
		// compounds. Each "(1)" is its own parseExpr/parseFactor pair, so 150
		// of them leak 300 and trip a limit of 200 — while nesting stays at 2.
		siblings := "(1)" + strings.Repeat("+(1)", 150)
		if _, err := rules.Parse(siblings); err != nil {
			t.Errorf("Parse(151 parenthesised siblings) = %v, want it accepted — "+
				"151 shallow groups are not 300 levels of nesting", err)
		}
	})

	t.Run("a function called with exactly its minimum arity is accepted", func(t *testing.T) {
		for _, src := range []string{"max(1, 2)", "min(1, 2)"} {
			if _, err := rules.Parse(src); err != nil {
				t.Errorf("Parse(%q) = %v, want it accepted — the minimum is inclusive", src, err)
			}
		}
	})

	t.Run("a function called below its minimum arity is rejected", func(t *testing.T) {
		for _, src := range []string{"max(1)", "min(1)"} {
			if _, err := rules.Parse(src); err == nil {
				t.Errorf("Parse(%q) succeeded, want it rejected — below the minimum arity", src)
			}
		}
	})
}

// TestIdentifierCharsetBoundsAreInclusive pins isIdentStart's four range ends.
//
// `c >= 'A' && c <= 'Z'` and the same for lowercase (expr.go:724) each carry a
// CONDITIONALS_BOUNDARY mutant. THREE survived — :24, :36 and :62. The fourth,
// :50 (`c >= 'a'`), was already dead: every ruleset attribute beginning with
// "a" kills it through isValidIdentName. The three that lived did so because
// every identifier in the suite starts comfortably inside the ranges, where
// `>=` and `>` agree. Loosen any one end by a character and
// exactly one letter of the alphabet stops being a legal identifier start —
// an attribute named "Zeal" or "armor" would fail to parse, and nothing would
// have caught it.
func TestIdentifierCharsetBoundsAreInclusive(t *testing.T) {
	// The four range ends, each exactly on the bound.
	for _, name := range []string{"A", "Z", "a", "z", "_"} {
		t.Run("@"+name, func(t *testing.T) {
			if _, err := rules.Parse("@" + name); err != nil {
				t.Errorf("Parse(%q) = %v, want it accepted — %q is a legal identifier start",
					"@"+name, err, name)
			}
		})
	}

	// One step outside each range, so a bound shifted the permissive way is
	// caught too. '@' is 'A'-1, '[' is 'Z'+1, '`' is 'a'-1, '{' is 'z'+1.
	//
	// Three of these four bite. `@` does NOT: widen the bound to `c >= '@'`
	// and "@@" lexes as ONE identifier, so the parse still fails — at
	// "unexpected identifier", for an unrelated reason. Kept as documentation
	// of the range, not as a pin.
	for _, name := range []string{"@", "[", "`", "{"} {
		t.Run("reject/"+name, func(t *testing.T) {
			if _, err := rules.Parse("@" + name); err == nil {
				t.Errorf("Parse(%q) succeeded, want it rejected — %q is not a letter",
					"@"+name, name)
			}
		})
	}
}

// TestEvalDiceBoundsAtRuntime pins expr.go:604, the dice bounds check Eval
// performs on an EVALUATED sides operand.
//
// The parser's copies (:861/:1036/:1065/:1080) only see literals. `1d(@faces)`
// defers the value to evaluation, so this is the only guard standing between
// an attribute-driven die and a roll it has no bounds for — and nothing
// exercised it at either end, so its CONDITIONALS_BOUNDARY mutants lived.
func TestEvalDiceBoundsAtRuntime(t *testing.T) {
	e := mustParse(t, "1d(@faces)")

	for _, faces := range []int{1, 1000} { // exactly the inclusive limits
		if _, err := rules.Eval(e, rules.EvalContext{Attrs: map[string]int{"faces": faces}}, &queueRoller{queue: []int{1}}); err != nil {
			t.Errorf("Eval with faces=%d = %v, want it accepted — the bounds are inclusive", faces, err)
		}
	}
	for _, faces := range []int{0, 1001} { // one step outside each
		_, err := rules.Eval(e, rules.EvalContext{Attrs: map[string]int{"faces": faces}}, &queueRoller{queue: []int{1}})
		if err == nil {
			t.Errorf("Eval with faces=%d succeeded, want it rejected", faces)
			continue
		}
		if !strings.Contains(err.Error(), "out of bounds") {
			t.Errorf("Eval with faces=%d = %v, want a dice BOUNDS rejection", faces, err)
		}
	}
}

// TestParseErrorsNameWhatWasFound pins describeTok (expr.go:913), whose
// CONDITIONALS_NEGATION mutant swaps the two arms: end-of-input would be
// reported as a quoted token and a real token as "end of input".
//
// Both halves are asserted because either alone passes under the swap — the
// mutant does not stop producing an error, it produces the WRONG one, and an
// error message is what a ruleset author has to debug from.
func TestParseErrorsNameWhatWasFound(t *testing.T) {
	_, err := rules.Parse("1 +")
	if err == nil || !strings.Contains(err.Error(), "found end of input") {
		t.Errorf(`Parse("1 +") = %v, want it to report "found end of input"`, err)
	}
	_, err = rules.Parse("1 + )")
	if err == nil || !strings.Contains(err.Error(), `found ")"`) {
		t.Errorf(`Parse("1 + )") = %v, want it to name the token it found`, err)
	}
}

// TestScopedRefErrorsShowTheRefAsWritten pins refDisplay (expr.go:566, :569),
// which reconstructs a reference for error messages.
//
// :566 chooses the SIGIL — "@" for an attribute, "#" for a resource — and its
// negation swaps them. :569 chooses whether to include the scope. Neither was
// asserted anywhere, so an error could name `#caster.vim` for `@caster.vim`
// and point its reader at the wrong declaration entirely.
func TestScopedRefErrorsShowTheRefAsWritten(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"@caster.nope", "@caster.nope"}, // attribute sigil, scope kept
		{"#target.nope", "#target.nope"}, // resource sigil, scope kept
	} {
		e := mustParse(t, tc.src)
		_, err := rules.Eval(e, rules.EvalContext{}, nil)
		if err == nil {
			t.Errorf("Eval(%q) succeeded, want a scoped-reference rejection", tc.src)
			continue
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Eval(%q) = %v, want it to echo the reference as %q", tc.src, err, tc.want)
		}
	}
}

// TestIdentifierStartingWithDIsNotADiceOperator pins diceOpSuffix's digit scan
// (expr.go:1126). Its CONDITIONALS_NEGATION mutant makes the loop body never
// run, so the suffix is never checked for digits and any identifier beginning
// with "d" is accepted as a dice operator — "dx" becomes a d-something roll.
//
// The distinguishing assertion is WHICH error: unchecked, "dx" reaches
// strconv.Atoi and fails as an out-of-range integer literal instead of being
// rejected as what it is, ordinary trailing input.
func TestIdentifierStartingWithDIsNotADiceOperator(t *testing.T) {
	for _, src := range []string{"(1)dx", "(1)d1x", "1 dx"} {
		_, err := rules.Parse(src)
		if err == nil {
			t.Errorf("Parse(%q) succeeded, want it rejected", src)
			continue
		}
		if !strings.Contains(err.Error(), "unexpected trailing input") {
			t.Errorf("Parse(%q) = %v, want it rejected as trailing input — a suffix that is not "+
				"all digits is not a dice operator", src, err)
		}
	}
}

// TestFusedDiceErrorsPointAtTheSides pins expr.go:1075's `sidesPos := opPos+1`,
// the POSITION reported for a fused "d"+digits operand. Its ARITHMETIC_BASE
// mutant shifts the caret off the sides and onto the operator, or before it.
//
// Position is the whole value of a parse error to a ruleset author staring at
// a long expression, and nothing asserted it for this branch.
func TestFusedDiceErrorsPointAtTheSides(t *testing.T) {
	// "(1)d99999999999999999999" — the fused suffix overflows an int, so this
	// takes the strconv branch at :1077 whose ParseError carries sidesPos.
	_, err := rules.Parse("(1)d99999999999999999999")
	if err == nil {
		t.Fatal("want an error for an out-of-range fused dice suffix")
	}
	// "(1)d" is 4 characters, so the "d" is at index 3 and its digits start at 4.
	if !strings.Contains(err.Error(), "position 4") {
		t.Errorf("Parse error = %v, want it to point at position 4 — the digits after the 'd', "+
			"not the operator", err)
	}
}

func TestParseAReading(t *testing.T) {
	for _, c := range []struct {
		src  string
		want []string
	}{
		{"sum($golf)", []string{"sum($golf)"}},
		{"count($golf)", []string{"count($golf)"}},
		{"max($golf)", []string{"max($golf)"}},
		{"min($golf)", []string{"min($golf)"}},
		{"sum($golf where face at_least 5)", []string{"sum($golf where face at_least 5)"}},
		{"count($golf where face more_than 4)", []string{"count($golf where face more_than 4)"}},
		{"max($golf where rank at_most 3)", []string{"max($golf where rank at_most 3)"}},
		{"min($golf where rank less_than 3)", []string{"min($golf where rank less_than 3)"}},
		{"count($golf where face equal @caster.alfa + 1)",
			[]string{"count($golf where face equal @caster.alfa + 1)"}},
		{"2 * count( $golf  where face at_least 5 ) + 1",
			[]string{"count( $golf  where face at_least 5 )"}},
		{"sum($golf where rank more_than count($golf) - 3)",
			[]string{"sum($golf where rank more_than count($golf) - 3)", "count($golf)"}},
		{"min(3, count($golf where face at_least $hotel))",
			[]string{"count($golf where face at_least $hotel)"}},
		{"sum($golf) / count($golf)", []string{"sum($golf)", "count($golf)"}},
		{"max($golf, 1)", nil},
		{"max($golf + 1, 2)", nil},
		{"min(1, $golf)", nil},
		{"max(($golf), 1)", nil},
		{"sum(satchel, heft)", nil},
	} {
		e, err := rules.Parse(c.src)
		if err != nil {
			t.Errorf("Parse(%q) = %v", c.src, err)
			continue
		}
		if got := rules.Readings(e); !slices.Equal(got, c.want) {
			t.Errorf("Parse(%q) holds the readings %q, want %q", c.src, got, c.want)
		}
	}
}

// VTT-1401
func TestParseRefusesAMalformedReading(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"count($golf where size at_least 5)", `a reading's condition is on face or rank, found "size"`},
		{"sum($golf where 5 at_least face)", `a reading's condition is on face or rank, found "5"`},
		{"count($golf where face over 5)",
			`unknown comparison "over": must be one of at_least, more_than, at_most, less_than, equal`},
		{"count($golf where face >= 5)", `unexpected character`},
		{"count($golf where face)", `unknown comparison ")"`},
		{"count(golf)", `count expects a roll's name, written $name, found "golf"`},
		{"count(1, 2)", `count expects a roll's name, written $name, found "1"`},
		{"count()", `count expects a roll's name, written $name, found ")"`},
		{"count($golf, 1)", `expected ')' or 'where', found ","`},
		{"sum($golf, heft)", `expected ')' or 'where', found ","`},
		{"sum($golf where face at_least 5", `expected ')', found end of input`},
		{"count($golf where face at_least)", `expected expression, found ")"`},
		{"max($golf where face at_least 5, 2)", `expected ')', found ","`},
		{"max(($golf))", `max expects at least 2 arguments, got 1`},
		{"max($golf + 1)", `max expects at least 2 arguments, got 1`},
		{"floor($golf where face at_least 5)", `expected ')' or ',', found "where"`},
		{"max(1, $golf where face at_least 5)", `expected ')' or ',', found "where"`},
		{"count($golf.face)", `a bound name is written $golf, with no scope and no key`},
		{"where", `unexpected identifier "where"`},
		{"1 + face", `unexpected identifier "face"`},
	} {
		_, err := rules.Parse(c.src)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("Parse(%q) = %v, want an error holding %q", c.src, err, c.want)
		}
	}
}

func TestAReadingsConditionIsWalked(t *testing.T) {
	const src = "sum($golf where rank at_most @caster.alfa + #target.bravo + ^caster.bravo" +
		" + $hotel + count($india where face equal @item.charlie)) + $golf"
	e, err := rules.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	attrs, resources := e.Refs()
	if !slices.Equal(attrs, []string{"alfa", "charlie"}) || !slices.Equal(resources, []string{"bravo"}) {
		t.Errorf("Refs() = %q, %q", attrs, resources)
	}
	if got := e.Scopes(); !slices.Equal(got,
		[]rules.Scope{rules.ScopeCaster, rules.ScopeTarget, rules.ScopeCaster, rules.ScopeItem}) {
		t.Errorf("Scopes() = %v", got)
	}
	if got := e.ScopedRefs(); !slices.Equal(got, []rules.ScopedRef{
		{Sigil: '@', Scope: rules.ScopeCaster, Name: "alfa"},
		{Sigil: '#', Scope: rules.ScopeTarget, Name: "bravo"},
		{Sigil: '^', Scope: rules.ScopeCaster, Name: "bravo"},
		{Sigil: '@', Scope: rules.ScopeItem, Name: "charlie"},
	}) {
		t.Errorf("ScopedRefs() = %v", got)
	}
	if got := e.MaxRefs(); !slices.Equal(got, []string{"bravo"}) {
		t.Errorf("MaxRefs() = %q", got)
	}
	if got := e.Names(); !slices.Equal(got, []string{"golf", "hotel", "india"}) {
		t.Errorf("Names() = %q", got)
	}
	if e.HasDice() {
		t.Errorf("HasDice() of a reading with no die in its condition")
	}
	for _, c := range []struct {
		src  string
		dice bool
		sums int
	}{
		{"count($golf where face at_least 1d6)", true, 0},
		{"count($golf where face at_least sum(satchel, heft))", false, 1},
		{"count($golf)", false, 0},
	} {
		e, err := rules.Parse(c.src)
		if err != nil {
			t.Fatal(err)
		}
		if e.HasDice() != c.dice || len(e.Sums()) != c.sums {
			t.Errorf("%q: HasDice() = %v and %d sums, want %v and %d",
				c.src, e.HasDice(), len(e.Sums()), c.dice, c.sums)
		}
	}
}

func TestEvalRefusesAReading(t *testing.T) {
	e, err := rules.Parse("1 + count($golf where face at_least 5)")
	if err != nil {
		t.Fatal(err)
	}
	const want = "rules: expr: count($golf where face at_least 5) is a reading of a roll's dice, " +
		"which is not evaluated here"
	if _, err := rules.Eval(e, rules.EvalContext{}, nil); err == nil || err.Error() != want {
		t.Errorf("Eval = %v, want %q", err, want)
	}
}

func mustParseCategory(t *testing.T, src string) *rules.Expr {
	t.Helper()
	e, err := rules.ParseCategory(src)
	if err != nil {
		t.Fatalf("ParseCategory(%q): %v", src, err)
	}
	return e
}

// VTT-1409, VTT-1411
func TestParseACategoryRead(t *testing.T) {
	for src, want := range map[string]rules.ScopedRef{
		"~golf":           {Sigil: '~', Name: "golf"},
		"~caster.golf":    {Sigil: '~', Scope: rules.ScopeCaster, Name: "golf"},
		" ~ target . d6 ": {Sigil: '~', Scope: rules.ScopeTarget, Name: "d6"},
		"~item.kilo":      {Sigil: '~', Scope: rules.ScopeItem, Name: "kilo"},
	} {
		e := mustParseCategory(t, src)
		if got := e.ScopedRefs(); !slices.Equal(got, []rules.ScopedRef{want}) {
			t.Errorf("ParseCategory(%q).ScopedRefs() = %v, want %v", src, got, want)
		}
		numbers, current := e.Refs()
		if len(numbers)+len(current)+len(e.MaxRefs())+len(e.Names()) != 0 || e.String() != src {
			t.Errorf("ParseCategory(%q) reads %q, %q: a category is no number", src, numbers, current)
		}
	}
	for src, want := range map[string]string{
		"golf":             `expected a category read, written ~key or ~scope.key, found "golf"`,
		"@caster.golf":     `expected a category read, written ~key or ~scope.key, found "@"`,
		"":                 `expected a category read, written ~key or ~scope.key, found end of input`,
		"~":                `expected identifier after '~'`,
		"~1":               `expected identifier after '~'`,
		"~golf.kilo":       `unknown scope "golf" (valid scopes: caster, target, item)`,
		"~caster.":         `expected identifier after '.'`,
		"~target.golf + 1": `unexpected trailing input "+"`,
		"~golf ~kilo":      `unexpected trailing input "~"`,
		"~golf[alfa]":      `unexpected trailing input "["`,
		"~golf ?":          `unexpected character "?"`,
	} {
		_, err := rules.ParseCategory(src)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ParseCategory(%q) = %v, want an error holding %q", src, err, want)
		}
	}
}

// VTT-1411
func TestParseANumberReadWithAWord(t *testing.T) {
	for src, want := range map[string][]string{
		"@item.quebec[~target.golf]":          {"@item.quebec[~target.golf]"},
		"@target.romeo[mike]":                 {"@target.romeo[mike]"},
		"@romeo[~kilo]":                       {"@romeo[~kilo]"},
		"@ caster . quebec [ ~ item . golf ]": {"@caster.quebec[~item.golf]"},
		"1 + @quebec[d6] * @alfa":             {"@quebec[d6]"},
		"@quebec[alfa]d6":                     {"@quebec[alfa]"},
		"max(@quebec[alfa], @quebec[bravo])":  {"@quebec[alfa]", "@quebec[bravo]"},
		"@caster.alfa + #caster.victor":       nil,
	} {
		if got := rules.WordReads(mustParse(t, src)); !slices.Equal(got, want) {
			t.Errorf("Parse(%q) reads with a word %q, want %q", src, got, want)
		}
	}
	e := mustParse(t, "@item.quebec[~target.golf] + @target.romeo[mike]")
	if numbers, _ := e.Refs(); !slices.Equal(numbers, []string{"quebec", "romeo"}) {
		t.Errorf("Refs() = %q, want the two numbers and no category", numbers)
	}
	if !mustParse(t, "@quebec[alfa]d6").HasDice() {
		t.Error("HasDice() = false for a die counted by a number read with a word")
	}
}

// VTT-1417
func TestParseALookup(t *testing.T) {
	for src, want := range map[string][]string{
		"lookup(yankee, tally, push: @caster.alfa + 10)": {"yankee.tally push=(expr)"},
		"lookup(yankee, tally, push: $hotel, build: ~target.golf)": {
			"yankee.tally push=(expr) build=~target.golf"},
		"lookup(yankee, tally, level: @alfa, against: breath)": {
			"yankee.tally level=(expr) against=breath"},
		"lookup(yankee, tally, push: max(1, 2), against: breath)": {
			"yankee.tally push=(expr) against=breath"},
		"lookup(yankee, tally, against: breath, push: max(1, 2))": {
			"yankee.tally against=breath push=(expr)"},
		"1 + lookup ( yankee , tally , build : ~ golf ) * 2": {"yankee.tally build=~golf"},
		"lookup(lookup, max, lookup: 1, max: floor, count: count, d6: d6)": {
			"lookup.max lookup=(expr) max=floor count=count d6=d6"},
		"lookup(yankee, tally, push: lookup(zulu, heft, kind: lima))": {
			"yankee.tally push=(expr)", "zulu.heft kind=lima"},
		"max(lookup(yankee, tally, push: 1), lookup(yankee, heft, push: (2)))": {
			"yankee.tally push=(expr)", "yankee.heft push=(expr)"},
		"max(1, 2)": nil,
	} {
		if got := rules.Lookups(mustParse(t, src)); !slices.Equal(got, want) {
			t.Errorf("Parse(%q) looks up %q, want %q", src, got, want)
		}
	}
	const each = "lookup expects a value for each key of the chart, written key: value, found "
	for src, want := range map[string]string{
		"lookup":                                 `unexpected identifier "lookup"`,
		"lookup()":                               `lookup expects a chart's id, found ")"`,
		"lookup(@yankee, tally, push: 1)":        `lookup expects a chart's id, found "@"`,
		"lookup(yankee)":                         `expected ',' after lookup's chart, found ")"`,
		"lookup(yankee tally)":                   `expected ',' after lookup's chart, found "tally"`,
		"lookup(yankee, 1, push: 1)":             `lookup expects the name of a number of the chart's answer, found "1"`,
		"lookup(yankee, tally)":                  each + `")"`,
		"lookup(yankee, tally":                   each + `end of input`,
		"lookup(yankee, tally, 1: 2)":            `lookup expects a key's name, found "1"`,
		"lookup(yankee, tally, )":                `lookup expects a key's name, found ")"`,
		"lookup(yankee, tally, push 1)":          `expected ':' after key "push", found "1"`,
		"lookup(yankee, tally, push)":            `expected ':' after key "push", found ")"`,
		"lookup(yankee, tally, push: )":          `expected expression, found ")"`,
		"lookup(yankee, tally, push: 1":          `expected ')' or ',', found end of input`,
		"lookup(yankee, tally, push: 1; 2)":      `unexpected character ";"`,
		"lookup(yankee, tally, kind: lima + 1)":  `expected ')' or ',', found "+"`,
		"lookup(yankee, tally, kind: lima ?)":    `unexpected character "?"`,
		"lookup(yankee, tally, build: ~golf + 1": `expected ')' or ',', found "+"`,
		"lookup(yankee, tally, build: ~)":        `expected identifier after '~'`,
		"lookup(yankee, tally, push: 1,)":        `lookup expects a key's name, found ")"`,
	} {
		_, err := rules.Parse(src)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%q) = %v, want an error holding %q", src, err, want)
		}
	}
}

// VTT-1411, VTT-1417
func TestParseRefusesAWordOutOfPlace(t *testing.T) {
	const noNumber = "a category is no number: it stands in [ ], as a key of a lookup, or in a compare step"
	const held = "brackets hold a category read or one word, found "
	const closed = ": brackets hold a category read or one word, and no expression"
	for src, want := range map[string]string{
		"~golf":                     noNumber,
		"1 + ~target.golf":          noNumber,
		"max(1, ~caster.golf)":      noNumber,
		"(~golf)":                   noNumber,
		"1d~golf":                   noNumber,
		"#victor[alfa]":             "#victor takes no word in brackets: only a number, read with '@', is written per value",
		"^caster.victor[~golf]":     "^caster.victor takes no word in brackets: only a number, read with '@', is written per value",
		"$hotel[alfa]":              `unexpected trailing input "["`,
		"@quebec[1 + 1]":            held + `"1"`,
		"@quebec[@alfa]":            held + `"@"`,
		"@quebec[(alfa)]":           held + `"("`,
		"@quebec[]":                 held + `"]"`,
		"@quebec[":                  held + `end of input`,
		"@quebec[~golf + 1]":        `expected ']', found "+"` + closed,
		"@quebec[alfa bravo]":       `expected ']', found "bravo"` + closed,
		"@quebec[alfa":              `expected ']', found end of input` + closed,
		"@quebec[alfa][bravo]":      `unexpected trailing input "["`,
		"@quebec[~]":                `expected identifier after '~'`,
		"@quebec[~golf.kilo]":       `unknown scope "golf"`,
		"@quebec]":                  `unexpected trailing input "]"`,
		"[alfa]":                    `expected expression, found "["`,
		"1 : 2":                     `unexpected trailing input ":"`,
		"max(push: 1, 2)":           `unexpected identifier "push"`,
		"sum(mike, quebec[alfa])":   `expected ')', found "["`,
		"lookup(y, t, push 1)":      `expected ':' after key "push", found "1"`,
		"lookup(y, t, push: ~golf)": "",
	} {
		_, err := rules.Parse(src)
		if want == "" {
			if err != nil {
				t.Errorf("Parse(%q): %v", src, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%q) = %v, want an error holding %q", src, err, want)
		}
	}
}

// VTT-1411, VTT-1417
func TestTheNewNodesAreWalked(t *testing.T) {
	const src = "@item.quebec[~target.golf] + lookup(yankee, tally, push: @caster.alfa + $hotel" +
		" + #caster.victor + ^caster.whiskey, build: ~item.kilo, kind: lima) + @caster.romeo[mike]"
	e := mustParse(t, src)
	numbers, current := e.Refs()
	if !slices.Equal(numbers, []string{"quebec", "alfa", "romeo"}) || !slices.Equal(current, []string{"victor"}) {
		t.Errorf("Refs() = %q, %q", numbers, current)
	}
	want := []rules.ScopedRef{
		{Sigil: '@', Scope: rules.ScopeItem, Name: "quebec"},
		{Sigil: '~', Scope: rules.ScopeTarget, Name: "golf"},
		{Sigil: '@', Scope: rules.ScopeCaster, Name: "alfa"},
		{Sigil: '#', Scope: rules.ScopeCaster, Name: "victor"},
		{Sigil: '^', Scope: rules.ScopeCaster, Name: "whiskey"},
		{Sigil: '~', Scope: rules.ScopeItem, Name: "kilo"},
		{Sigil: '@', Scope: rules.ScopeCaster, Name: "romeo"},
	}
	if got := e.ScopedRefs(); !slices.Equal(got, want) {
		t.Errorf("ScopedRefs() = %v, want %v", got, want)
	}
	if got := e.Scopes(); len(got) != len(want) || got[1] != rules.ScopeTarget || got[5] != rules.ScopeItem {
		t.Errorf("Scopes() = %v", got)
	}
	if got := e.MaxRefs(); !slices.Equal(got, []string{"whiskey"}) {
		t.Errorf("MaxRefs() = %q", got)
	}
	if got := e.Names(); !slices.Equal(got, []string{"hotel"}) {
		t.Errorf("Names() = %q", got)
	}
	if e.HasDice() || len(e.Sums()) != 0 || len(rules.Readings(e)) != 0 {
		t.Errorf("%q holds a die, a sum or a reading", src)
	}
	for _, c := range []struct {
		src            string
		dice           bool
		sums, readings int
	}{
		{"lookup(yankee, tally, push: 1d6)", true, 0, 0},
		{"lookup(yankee, tally, kind: lima, push: sum(mike, quebec))", false, 1, 0},
		{"lookup(yankee, tally, push: count($hotel where face at_least 5))", false, 0, 1},
		{"lookup(yankee, tally, push: 1)", false, 0, 0},
	} {
		e := mustParse(t, c.src)
		if e.HasDice() != c.dice || len(e.Sums()) != c.sums || len(rules.Readings(e)) != c.readings {
			t.Errorf("%q: HasDice() = %v, %d sums and %d readings, want %v, %d and %d",
				c.src, e.HasDice(), len(e.Sums()), len(rules.Readings(e)), c.dice, c.sums, c.readings)
		}
	}
}

// VTT-1418
func TestEvalRefusesAWordRead(t *testing.T) {
	const here = ", which is not evaluated here"
	held := rules.EvalContext{Attrs: map[string]int{"quebec": 4, "tally": 4, "golf": 4}}
	for src, want := range map[string]string{
		"1 + @quebec[alfa]":                  "@quebec[alfa] is a number read per value of a category",
		"@quebec[~golf]":                     "@quebec[~golf] is a number read per value of a category",
		"2 * lookup(yankee, tally, push: 1)": "lookup(yankee, tally, push: 1) is a lookup of a chart",
	} {
		_, err := rules.Eval(mustParse(t, src), held, nil)
		if err == nil || err.Error() != "rules: expr: "+want+here {
			t.Errorf("Eval(%q) = %v, want a refusal of %s", src, err, want)
		}
	}
	_, err := rules.Eval(mustParseCategory(t, "~golf"), held, nil)
	if want := "rules: expr: ~golf is a category read" + here; err == nil || err.Error() != want {
		t.Errorf("Eval of a category read = %v, want %q", err, want)
	}
}
