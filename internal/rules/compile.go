package rules

// compile.go turns a format-v2 ruleset's atoms + compositions into
// Ruleset.Compiled (spec §6, compile-at-load): resolve each composition's
// atom refs, validate param bindings against the atoms' declared param
// kinds, validate the provides/consumes dependency graph (topological
// execution order, ties broken by composition list order — deterministic,
// and semantically meaningful where tied same-branch outcomes touch the
// same clamped resource, so authors order such ties deliberately; finding
// F4 and format.go's BranchOutcomes MERGE ORDER doc), validate exactly
// one targeting and at most one resolution contribution, validate every
// outcome's branch/key against its resolution, splice params into
// contribution expression templates HYGIENICALLY (int/expr params as
// parenthesized parsed subtrees; name-kind params as bare identifiers in
// ref/name positions — spec §2 guarantee 4, spec §4), and flatten the
// result into a CompiledPower. Resolve (Task 5) reads Compiled only; it
// never walks an atom graph.
//
// Determinism: every loop that affects compiled OUTPUT structure walks a
// slice (composition list order, or the topo-sorted order derived from
// it) — never a Go map. Maps here are used exclusively for O(1) set
// membership / lookup, never ranged over to produce output; the one place
// map keys are surfaced in an error message (bindAtom's unknown-bind-key
// check) sorts them first so repeated failing runs report the same error.
// TestCompileDeterministic (compile_test.go) pins this by loading the same
// v2 fixture many times in one process and asserting reflect.DeepEqual
// across every run — Go's per-map iteration randomization would surface a
// leak within a handful of runs if one existed.

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// compileCompositions compiles every composition ability in compositions
// (already individually decoded/shape-validated by loadCompositions)
// against atoms (already individually decoded/shape-validated by
// loadAtoms) and rs's declared vocabulary, returning one CompiledPower per
// ability id and the scope of each ability that draws an item.
func compileCompositions(rs *Ruleset, atoms map[string]*AtomDef, compositions map[string]*compositionAbility) (map[string]*CompiledPower, map[string]*itemScope, error) {
	types := propertyTypes(rs)

	// Stable iteration order — determinism of which composition fails first
	// on an invalid ruleset, and (mostly for
	// hygiene, since map equality ignores insertion order) predictable
	// build order for the compiled map's contents.
	ids := make([]string, 0, len(compositions))
	for id := range compositions {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	out := make(map[string]*CompiledPower, len(compositions))
	scopes := map[string]*itemScope{}
	for _, id := range ids {
		cp, scope, err := compilePower(rs, atoms, compositions[id], types)
		if err != nil {
			return nil, nil, err
		}
		out[id] = cp
		if scope != nil {
			scopes[id] = scope
		}
	}
	return out, scopes, nil
}

// compilePower flattens one composition ability into a CompiledPower.
func compilePower(rs *Ruleset, atoms map[string]*AtomDef, ca *compositionAbility, types map[string]string) (*CompiledPower, *itemScope, error) {
	path := ca.sourcePath
	n := len(ca.Compose)

	// Keep the item first: a binding's and an expression's checks read its form.
	var scope *itemScope
	if ca.Item != nil {
		s, err := itemScopeOf(rs, path, ca.Item)
		if err != nil {
			return nil, nil, err
		}
		scope = s
	}

	if ca.Usage.Limited != nil {
		if err := checkPropertyRef(path, "usage.limited.resource", ca.Usage.Limited.Resource, PropertyResource, types); err != nil {
			return nil, nil, err
		}
	}

	atomInstances := make([]*AtomDef, n)
	names := make([]string, n)
	textBindings := make([]map[string]string, n)
	intBindings := make([]map[string]int, n)

	for i, entry := range ca.Compose {
		atom, ok := atoms[entry.Atom]
		if !ok {
			return nil, nil, fieldErr(path, fmt.Sprintf("compose[%d].atom", i), fmt.Sprintf("unknown atom %q", entry.Atom))
		}
		atomInstances[i] = atom
		names[i] = entry.Atom

		tb, ib, err := bindAtom(rs, path, i, atom, entry.Bind, types, scope)
		if err != nil {
			return nil, nil, err
		}
		textBindings[i] = tb
		intBindings[i] = ib
	}

	order, err := buildAndSortDAG(path, atomInstances, names)
	if err != nil {
		return nil, nil, err
	}

	targeting, err := compileTargeting(path, atomInstances, intBindings, scope)
	if err != nil {
		return nil, nil, err
	}

	resolution, resolutionKey, err := compileResolution(path, atomInstances, textBindings, types, scope)
	if err != nil {
		return nil, nil, err
	}

	var branchOutcomes [2][]Outcome
	var effects []Outcome
	for _, i := range order {
		for ci, c := range atomInstances[i].Contributes {
			if c.Kind != "outcome" {
				continue
			}
			outcomes, err := compileEffects(path, i, ci, c.Effects, textBindings[i], rs, types, scope)
			if err != nil {
				return nil, nil, err
			}
			if c.Branch == "always" {
				effects = append(effects, outcomes...)
				continue
			}
			if resolution == nil {
				return nil, nil, fieldErr(path, "compose", fmt.Sprintf("atom %q at compose[%d] contributes an outcome for resolution key %q, but this composition has no resolution contribution", names[i], i, *c.OutcomeKey))
			}
			if *c.OutcomeKey != resolutionKey {
				return nil, nil, fieldErr(path, "compose", fmt.Sprintf("atom %q at compose[%d] contributes an outcome for key %q, but this composition's resolution provides key %q", names[i], i, *c.OutcomeKey, resolutionKey))
			}
			switch c.Branch {
			case resolution.Branches[0]:
				branchOutcomes[0] = append(branchOutcomes[0], outcomes...)
			case resolution.Branches[1]:
				branchOutcomes[1] = append(branchOutcomes[1], outcomes...)
			default:
				return nil, nil, fieldErr(path, "compose", fmt.Sprintf("atom %q at compose[%d] outcome branch %q is not among the resolution's labels (%q, %q)", names[i], i, c.Branch, resolution.Branches[0], resolution.Branches[1]))
			}
		}
	}

	return &CompiledPower{
		ID: ca.ID, Name: ca.Name, Description: ca.Description,
		Usage: ca.Usage, Targeting: targeting, Item: scope.abilityItem(),
		Resolution: resolution, BranchOutcomes: branchOutcomes, Effects: effects,
	}, scope, nil
}

// bindAtom checks compose[idx]'s bind against atom's declared params and
// answers each param's splice text (parenthesized for int and expr, bare for
// a name) and each int-kind param's value; a range bound to the item has
// neither and is kept in scope (VTT-1093).
func bindAtom(rs *Ruleset, path string, idx int, atom *AtomDef, bind map[string]json.RawMessage, types map[string]string, scope *itemScope) (textBindings map[string]string, intBindings map[string]int, err error) {
	textBindings = make(map[string]string, len(atom.Params))
	intBindings = make(map[string]int, len(atom.Params))

	declared := make(map[string]bool, len(atom.Params))
	for _, p := range atom.Params {
		declared[p.Name] = true
	}

	// Sorted so a fixture with multiple unknown bind keys reports the same
	// one on every run (determinism — see this file's package doc).
	unknownKeys := make([]string, 0, len(bind))
	for k := range bind {
		if !declared[k] {
			unknownKeys = append(unknownKeys, k)
		}
	}
	if len(unknownKeys) > 0 {
		sort.Strings(unknownKeys)
		return nil, nil, fieldErr(path, fmt.Sprintf("compose[%d].bind.%s", idx, unknownKeys[0]), fmt.Sprintf("atom %q declares no param %q", atom.ID, unknownKeys[0]))
	}

	for _, p := range atom.Params {
		field := fmt.Sprintf("compose[%d].bind.%s", idx, p.Name)
		raw, ok := bind[p.Name]
		if !ok {
			return nil, nil, fieldErr(path, field, fmt.Sprintf("missing binding for atom %q's %q param (kind %q)", atom.ID, p.Name, p.Kind))
		}

		switch p.Kind {
		case "int":
			if key, ok := itemReachKey(raw); ok {
				if err := scope.bindReach(path, field, key, atom, p.Name); err != nil {
					return nil, nil, err
				}
				continue
			}
			var n int
			if err := json.Unmarshal(raw, &n); err != nil {
				return nil, nil, fieldErr(path, field, fmt.Sprintf("must be an integer: %v", err))
			}
			if n < 0 {
				// Caught HERE, naming the bind field directly, rather than
				// left to surface as a cryptic parse error wherever this
				// value gets spliced (an int-kind binding is parenthesized
				// verbatim — "(-5)" — and the grammar has no unary minus,
				// so Parse would fail deep inside the substituted
				// expression with no indication which bind caused it).
				return nil, nil, fieldErr(path, field, fmt.Sprintf(`must not be negative (got %d): the expression grammar has no unary minus, so a negative int-kind binding cannot be spliced into an expression position. If you need a negative contribution here, use an "expr"-kind param instead and write the "0 - %d" idiom`, n, -n))
			}
			intBindings[p.Name] = n
			textBindings[p.Name] = "(" + strconv.Itoa(n) + ")"

		case "expr":
			var s string
			if err := json.Unmarshal(raw, &s); err != nil || s == "" {
				return nil, nil, fieldErr(path, field, "must be a non-empty string (an expression)")
			}
			if _, perr := Parse(s); perr != nil {
				return nil, nil, fieldErr(path, field, fmt.Sprintf("invalid expression: %v", perr))
			}
			textBindings[p.Name] = "(" + s + ")"

		case PropertyNumber, PropertyResource:
			name, berr := bindName(path, field, raw)
			if berr != nil {
				return nil, nil, berr
			}
			if err := checkPropertyRef(path, field, name, p.Kind, types); err != nil {
				return nil, nil, err
			}
			textBindings[p.Name] = name

		case "condition":
			name, berr := bindName(path, field, raw)
			if berr != nil {
				return nil, nil, berr
			}
			if _, ok := rs.Conditions[name]; !ok {
				return nil, nil, fieldErr(path, field, fmt.Sprintf("references undeclared condition %q", name))
			}
			textBindings[p.Name] = name
		}
	}

	return textBindings, intBindings, nil
}

// bindName decodes a NAME-kind param binding: a non-empty string matching
// the expression grammar's IDENT charset (it must be substitutable as a
// bare identifier into a ref/name position).
func bindName(path, field string, raw json.RawMessage) (string, error) {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil || s == "" {
		return "", fieldErr(path, field, "must be a non-empty string (a declared name)")
	}
	if !isValidIdentName(s) {
		return "", fieldErr(path, field, fmt.Sprintf("%q must match the expression IDENT charset ^[A-Za-z_][A-Za-z0-9_]*$", s))
	}
	return s, nil
}

// --- Composition validity matrix (spec §4; findings F1 + F3) -------------
//
// This block is the SINGLE definition of two interacting composition-
// validity rules. loadAtoms' key-validity check (F1,
// checkAtomContributionKeys) and buildAndSortDAG's edge-honor check (F3,
// below) both derive from it — do not duplicate the reasoning elsewhere.
//
// (a) KEY VALIDITY (F1 — spec §4's third composition-validity clause,
//
//	"every contribution's key refers to a key the atom provides or
//	consumes"):
//
//	   contribution kind             key field         must be in
//	   -----------------             ---------         ----------
//	   resolution                    Key               atom's provides
//	   outcome (branch != "always")  OutcomeKey        atom's consumes
//	   outcome (branch == "always")  OutcomeKey == nil — (exempt)
//	   targeting                     (none)            —
//
//	Enforcing this fuses the provides/consumes graph and the key strings
//	that route outcomes into ONE namespace: an outcome conditioned on a
//	resolution key now MUST list that key in `consumes`, which
//	guarantees the DAG carries the ordering edge from the resolution
//	atom — the silent degradation to compose-list position (an outcome
//	that routes correctly by name but has no dependency edge) is gone.
//
// (b) EDGE HONOR (F3 — spec §4, "execution order is the topological order
//
//	of the graph"). Resolve executes, per target, in a FIXED phase
//	order: the resolution roll/vs (phaseResolution), then the winning
//	branch's outcomes (phaseBranch), then the unconditional "always"
//	outcomes (phaseEffects) — resolve.go. Targeting is a compile-time
//	constant, produced before any runtime phase (phaseTargeting). A
//	provides->consumes edge from provider P to consumer C is honorable
//	iff the phase at which P makes the provided key's state available is
//	no later than the phase at which C first needs it. buildAndSortDAG
//	rejects any edge that inverts this — e.g. an "always"-outcome atom
//	(phaseEffects) providing a key a branch-outcome atom (phaseBranch)
//	consumes: the topo sort would place the provider first, but the
//	fixed execution order runs the branch outcome earlier, so the
//	declared dependency is unenforceable — rejected like a cycle.
const (
	phaseTargeting  = 0
	phaseResolution = 1
	phaseBranch     = 2
	phaseEffects    = 3
)

// contributionPhase maps a contribution to its runtime execution phase
// (composition validity matrix (b)).
func contributionPhase(c Contribution) int {
	switch c.Kind {
	case "targeting":
		return phaseTargeting
	case "resolution":
		return phaseResolution
	default: // "outcome"
		if c.Branch == "always" {
			return phaseEffects
		}
		return phaseBranch
	}
}

func phaseName(p int) string {
	switch p {
	case phaseTargeting:
		return "targeting"
	case phaseResolution:
		return "resolution"
	case phaseBranch:
		return "branch-outcome"
	default:
		return "effects"
	}
}

// producePhaseForKey returns the phase at which atom makes the provided key
// `key` available (composition validity matrix (b)): a resolution
// contribution whose Key == key makes it available at phaseResolution;
// otherwise the key stands for state the atom's outcome contribution(s)
// produce and is not available until the LATEST of them (conservative — an
// atom-level provides list ties no specific outcome to the key); a
// targeting-only provider produces no runtime state and is available from
// the start (phaseTargeting).
func producePhaseForKey(atom *AtomDef, key string) int {
	for _, c := range atom.Contributes {
		if c.Kind == "resolution" && c.Key == key {
			return phaseResolution
		}
	}
	phase := phaseTargeting
	for _, c := range atom.Contributes {
		if c.Kind == "outcome" {
			if p := contributionPhase(c); p > phase {
				phase = p
			}
		}
	}
	return phase
}

// consumePhaseForAtom returns the earliest phase at which atom could read a
// consumed key — the minimum phase over its contributions (composition
// validity matrix (b)). atom.Contributes is never empty (loadAtoms).
func consumePhaseForAtom(atom *AtomDef) int {
	phase := phaseEffects
	for _, c := range atom.Contributes {
		if p := contributionPhase(c); p < phase {
			phase = p
		}
	}
	return phase
}

// checkAtomContributionKeys enforces the composition validity matrix's
// KEY-VALIDITY rule (a) for one atom: a resolution contribution's key must
// be among the atom's provides; a non-"always" outcome contribution's key
// must be among the atom's consumes. Atom-local (no composition context
// needed), so loadAtoms runs it per atom at decode time. Errors name the
// atom file and the offending contribution's key field.
func checkAtomContributionKeys(path string, provides, consumes []string, contributes []Contribution) error {
	provSet := toSet(provides)
	consSet := toSet(consumes)
	for i, c := range contributes {
		field := fmt.Sprintf("contributes[%d].key", i)
		switch c.Kind {
		case "resolution":
			if !provSet[c.Key] {
				return fieldErr(path, field, fmt.Sprintf("resolution key %q must be among the atom's provides %v (spec §4: every contribution's key refers to a key the atom provides or consumes)", c.Key, provides))
			}
		case "outcome":
			if c.Branch != "always" && c.OutcomeKey != nil && !consSet[*c.OutcomeKey] {
				return fieldErr(path, field, fmt.Sprintf("outcome key %q must be among the atom's consumes %v (spec §4: every contribution's key refers to a key the atom provides or consumes; without it the provides/consumes graph gains no ordering edge and this outcome silently degrades to compose-list position)", *c.OutcomeKey, consumes))
			}
		}
	}
	return nil
}

// buildAndSortDAG validates the composition's provides/consumes graph
// (spec §4: every consumed key provided by exactly one atom, acyclic, and
// every cross-phase edge honorable — composition validity matrix (b)) and
// returns its execution order — Kahn's algorithm, always picking the
// LOWEST not-yet-placed index with zero remaining in-degree, so ties break
// by composition list order deterministically (spec §4: tie order among
// DAG-independent outcomes is deterministic; where those outcomes touch the
// SAME clamped resource it is also semantically meaningful — see
// CompiledPower.BranchOutcomes' MERGE ORDER doc in format.go — so authors
// order such ties deliberately).
func buildAndSortDAG(path string, atomInstances []*AtomDef, names []string) ([]int, error) {
	n := len(atomInstances)

	providerOf := map[string]int{}
	for i, a := range atomInstances {
		for _, k := range a.Provides {
			if prev, dup := providerOf[k]; dup {
				return nil, fieldErr(path, "compose", fmt.Sprintf("key %q is provided by more than one atom in this composition (%q at compose[%d] and %q at compose[%d])", k, names[prev], prev, names[i], i))
			}
			providerOf[k] = i
		}
	}

	adj := make([][]int, n)
	inDeg := make([]int, n)
	for i, a := range atomInstances {
		for _, k := range a.Consumes {
			p, ok := providerOf[k]
			if !ok {
				return nil, fieldErr(path, "compose", fmt.Sprintf("atom %q at compose[%d] consumes key %q, but no atom in this composition provides it", names[i], i, k))
			}
			// Edge-honor (F3, composition validity matrix (b)): reject an
			// edge the fixed branch-then-effects execution order cannot
			// honor — one whose provider makes the key available only in a
			// LATER phase than the consumer needs it (an "always"-outcome
			// provider feeding a branch-outcome consumer, say). The topo
			// sort below would dutifully place the provider first, but
			// Resolve runs the phases in a fixed order regardless, silently
			// inverting the declared dependency — so it is rejected here,
			// like a cycle.
			pp := producePhaseForKey(atomInstances[p], k)
			cp := consumePhaseForAtom(a)
			if pp > cp {
				return nil, fieldErr(path, "compose", fmt.Sprintf("atom %q at compose[%d] provides key %q in the %s phase, but atom %q at compose[%d] consumes it in the earlier %s phase — the fixed execution order (resolution, then branch outcomes, then unconditional effects) runs the consumer before the provider, so this declared dependency cannot be honored (spec §4)", names[p], p, k, phaseName(pp), names[i], i, phaseName(cp)))
			}
			adj[p] = append(adj[p], i)
			inDeg[i]++
		}
	}

	placed := make([]bool, n)
	order := make([]int, 0, n)
	for len(order) < n {
		pick := -1
		for i := 0; i < n; i++ {
			if !placed[i] && inDeg[i] == 0 {
				pick = i
				break
			}
		}
		if pick == -1 {
			return nil, fieldErr(path, "compose", "the provides/consumes graph has a dependency cycle")
		}
		placed[pick] = true
		order = append(order, pick)
		for _, j := range adj[pick] {
			inDeg[j]--
		}
	}
	return order, nil
}

// compileTargeting finds the composition's one targeting contribution and
// resolves its range and max_targets to ints, or keeps the key of a range bound
// to the item (VTT-1093).
func compileTargeting(path string, atomInstances []*AtomDef, intBindings []map[string]int, scope *itemScope) (Targeting, error) {
	found := -1
	var contrib Contribution
	for i, a := range atomInstances {
		for _, c := range a.Contributes {
			if c.Kind != "targeting" {
				continue
			}
			if found != -1 {
				return Targeting{}, fieldErr(path, "compose", fmt.Sprintf("more than one targeting contribution in this composition (compose[%d] and compose[%d]) — exactly one is required", found, i))
			}
			found = i
			contrib = c
		}
	}
	if found == -1 {
		return Targeting{}, fieldErr(path, "compose", "no atom in this composition contributes targeting — every ability needs exactly one")
	}

	rangeFrom, fromItem := scope.reachKey()
	rng := 0
	if !fromItem {
		var err error
		rng, err = resolveIntField(contrib.RangeSrc, intBindings[found])
		if err != nil {
			return Targeting{}, fieldErr(path, fmt.Sprintf("compose[%d]", found), fmt.Sprintf("targeting.range: %v", err))
		}
		if rng < 0 {
			return Targeting{}, fieldErr(path, fmt.Sprintf("compose[%d]", found), "targeting.range must not be negative")
		}
	}
	maxT, err := resolveIntField(contrib.MaxTargetsSrc, intBindings[found])
	if err != nil {
		return Targeting{}, fieldErr(path, fmt.Sprintf("compose[%d]", found), fmt.Sprintf("targeting.max_targets: %v", err))
	}
	if maxT < 1 {
		return Targeting{}, fieldErr(path, fmt.Sprintf("compose[%d]", found), "targeting.max_targets must be at least 1")
	}
	return Targeting{Range: rng, MaxTargets: maxT, RangeFrom: rangeFrom}, nil
}

// resolveIntField resolves a targeting RangeSrc/MaxTargetsSrc value
// (either decimal literal text, or a whole-field "{param}" placeholder —
// see checkIntOrPlaceholderField) to a concrete int using this compose
// entry's int-kind bindings.
func resolveIntField(src string, intBindings map[string]int) (int, error) {
	if placeholderWholeFieldRe.MatchString(src) {
		name := src[1 : len(src)-1]
		v, ok := intBindings[name]
		if !ok {
			return 0, fmt.Errorf("placeholder {%s} does not resolve to an int-kind bound value", name)
		}
		return v, nil
	}
	return strconv.Atoi(src)
}

// compileResolution finds the composition's resolution contribution, if
// any (spec §4: at most one), splices bindings into its roll/vs templates,
// and parses + position-validates the result. RollSrc/VsSrc (Task 3) are
// set to the same fully-substituted text (rollSub/vsSub) Roll/Vs are
// parsed from — v2's testimony text is its post-splice source, unlike a
// v1-adapted ability's (see CompiledResolution's doc comment).
func compileResolution(path string, atomInstances []*AtomDef, textBindings []map[string]string, types map[string]string, scope *itemScope) (resolution *CompiledResolution, key string, err error) {
	found := -1
	var contrib Contribution
	for i, a := range atomInstances {
		for _, c := range a.Contributes {
			if c.Kind != "resolution" {
				continue
			}
			if found != -1 {
				return nil, "", fieldErr(path, "compose", fmt.Sprintf("more than one resolution contribution in this composition (compose[%d] and compose[%d]) — v2.0 allows at most one resolution per composition", found, i))
			}
			found = i
			contrib = c
		}
	}
	if found == -1 {
		return nil, "", nil
	}

	rollSub := substTemplate(contrib.RollSrc, textBindings[found])
	vsSub := substTemplate(contrib.VsSrc, textBindings[found])

	rollExpr, rerr := compileTwoActorExpr(path, fmt.Sprintf("compose[%d].resolution.roll", found), rollSub, types, scope)
	if rerr != nil {
		return nil, "", rerr
	}
	vsExpr, verr := compileTwoActorExpr(path, fmt.Sprintf("compose[%d].resolution.vs", found), vsSub, types, scope)
	if verr != nil {
		return nil, "", verr
	}

	return &CompiledResolution{
		Roll: rollExpr, RollSrc: rollSub,
		Vs: vsExpr, VsSrc: vsSub,
		Branches: contrib.Branches,
	}, contrib.Key, nil
}

// compileEffects splices bindings into and validates one outcome
// contribution's effect templates, producing v1-shaped Outcomes.
func compileEffects(path string, atomIdx, contribIdx int, templates []EffectTemplate, bindings map[string]string, rs *Ruleset, types map[string]string, scope *itemScope) ([]Outcome, error) {
	out := make([]Outcome, 0, len(templates))
	for ei, t := range templates {
		field := fmt.Sprintf("compose[%d].contributes[%d].effects[%d]", atomIdx, contribIdx, ei)
		switch t.Kind {
		case OutcomeResourceChange:
			resourceName := substTemplate(t.ResourceSrc, bindings)
			if err := checkPropertyRef(path, field+".resource_change.resource", resourceName, PropertyResource, types); err != nil {
				return nil, err
			}
			deltaSub := substTemplate(t.DeltaExprSrc, bindings)
			deltaExpr, err := compileTwoActorExpr(path, field+".resource_change.delta_expr", deltaSub, types, scope)
			if err != nil {
				return nil, err
			}
			out = append(out, Outcome{
				Kind: OutcomeResourceChange,
				ResourceChange: &ResourceChangeOutcome{
					Resource: resourceName, DeltaExpr: deltaExpr, DeltaExprSrc: deltaSub,
				},
			})

		case OutcomeApplyCondition:
			id := substTemplate(t.ApplyConditionSrc, bindings)
			if _, ok := rs.Conditions[id]; !ok {
				return nil, fieldErr(path, field+".apply_condition.id", fmt.Sprintf("references undeclared condition %q", id))
			}
			out = append(out, Outcome{Kind: OutcomeApplyCondition, ApplyCondition: &ApplyConditionOutcome{ID: id}})

		case OutcomeRemoveCondition:
			id := substTemplate(t.RemoveConditionSrc, bindings)
			if _, ok := rs.Conditions[id]; !ok {
				return nil, fieldErr(path, field+".remove_condition.id", fmt.Sprintf("references undeclared condition %q", id))
			}
			out = append(out, Outcome{Kind: OutcomeRemoveCondition, RemoveCondition: &RemoveConditionOutcome{ID: id}})
		}
	}
	return out, nil
}

// substTemplate replaces each "{name}" in raw with bindings[name]. Its output
// is injection-safe only while these load rules hold: an expr binding parses
// whole and is spliced parenthesized (bindAtom); a name binding is one IDENT
// (bindName); no placeholder sits directly between a sigil and its '.'
// (checkNoScopePositionPlaceholder); no property key or condition id is a
// scope word (reservedScopeWords). TestCompileHygienicSplice pins the splice.
func substTemplate(raw string, bindings map[string]string) string {
	return placeholderRe.ReplaceAllStringFunc(raw, func(m string) string {
		name := m[1 : len(m)-1]
		if v, ok := bindings[name]; ok {
			return v
		}
		// Unreachable given loadAtoms' checkPlaceholders (every placeholder
		// in an atom's templates is validated against its declared params)
		// and bindAtom (every declared param is validated bound) running
		// before this is ever called — left as a visible no-op rather than
		// a panic so a future bug here fails a parse/cross-ref check loudly
		// downstream instead of crashing Load.
		return m
	})
}

// compileTwoActorExpr parses a fully-substituted resolution roll/vs or
// outcome delta_expr and checks it for a two-actor position: every ref
// carries a scope, an item ref fits the ability's item (VTT-1083, VTT-1084),
// and any other '@' ref names a number property and a '#' ref a resource one.
func compileTwoActorExpr(path, field, substituted string, types map[string]string, scope *itemScope) (*Expr, error) {
	e, err := Parse(substituted)
	if err != nil {
		return nil, fieldErr(path, field, err.Error())
	}
	for _, r := range e.ScopedRefs() {
		if r.Scope == ScopeNone {
			return nil, fieldErr(path, field, fmt.Sprintf("bare reference %c%s not allowed here: this is a two-actor position, write %c%s.%s or %c%s.%s", r.Sigil, r.Name, r.Sigil, scopeName(ScopeCaster), r.Name, r.Sigil, scopeName(ScopeTarget), r.Name))
		}
		if r.Scope == ScopeItem {
			if err := scope.read(path, field, r); err != nil {
				return nil, err
			}
			continue
		}
		want := PropertyNumber
		if r.Sigil == '#' {
			want = PropertyResource
		}
		if err := checkPropertyRef(path, field, r.Name, want, types); err != nil {
			return nil, err
		}
	}
	return e, nil
}

// itemScope is what an ability that draws an item may read of it, and each
// read, in order, that checkItemEntries holds every entry of its form to.
type itemScope struct {
	path  string
	item  *AbilityItem
	keys  []string
	reads []itemRead
}

type itemRead struct {
	field, key string
	reach      bool
}

// itemScopeOf refuses an ability's item in VTT-1082's order, or answers what
// the ability may read of it.
func itemScopeOf(rs *Ruleset, path string, it *AbilityItem) (*itemScope, error) {
	// Keep these refusals ifs, never a switch (tools/mutation-scope.md).
	if it.Place == "" {
		return nil, fieldErr(path, "item.place", "must not be empty")
	}
	p := rs.Place(it.Place)
	if p == nil {
		return nil, fieldErr(path, "item.place", fmt.Sprintf("names place %q, which the ruleset does not declare", it.Place))
	}
	if p.Abilities {
		return nil, fieldErr(path, "item.place", fmt.Sprintf("names place %q, which holds abilities", it.Place))
	}
	if it.Form == "" {
		return nil, fieldErr(path, "item.form", "must not be empty")
	}
	if !slices.Contains(p.Forms, it.Form) {
		return nil, fieldErr(path, "item.form", fmt.Sprintf("names form %q, which place %q does not hold", it.Form, p.Key))
	}
	s := &itemScope{path: path, item: it}
	for _, f := range rs.Forms {
		if f.Key == it.Form {
			s.keys = f.Properties
		}
	}
	return s, nil
}

func (s *itemScope) abilityItem() *AbilityItem {
	if s == nil {
		return nil
	}
	return s.item
}

func (s *itemScope) read(path, field string, r ScopedRef) error {
	shown := string(r.Sigil) + "item." + r.Name
	if s == nil {
		return fieldErr(path, field, fmt.Sprintf("reads %s, and the ability names no item", shown))
	}
	if r.Sigil == '#' {
		return fieldErr(path, field, fmt.Sprintf("reads %s, and an item holds number values only", shown))
	}
	if !slices.Contains(s.keys, r.Name) {
		return fieldErr(path, field, fmt.Sprintf("reads %s, which form %q does not list", shown, s.item.Form))
	}
	s.reads = append(s.reads, itemRead{field: field, key: r.Name})
	return nil
}

// itemReachKey answers the key of an int-kind binding written "@item.<key>",
// which may bind a reach to the item (VTT-1093).
func itemReachKey(raw json.RawMessage) (string, bool) {
	var written string
	if json.Unmarshal(raw, &written) != nil {
		return "", false
	}
	key, ok := strings.CutPrefix(written, "@item.")
	return key, ok && isValidIdentName(key)
}

// bindReach refuses a reach bound to the item in VTT-1093's order, or keeps it.
func (s *itemScope) bindReach(path, field, key string, atom *AtomDef, param string) error {
	shown := "@item." + key
	if s == nil {
		return fieldErr(path, field, fmt.Sprintf("binds %s, and the ability names no item", shown))
	}
	if !slices.Contains(s.keys, key) {
		return fieldErr(path, field, fmt.Sprintf("binds %s, which form %q does not list", shown, s.item.Form))
	}
	named, uses := placeholderUses(atom, param)
	if !named {
		return fieldErr(path, field, fmt.Sprintf("binds %s, and only the param that atom %q's targeting range names may", shown, atom.ID))
	}
	if uses > 1 {
		return fieldErr(path, field, fmt.Sprintf("binds %s, and atom %q reads %q in another field too", shown, atom.ID, param))
	}
	s.reads = append(s.reads, itemRead{field: field, key: key, reach: true})
	return nil
}

// placeholderUses answers whether a targeting range of atom is param's whole
// placeholder, and how many placeholders of param its templates hold
// (VTT-1093).
func placeholderUses(atom *AtomDef, param string) (named bool, uses int) {
	for _, c := range atom.Contributes {
		if c.RangeSrc == "{"+param+"}" {
			named = true
		}
		srcs := []string{c.RangeSrc, c.MaxTargetsSrc, c.RollSrc, c.VsSrc}
		for _, e := range c.Effects {
			srcs = append(srcs, e.ResourceSrc, e.DeltaExprSrc, e.ApplyConditionSrc, e.RemoveConditionSrc)
		}
		for _, src := range srcs {
			for _, m := range placeholderRe.FindAllStringSubmatch(src, -1) {
				if m[1] == param {
					uses++
				}
			}
		}
	}
	return named, uses
}

// Keep the first reach: compileTargeting refuses a second targeting
// contribution before it asks, so at most one is kept (VTT-1093).
func (s *itemScope) reachKey() (string, bool) {
	if s == nil {
		return "", false
	}
	for _, r := range s.reads {
		if r.reach {
			return r.key, true
		}
	}
	return "", false
}

// checkItemEntries refuses an ability drawing an item of a form no catalogue
// entry has, then an entry of that form holding no value for a key it reads or
// a negative one for its reach, abilities and entries in id order (VTT-1087,
// VTT-1088, VTT-1094).
func checkItemEntries(catalogue map[string]*Entry, scopes map[string]*itemScope) error {
	ids := slices.Sorted(maps.Keys(catalogue))
	for _, id := range slices.Sorted(maps.Keys(scopes)) {
		s := scopes[id]
		var entries []*Entry
		for _, eid := range ids {
			if catalogue[eid].Form == s.item.Form {
				entries = append(entries, catalogue[eid])
			}
		}
		if len(entries) == 0 {
			return fieldErr(s.path, "item.form", fmt.Sprintf("names form %q, which no catalogue entry has", s.item.Form))
		}
		for _, e := range entries {
			if err := s.fits(e); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *itemScope) fits(e *Entry) error {
	for _, r := range s.reads {
		v, held := e.Values[r.key]
		if !held {
			return fieldErr(s.path, r.field, fmt.Sprintf("reads @item.%s, and entry %q of form %q holds no value for it", r.key, e.ID, e.Form))
		}
		if r.reach && v < 0 {
			return fieldErr(s.path, r.field, fmt.Sprintf("binds @item.%s as the reach, and entry %q of form %q holds %d for it: a reach must not be negative", r.key, e.ID, e.Form, v))
		}
	}
	return nil
}
