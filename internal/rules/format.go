// Package rules is the ONE generic interpreter for ruleset data (spec
// pillar P2: rules as declarative data). It knows properties, abilities and
// conditions only as generic named concepts — no game-system word (a
// specific stat name, a specific condition name) appears anywhere in this
// package; those live exclusively in rulesets/*/*.json content, loaded at
// runtime by Load.
//
// A Ruleset is a directory (rulesets/<id>/) of JSON files plus a guide.md;
// Load reads, strictly decodes, and fully validates one (schemas,
// cross-references, and every expression's grammar — see load.go). Resolve
// (Task 5) is the pure function that executes a UseAbility command against
// a loaded Ruleset and an engine.State snapshot.
package rules

// Ruleset is one fully-loaded, fully-validated rules library.
type Ruleset struct {
	ID            string
	Name          string
	FormatVersion string

	// Version is the version the ruleset declares, as written (VTT-970).
	Version string

	// AimByTeam is whether the ruleset sorts aim by team (SPEC-031).
	AimByTeam bool

	// Properties is every property the ruleset declares, in its order;
	// Load refuses a key declared twice (VTT-612).
	Properties []Property

	// DerivedOrder is every derived property's key, each after every derived
	// key it reads, or nil when the ruleset declares none (VTT-1211). Set it
	// on a Ruleset built by hand: Derived answers a keyless zero for a
	// derived property it lacks.
	DerivedOrder []string

	// Sheet is how a character's sheet is laid out, in the order declared,
	// or nil when the ruleset declares none (VTT-824).
	Sheet []SheetPage

	// FreeUsageName is the ruleset's name for free usage, or none (VTT-856).
	FreeUsageName string

	// Forms is every form the ruleset declares, in its order, or nil (VTT-993).
	Forms []Form

	// Places is every place the ruleset declares, in its order, or nil (VTT-1015).
	Places []Place

	// Catalogue is every entry of catalogue/, keyed by its id (VTT-997).
	Catalogue map[string]*Entry

	// Conditions is keyed by its declared id. Load rejects duplicate ids
	// (within and across files) before the map is populated, so every
	// entry here is unique by construction.
	Conditions map[string]*Condition

	// Guide is the raw contents of guide.md — LLM affordances served
	// verbatim (spec §4), not parsed or validated by this package.
	Guide string

	// Atoms holds every format-v2 ruleset-authored atom, keyed by its
	// declared id (spec §4, sub-project 5c). Compile-time input only —
	// Resolve (Task 5) never sees atoms, it executes Compiled powers
	// exclusively (spec §6). Exposed
	// for conformance/debug introspection (spec §6's "/power-debug"
	// lesson): the atoms a power was flattened FROM, alongside the
	// flattened form itself in Compiled.
	Atoms map[string]*AtomDef

	// Compiled holds every ability's flattened execution form, keyed by
	// ability id — populated by Load itself: a composition compiles via
	// compile.go's atom-graph flattening (spec §6) into the small
	// declarative execution shape Resolve runs (spec pillar "Resolve
	// executes CompiledPower through ONE code path"). Resolve reads Compiled
	// ONLY — it never sees an atom graph directly. Always non-nil after a
	// successful Load.
	Compiled map[string]*CompiledPower
}

// AtomDef is one ruleset-authored atomic statement (format v2, spec §4): a
// named, parameterized fragment of an ability's execution, contributing
// targeting/resolution/outcome pieces to whatever composition(s) include
// it. The SAME atom may be composed by many abilities, each supplying its
// own param bindings — an atom's Contributes fields are therefore raw
// templates (may contain "{param}" placeholders), never a parsed *Expr;
// only a composition's compile step (compile.go), which has concrete
// bindings, produces parsed/evaluable expressions. See Contribution.
type AtomDef struct {
	ID          string
	Params      []ParamDef
	Provides    []string
	Consumes    []string
	Contributes []Contribution

	// sourcePath is the atoms/*.json file this atom was decoded from, so
	// cross-reference and compile errors discovered after decoding name the
	// real file rather than guessing one from the atom id.
	sourcePath string
}

