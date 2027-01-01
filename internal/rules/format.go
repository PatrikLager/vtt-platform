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

import "encoding/json"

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

	// Forms is every form the ruleset declares, in its order, or nil (VTT-1527).
	Forms []Form

	// Places is every place the ruleset declares, in its order, or nil (VTT-1528).
	Places []Place

	// Catalogue is every entry of catalogue/, keyed by its id (VTT-997).
	Catalogue map[string]*Entry

	Charts map[string]*Chart

	// Conditions is keyed by its declared id. Load rejects duplicate ids
	// (within and across files) before the map is populated, so every
	// entry here is unique by construction.
	Conditions map[string]*Condition

	// Guide is the raw contents of guide.md — LLM affordances served
	// verbatim (spec §4), not parsed or validated by this package.
	Guide string

	// Compiled is every ability as a use runs it, keyed by its id; Load
	// always sets it.
	Compiled map[string]*CompiledPower
}

// CompiledPower is one ability as a use runs it.
type CompiledPower struct {
	ID, Name string
	// Description is the ruleset's words for the ability, or none (VTT-847).
	Description string

	Usage     Usage
	Targeting Targeting
	// Item is the item the ability is used with, or nil when it draws none
	// (VTT-1082).
	Item *AbilityItem
	// Noticed is whether the target notices a use in which another than it
	// chooses an item from its sheet, or nil for an ability with none (VTT-1510).
	Noticed *bool

	// Procedure is the steps a use of the ability runs, in order (VTT-1317).
	Procedure []Step
}

// The property types the engine runs (VTT-1404).
const (
	PropertyNumber   = "number"
	PropertyResource = "resource"
	PropertyDerived  = "derived"
	PropertyCategory = "category"
)

// CategoryValue is one value of a category property.
type CategoryValue struct {
	Key, Name string
}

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
	// Ordered and Values are set exactly when Type is PropertyCategory, the
	// values in the order the manifest writes them (VTT-1405).
	Ordered bool
	Values  []CategoryValue
	// Per is the key of the category a number is written per value of, or
	// none (VTT-1408).
	Per string
}