// ParamDef declares one parameter an atom's templates reference as
// "{name}". Kind int or expr is a value, spliced in parenthesized; kind
// number, resource or condition is a name, substituted bare into a ref's
// name segment or a name field and checked against the properties of that
// type or the declared condition ids (VTT-614).
type ParamDef struct {
	Name string
	Kind string
}

// Contribution is one piece an atom contributes to its composition's
// flattened execution form (spec §4). Only the fields belonging to Kind
// are populated (mirrors Outcome/Usage's oneof-by-Kind pattern elsewhere
// in this package). All *Src string fields are RAW template text — they
// may contain "{param}" placeholders and are not parsed until a
// composition's compile step substitutes concrete bindings (compile.go).
type Contribution struct {
	// Kind is "targeting", "resolution", or "outcome" (spec §4's closed
	// contribution-kind vocabulary).
	Kind string

	// --- Kind == "targeting" (exactly one required per composition) ---
	//
	// RangeSrc and MaxTargetsSrc are a literal integer or a whole-field
	// "{param}" naming an int-kind param; a range whose param the ability
	// binds to "@item.<key>" compiles to Targeting.RangeFrom (VTT-1093).
	RangeSrc      string
	MaxTargetsSrc string

	// --- Kind == "resolution" (at most one per composition, spec §4) ---
	//
	// Key is the provided/consumed graph key this resolution is filed
	// under (normally one of the owning atom's own Provides entries).
	// RollSrc/VsSrc are two-actor-position expression templates. Branches
	// is [ge-label, lt-label]: the roll total >= Vs selects Branches[0],
	// else Branches[1].
	Key      string
	RollSrc  string
	VsSrc    string
	Branches [2]string

	// --- Kind == "outcome" ---
	//
	// OutcomeKey names the resolution (by its Key) this outcome is
	// conditioned on; nil exactly when Branch == "always" (an
	// unconditional effect-phase outcome — spec §4). Branch is either
	// "always" or one of that resolution's two Branches labels. Effects
	// is the outcome-list shape, as raw templates.
	OutcomeKey *string
	Branch     string
	Effects    []EffectTemplate
}

// EffectTemplate is one atom-contributed outcome effect, in raw
// (unsubstituted) template form — the raw-template analogue of
// Outcome/ResourceChangeOutcome/ApplyConditionOutcome/
// RemoveConditionOutcome, before a composition's concrete param bindings
// turn it into a real Outcome. Exactly one of the three template groups is
// populated, per Kind — matching OutcomeKind's three cases.
type EffectTemplate struct {
	Kind OutcomeKind

	// Kind == OutcomeResourceChange
	ResourceSrc  string // name field; NAME-kind placeholder substitution only
	DeltaExprSrc string // two-actor-position expression template

	// Kind == OutcomeApplyCondition
	ApplyConditionSrc string // name field; NAME-kind placeholder substitution only

	// Kind == OutcomeRemoveCondition
	RemoveConditionSrc string // name field; NAME-kind placeholder substitution only
}