// place answers where word stands among p's values, or -1.
func (p *Property) place(word string) int {
	for i, v := range p.Values {
		if v.Key == word {
			return i
		}
	}
	return -1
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
	DefaultMaxExpr     *Expr
	DefaultMaxExprSrc  string
	Thresholds         []Threshold
	Buffer, SpillsInto string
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

// Usage is a oneof: exactly one of AtWill, Limited and Tally is set.
type Usage struct {
	AtWill  bool
	Limited *LimitedUsage
	Tally   *TallyUsage
}

// TallyUsage is what a use takes of its item's tally (VTT-1499).
type TallyUsage struct{ Cost int }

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

// Form is a kind of catalogue entry, with the number and category properties
// its entries carry as keys, in the order it lists them (VTT-1527, VTT-1407).
type Form struct {
	Key, Name, Description string
	Properties             []string
	// Tally names the number each item of the form holds, nil when it holds none.
	Tally *FormTally
}

type FormTally struct{ Name, Description string }

// Place is where a sheet holds references to abilities when Abilities, else to
// entries of the forms it lists, each once unless Copies, in one of States when
// it names any (VTT-1528, VTT-1076).
type Place struct {
	Key, Name, Description string
	Forms                  []string
	Abilities              bool
	Copies                 bool
	States                 []string
	// OthersMayChoose is false where Abilities, which no file may state (VTT-1504).
	OthersMayChoose bool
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
	// Categories holds the value of each category property the entry carries,
	// and PerValue each number written per value of a category, under each
	// value's key; extends gives a key of either whole (VTT-1408).
	Categories map[string]string
	PerValue   map[string]map[string]int
}

// Chart is one file under charts/: one or two keys, and for every combination
// of their values one answer (VTT-1432).
type Chart struct {
	ID, Name, Description string
	// Visibility is ChartSeen or ChartDM: who reads the rows.
	Visibility string
	Keys       []ChartKey
	// Word is whether an answer holds a word, Numbers the names of its numbers.
	Word    bool
	Numbers []string
	// Labels is every word an answer holds, in the order first written.
	Labels []string
	// RowsWritten is served as it stands: never write to it.
	RowsWritten []json.RawMessage

	rows chartRows
}

// The words a chart states its visibility in (VTT-1432).
const (
	ChartSeen = "seen"
	ChartDM   = "dm"
)

// ChartKey is one key of a chart: a number when Number, the category
// property Category when it names one, and else one of Words.
type ChartKey struct {
	Name     string
	Number   bool
	Category string
	Words    []string
}

// KeyValue is what a lookup gives a chart's key: Number, or Word for any other.
type KeyValue struct {
	Number int
	Word   string
}

// Answer is a chart's answer: its word, and numbers as Chart.Numbers has them.
type Answer struct {
	Word    string
	Numbers []int
}

// ShownUsage picks the abilities a section shows: those used at will, those
// that spend their item's Tally, or those that spend Resource.
type ShownUsage struct {
	AtWill   bool
	Tally    bool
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
	// Range, or none (VTT-1348).
	RangeFrom string
	// AimAt is in relationOrder, and none without the rule (VTT-1297).
	AimAt []Relation
}

// AbilityItem is the place an ability draws its item from and the form that
// item is of (VTT-1082).
type AbilityItem struct {
	Place, Form string
}

// Condition is a named marker a ruleset's abilities can apply or remove; it
// has no effect of its own.
type Condition struct {
	ID          string
	Name        string
	Description string
}

// Step is one step of a procedure: one of the eleven types below, and no other.
type Step interface {
	run(r *resolveState) error
	reads(into *[]Read)
}

// Read is one expression of a procedure, with the words of the step it
// stands in, as a refusal of a use names that step.
type Read struct {
	Where string
	Expr  *Expr
}

// Reads is every expression p's procedure holds, each arm's and each called
// procedure's among them, in the order written.
func (p *CompiledPower) Reads() []Read {
	var out []Read
	readsOf(p.Procedure, &out)
	return out
}

func readsOf(steps []Step, into *[]Read) {
	for _, s := range steps {
		s.reads(into)
	}
}

// RollStep rolls Roll, records it, and binds its total to As (VTT-1340).
type RollStep struct {
	Roll *Expr
	As   string
}

// LetStep binds the value of Let, which holds no die, to As (VTT-1342).
type LetStep struct {
	Let *Expr
	As  string
}

// The comparisons a CompareStep's Is names (VTT-1336).
const (
	AtLeast  = "at_least"
	MoreThan = "more_than"
	AtMost   = "at_most"
	LessThan = "less_than"
	Equal    = "equal"
)

// CompareStep binds to As the label Then when the number Compare names is Is
// to Against, and Else otherwise (VTT-1336). Comparing a category (VTT-1409),
// Compare is the read as written, Against is nil, and Scope, Category and
// Value are whose it reads, the property's key and the value compared with.
type CompareStep struct {
	Compare, Is string
	Against     *Expr
	Then, Else  string
	As          string

	Scope           Scope
	Category, Value string
}

// LookupStep looks Chart up by Keys, one for each key of the chart in the
// chart's order, and binds the answer's word to Word, a label, and each
// number Numbers names to the name it holds for it (VTT-1416).
type LookupStep struct {
	Chart   string
	Keys    []LookupKey
	Word    string
	Numbers map[string]string
}

// LookupKey is what a lookup step gives the chart's key Name: Number, or
// Category, one '~' read, or Label, the name of a bound label.
type LookupKey struct {
	Name     string
	Number   *Expr
	Category *Expr
	Label    string
}

// Band is the numbers up to UpTo, under Label.
type Band struct {
	UpTo  int
	Label string
}

// BandsStep binds to As the label of the first of Bands, ascending, that the
// number Of names falls in, and Last above them all (VTT-1337).
type BandsStep struct {
	Bands []Band
	Last  string
	Of    string
	As    string
}

// OutcomeStep states the result of the lap's target: the label Outcome names
// and the number From names (VTT-1341).
type OutcomeStep struct {
	Outcome, From string
}

// The effects an EffectStep's Effect names.
const (
	EffectResourceChange  = "resource_change"
	EffectApplyCondition  = "apply_condition"
	EffectRemoveCondition = "remove_condition"
)

// EffectStep changes Resource by By, applies or removes Condition, or adds an
// item of Entry with Tally, on the caster or the lap's target, as On says; or
// changes, moves to To or removes the item Item names (VTT-1500, VTT-1501).
type EffectStep struct {
	Effect    string
	Resource  string
	By        *Expr
	Condition string
	On        Scope

	Item, Place, State, Entry string
	To                        Scope
	Tally                     *Expr
}

// Arm is the steps a BranchStep runs when its name holds Label.
type Arm struct {
	Label string
	Steps []Step
}

// BranchStep runs the arm of the label the name Branch holds, and no other.
type BranchStep struct {
	Branch string
	Arms   []Arm
}

// What an EachStep's Each names.
const (
	EachTarget = "target"
	EachCount  = "count"
	EachChosen = "chosen"
)

// EachStep runs Steps once per target of the use, in its order, or the value
// of Times times, which is refused above Ceiling (VTT-1338), or for the
// target the name From holds, when one was chosen.
type EachStep struct {
	Each    string
	From    string
	Times   *Expr
	Ceiling int
	Steps   []Step
}

// InputStep asks Ask a Question of the kind Input, and binds the reply to As,
// or to the Label of each option of a several (VTT-1503).
type InputStep struct {
	Input, Ask, Question, As string
	Options                  []InputOption
	Budget, AtLeast, AtMost  *Expr

	// None and NoneNumber are what is bound when nothing is offered, when the
	// input can offer nothing (VTT-1446).
	None       string
	NoneNumber *int32

	// Range, or the item's value RangeFrom, is counted from the caster.
	Range     int
	RangeFrom string
	Among     string
	AimAt     []Relation

	// Sheet is whose items are offered, those in Places whose form is in Forms,
	// or of any form when Forms is empty (VTT-1505).
	Sheet  Scope
	Places []string
	Forms  []string
}

// InputOption is one option of an input, offered when If holds or is nil.
type InputOption struct {
	Label, Name string
	Cost        *Expr
	If          *Comparison
}

// Comparison holds when Value is Is to Against.
type Comparison struct {
	Value   *Expr
	Is      string
	Against *Expr
}

// CallStep runs Steps, the procedure Call compiled for this call, with names
// of their own and the caller's rolls With names (VTT-1335, VTT-1395).
type CallStep struct {
	Call   string
	With   map[string]string
	Steps  []Step
	Result string
	As     string
}