// CompiledPower is one composition ability flattened to the small
// declarative execution form 5a proved (spec §6): the same shape
// Resolve (Task 5) already knows how to run, plus branch labels and a
// vs-expression. Resolve executes CompiledPowers ONLY — it never sees
// AtomDef/Contribution.
type CompiledPower struct {
	ID, Name string
	// Description is the ruleset's words for the ability, or none (VTT-847).
	Description string

	Usage     Usage
	Targeting Targeting
	// Item is the item the ability is used with, or nil when it draws none
	// (VTT-1082).
	Item *AbilityItem

	// Resolution is nil for a non-attack composition (no resolution
	// contribution at all — a composition needs no resolution atom to be
	// valid, spec §4).
	Resolution *CompiledResolution

	// BranchOutcomes is aligned with Resolution.Branches:
	// BranchOutcomes[0] runs when the roll selects Branches[0],
	// BranchOutcomes[1] when it selects Branches[1]. Zero-valued (both
	// nil) when Resolution is nil.
	//
	// MERGE ORDER (when more than one outcome contribution targets the
	// SAME branch, e.g. two independent atoms both reacting to a "hit"):
	// entries appear in the graph's topological execution order (compile.
	// go's buildAndSortDAG) — the same order every other cross-atom effect
	// in this composition runs in. Two atoms that are mutual non-
	// dependents (neither provides a key the other consumes — an
	// in-degree-0 TIE at the point both become ready) are ordered by their
	// position in the composition's own "compose" list, lower index first.
	//
	// This tie order is deterministic AND, when the tied outcomes touch the
	// SAME clamped resource, semantically MEANINGFUL — not merely a
	// reproducibility detail (finding F4 corrected the earlier "never
	// load-bearing for correctness" claim). Resource changes clamp at floor
	// 0 / cap max (applyDelta, resolve.go), which makes same-resource
	// deltas NON-commutative: a [drain, gain] order and a [gain, drain]
	// order over one resource can yield different final values (the review's
	// probe: final 5 vs 0). The compose-list order among DAG-independent
	// same-branch, same-resource outcomes is therefore an authoring choice
	// the author makes deliberately, and goldens pin it. (Spec §2 guarantee
	// 4 / §4's "never load-bearing" wording is corrected in the merge-gate
	// amendment bundle; see the fix-wave report.) TestLoadValidV2Fixture's
	// "tag-team" case and TestCompileDeterministic (compile_test.go) both
	// exercise this exact tie shape.
	BranchOutcomes [2][]Outcome

	// Effects are the composition's unconditional ("always") outcomes —
	// always run, attack or not.
	Effects []Outcome
}

// CompiledResolution is a composition's single resolution contribution,
// flattened: Roll and Vs are fully substituted, parsed, two-actor-position
// expressions (spec §7: evaluated via EvalScoped); Branches carries the
// [ge-label, lt-label] pair verbatim into testimony (AbilityUsed.
// outcome_summary speaks the ruleset's own words).
//
// RollSrc/VsSrc are the DISPLAY text Resolve records onto
// AbilityUsed.rolls[].expression when Roll/Vs actually rolls dice: the
// fully-substituted, POST-SPLICE source text Roll/Vs were parsed from —
// exactly what Roll.String()/Vs.String() would return — kept as an explicit
// field so testimony code reads the recorded expression without re-
// stringifying the AST.
type CompiledResolution struct {
	Roll, Vs       *Expr
	RollSrc, VsSrc string
	Branches       [2]string
}

// The property types the engine runs (VTT-1207).
const (
	PropertyNumber   = "number"
	PropertyResource = "resource"
	PropertyDerived  = "derived"
)

// Property is one value a ruleset's actors carry, named in the table's words.
type Property struct {
	Key         string
	Type        string
	Name        string
	Description string

	// Resource is set exactly when Type is PropertyResource.
	Resource *ResourceDef
	// Parts is set exactly when Type is PropertyDerived, in the order the
	// manifest writes them (VTT-1166).
	Parts []Part
}

// Part is one named expression of a derived property.
type Part struct {
	Name          string
	Expression    *Expr
	ExpressionSrc string
}

// Property returns the property rs declares under key, or nil.
func (rs *Ruleset) Property(key string) *Property {
	for i := range rs.Properties {
		if rs.Properties[i].Key == key {
			return &rs.Properties[i]
		}
	}
	return nil
}

// ResourceDef is what a resource property carries beyond its words.
// DefaultMaxExpr is nil when the manifest omits default_max_expr.
type ResourceDef struct {
	DefaultMaxExpr    *Expr
	DefaultMaxExprSrc string
	Thresholds        []Threshold
}

// Threshold fires apply_condition when When evaluates non-zero (true) and
// the actor's Conditions doesn't already carry it; when RemoveWhenFalse is
// set, it also removes apply_condition once When evaluates zero (false).
// Evaluated by Resolve (Task 5) after a resource's value changes, against
// the owning actor's attrs/resources via Eval — When has no comparison
// operators of its own (the grammar is arithmetic-only, see expr.go); a
// ruleset expresses "at or below" thresholds by choosing an expression
// that itself evaluates to zero exactly at the boundary.
type Threshold struct {
	When            *Expr
	WhenSrc         string
	ApplyCondition  string
	RemoveWhenFalse bool
}

// Usage is a oneof: exactly one of AtWill or Limited is set. JSON encodes
// this as either the bare string "at_will" or an object {"limited": {...}}
// — see (*Usage).UnmarshalJSON in load.go.
type Usage struct {
	AtWill  bool
	Limited *LimitedUsage
}

// SheetPage is one named page of a ruleset's sheet.
type SheetPage struct {
	Name     string
	Sections []SheetSection
}

// SheetSection is one named section of a sheet's page, showing exactly one
// of Values, Conditions, Abilities and Places (VTT-1019).
type SheetSection struct {
	Name string
	// Values is property keys, in the order the section shows them.
	Values     []string
	Conditions bool
	Abilities  []ShownUsage
	// Places is place keys, in the order the section shows them.
	Places []string
}

// Form is a kind of catalogue entry, with the number properties its entries
// carry as keys, in the order it lists them (VTT-993).
type Form struct {
	Key, Name, Description string
	Properties             []string
}

// Place is where a sheet holds references to abilities when Abilities, else to
// entries of the forms it lists, each once unless Copies, in one of States when
// it names any (VTT-1015, VTT-1076).
type Place struct {
	Key, Name, Description string
	Forms                  []string
	Abilities              bool
	Copies                 bool
	States                 []string
}

// Place returns the place rs declares under key, or nil.
func (rs *Ruleset) Place(key string) *Place {
	for i := range rs.Places {
		if rs.Places[i].Key == key {
			return &rs.Places[i]
		}
	}
	return nil
}

// Entry is one thing a ruleset's catalogue holds, of the form Form (VTT-997).
type Entry struct {
	ID, Name, Description, Form string
	// Values holds the entry's own values over those its extends gives it, and
	// no key for a property neither sets (VTT-1000, VTT-1002).
	Values map[string]int
}

// ShownUsage picks the abilities a section shows: those used at will, or
// those that spend Resource.
type ShownUsage struct {
	AtWill   bool
	Resource string
}

// LimitedUsage names the resource an ability's use spends, and how much.
type LimitedUsage struct {
	Resource string
	Cost     int
}

// Targeting bounds how an ability may be aimed: Range in grid cells
// (Chebyshev distance, resolved by Task 5) and MaxTargets, the largest
// number of targets one use may name.
type Targeting struct {
	Range      int
	MaxTargets int
	// RangeFrom is the key of the item's value that is the reach, in place of
	// Range, or none (VTT-1093).
	RangeFrom string
	// AimAt is in relationOrder, and none without the rule (VTT-1297).
	AimAt []Relation
}

// AbilityItem is the place an ability draws its item from and the form that
// item is of (VTT-1082).
type AbilityItem struct {
	Place, Form string
}

// OutcomeKind tags which of Outcome's three fields is populated.
type OutcomeKind int

const (
	OutcomeResourceChange OutcomeKind = iota
	OutcomeApplyCondition
	OutcomeRemoveCondition
)

// Outcome is one step of an ability's hit/miss/effect list: exactly one of
// ResourceChange, ApplyCondition, or RemoveCondition is set, matching Kind.
type Outcome struct {
	Kind            OutcomeKind
	ResourceChange  *ResourceChangeOutcome
	ApplyCondition  *ApplyConditionOutcome
	RemoveCondition *RemoveConditionOutcome
}

// ResourceChangeOutcome adjusts a named resource by DeltaExpr (which may be
// negative, e.g. a cost, or positive, e.g. a gain).
type ResourceChangeOutcome struct {
	Resource     string
	DeltaExpr    *Expr
	DeltaExprSrc string
}

// ApplyConditionOutcome names a condition to apply to the outcome's target.
type ApplyConditionOutcome struct {
	ID string
}

// RemoveConditionOutcome names a condition to remove from the outcome's
// target.
type RemoveConditionOutcome struct {
	ID string
}

// Condition is a named marker a ruleset's abilities can apply or remove.
// Conditions carry no mechanical effect of their own (engine.
// ActorCondition doc, ruleset-interpreter spec §4) — they are DM-narrated
// bookkeeping the platform tracks structurally only.
type Condition struct {
	ID          string
	Name        string
	Description string
}
