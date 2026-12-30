package rules

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// The expression grammar, its dice chaining, its tokenizing of 'd' and its
// scopes: SPEC-024.

// Scope is the actor, or the item, a ref reads, ScopeNone for none (SPEC-024).
type Scope int

const (
	ScopeNone Scope = iota
	ScopeCaster
	ScopeTarget
	ScopeItem
)

// scopeName renders s for error messages and ref-display strings ("caster",
// "target", "item", or "" for ScopeNone — callers needing a bare-ref display
// omit the scope entirely rather than printing an empty one; see refDisplay).
func scopeName(s Scope) string {
	switch s {
	case ScopeCaster:
		return "caster"
	case ScopeTarget:
		return "target"
	case ScopeItem:
		return "item"
	default:
		return ""
	}
}

// parseScopeName maps a scope word to its Scope, or reports ok=false for
// anything but the exact lowercase words caster, target and item.
func parseScopeName(s string) (Scope, bool) {
	switch s {
	case "caster":
		return ScopeCaster, true
	case "target":
		return ScopeTarget, true
	case "item":
		return ScopeItem, true
	default:
		return ScopeNone, false
	}
}

// EvalContext is one actor's values as an expression reads them: Attrs under
// '@', Resources, the current values, under '#', and Maxima under '^'
// (VTT-1173). A key its map lacks is refused by name. Give Maxima no key for a
// resource held with no maximum. Categories holds a category's value under
// '~' and PerValue a number under each value's key; Eval reads neither.
type EvalContext struct {
	Attrs      map[string]int
	Resources  map[string]int
	Maxima     map[string]int
	Categories map[string]string
	PerValue   map[string]map[string]int
}

// noMaximum is why c answers no maximum under key: the resource has none, or
// c holds no such resource.
func (c EvalContext) noMaximum(key string) string {
	if _, held := c.Resources[key]; held {
		return fmt.Sprintf("resource %q has no maximum", key)
	}
	return fmt.Sprintf("unknown resource %q", key)
}

// Roller rolls dice. Production code gets a crypto-seeded implementation
// (Task 5); tests use fixed/deterministic ones. Roll must return exactly n
// results, each in [1, sides], plus their sum as total — callers that need
// to record individual die results (the AbilityUsed contract event carries
// results[] + total, see contract/vtt/v1/events.proto) can do so from the
// returned slice without re-deriving it from total.
type Roller interface {
	Roll(n, sides int) (results []int, total int)
}

// nodeKind tags which Node field group is populated.
type nodeKind int

const (
	nodeInt nodeKind = iota
	nodeDice
	nodeAttrRef
	nodeResourceRef
	nodeBinOp
	nodeFunc
	nodeMaxRef
	nodeSum
	nodeName
	nodeReading
	nodeCategoryRef
	nodeLookup
)

// Node is one AST node of a parsed expression. Only the fields relevant to
// Kind are populated; the rest are zero. Unexported — callers interact with
// expressions through Expr, Parse and Eval only.
type Node struct {
	kind nodeKind

	// nodeInt
	intValue int

	// nodeDice — count and sides are themselves sub-expressions (spec §5,
	// expression-sized dice). v1's pure-literal 'NdM' (and any other purely
	// literal dice, however it was written) is represented uniformly as two
	// nodeInt leaves, so eval has exactly one dice code path regardless of
	// how the dice was written or how deeply its operands nest.
	diceCount, diceSides *Node

	// nodeAttrRef, nodeResourceRef, nodeMaxRef, nodeCategoryRef; nodeSum's
	// property key; nodeName's name; the number a nodeLookup reads
	ident string
	scope Scope // ScopeNone for a bare (unscoped) ref — see Scope's doc.

	// nodeBinOp
	op          byte // '+', '-', '*', '/'
	left, right *Node

	// nodeFunc
	funcName string
	args     []*Node

	// nodeSum
	place string

	// nodeReading: funcName is its aggregate word, ident its roll's name,
	// subject and is its condition's words, right what it compares with.
	subject, is string
	text        string

	// nodeAttrRef's word in brackets: index, a nodeCategoryRef, or word.
	index *Node
	word  string

	// nodeLookup: text is the read as written.
	chart string
	keys  []lookupKey
}

// lookupKey is one key of a lookup and what it is given: word, or value, a
// nodeCategoryRef or an expression.
type lookupKey struct {
	name, word string
	value      *Node
}

// written renders n, a sum, a reading or a lookup, as the grammar writes it.
func (n *Node) written() string {
	if n.kind == nodeSum {
		return SumRef{Place: n.place, Key: n.ident}.String()
	}
	return n.text
}

// worded reports whether n is a number read with a word in brackets.
func (n *Node) worded() bool {
	return n.kind == nodeAttrRef && (n.index != nil || n.word != "")
}

// children answers the nodes directly under n, in the order a walk reads them.
func (n *Node) children() []*Node {
	if n.kind == nodeAttrRef && n.index != nil {
		return []*Node{n.index}
	}
	if n.kind == nodeLookup {
		var given []*Node
		for _, key := range n.keys {
			if key.value != nil {
				given = append(given, key.value)
			}
		}
		return given
	}
	switch n.kind {
	case nodeBinOp:
		return []*Node{n.left, n.right}
	case nodeFunc:
		return n.args
	case nodeDice:
		return []*Node{n.diceCount, n.diceSides}
	case nodeReading:
		return []*Node{n.right}
	}
	return nil
}

// walk calls visit on every node of e, a dice node's count and sides
// included, parents first and in the order written.
func (e *Expr) walk(visit func(n *Node)) {
	if e == nil || e.root == nil {
		return
	}
	var down func(n *Node)
	down = func(n *Node) {
		if n == nil {
			return
		}
		visit(n)
		for _, c := range n.children() {
			down(c)
		}
	}
	down(e.root)
}

// Expr is a parsed expression: the AST root plus the original source text
// (kept for error messages and for reproducing the expression in
// diagnostics — never re-parsed).
type Expr struct {
	root *Node
	src  string
}

// String returns the original source text Parse was given.
func (e *Expr) String() string {
	if e == nil {
		return ""
	}
	return e.src
}

// Refs returns the distinct '@' and '#' identifiers anywhere in e, a dice
// node's count and sides included, in first-occurrence order; a scoped and a
// bare ref to one name are one entry. The loader checks each against the
// ruleset's properties (checkExprRefs); Parse knows no declared key. A '^'
// identifier is MaxRefs', never a resource here.
func (e *Expr) Refs() (attrs []string, resources []string) {
	seenAttr := map[string]bool{}
	seenRes := map[string]bool{}
	e.walk(func(n *Node) {
		if n.kind == nodeAttrRef && !seenAttr[n.ident] {
			seenAttr[n.ident] = true
			attrs = append(attrs, n.ident)
		}
		if n.kind == nodeResourceRef && !seenRes[n.ident] {
			seenRes[n.ident] = true
			resources = append(resources, n.ident)
		}
	})
	return attrs, resources
}

// Scopes returns the Scope of each ref occurrence in e, in the order
// ScopedRefs answers them, ScopeNone for a bare ref.
func (e *Expr) Scopes() []Scope {
	var out []Scope
	for _, ref := range e.ScopedRefs() {
		out = append(out, ref.Scope)
	}
	return out
}

// ScopedRef is one ref occurrence exactly as ScopedRefs walks it: which
// sigil ('@', '#', '^' or '~'), which Scope (ScopeNone for bare), and which
// name.
type ScopedRef struct {
	Sigil byte
	Scope Scope
	Name  string
}

// String renders r as the grammar writes it.
func (r ScopedRef) String() string {
	if r.Scope == ScopeNone {
		return string(r.Sigil) + r.Name
	}
	return string(r.Sigil) + scopeName(r.Scope) + "." + r.Name
}

// ScopedRefs returns every ref occurrence in e, a dice node's operands, a
// reading's condition, a word in brackets and a lookup's keys included, in the
// order written, each with its sigil, its Scope and its name.
func (e *Expr) ScopedRefs() []ScopedRef {
	var out []ScopedRef
	e.walk(func(n *Node) {
		if sigil, ref := refSigils[n.kind]; ref {
			out = append(out, ScopedRef{Sigil: sigil, Scope: n.scope, Name: n.ident})
		}
	})
	return out
}

// refSigils holds the sigil of each kind of node that is a ref.
var refSigils = map[nodeKind]byte{nodeAttrRef: '@', nodeResourceRef: '#', nodeMaxRef: '^', nodeCategoryRef: '~'}

// MaxRefs returns the distinct '^' identifiers anywhere in e, in
// first-occurrence order, a scoped and a bare ref to one name one entry. Refs
// answers none of them: a maximum is not a current value (VTT-1173).
func (e *Expr) MaxRefs() []string {
	var out []string
	seen := map[string]bool{}
	e.walk(func(n *Node) {
		if n.kind == nodeMaxRef && !seen[n.ident] {
			seen[n.ident] = true
			out = append(out, n.ident)
		}
	})
	return out
}

// SumRef is one sum(place, key) as Sums walks it.
type SumRef struct {
	Place string
	Key   string
}

// String renders s as the grammar writes it.
func (s SumRef) String() string {
	return "sum(" + s.Place + ", " + s.Key + ")"
}

// Sums returns every sum(place, key) occurrence in e, in the order written.
// A sum is no ref: Refs, MaxRefs, ScopedRefs and Scopes answer none.
func (e *Expr) Sums() []SumRef {
	var out []SumRef
	e.walk(func(n *Node) {
		if n.kind == nodeSum {
			out = append(out, SumRef{Place: n.place, Key: n.ident})
		}
	})
	return out
}

// Names returns the distinct '$' names anywhere in e, one a reading reads
// the dice of included, in first-occurrence order. A name is no ref: Refs,
// MaxRefs, ScopedRefs and Scopes answer none.
func (e *Expr) Names() []string {
	var out []string
	seen := map[string]bool{}
	e.walk(func(n *Node) {
		if (n.kind == nodeName || n.kind == nodeReading) && !seen[n.ident] {
			seen[n.ident] = true
			out = append(out, n.ident)
		}
	})
	return out
}

// HasDice reports whether e holds a die.
func (e *Expr) HasDice() bool {
	dice := false
	e.walk(func(n *Node) {
		dice = dice || n.kind == nodeDice
	})
	return dice
}

// readings answers each reading in e, one in another's condition after it.
func (e *Expr) readings() []*Node { return e.nodes(nodeReading) }

// lookups answers each lookup in e, one in another's key after it.
func (e *Expr) lookups() []*Node { return e.nodes(nodeLookup) }

// nodes answers each node of e that is of kind, in the order written.
func (e *Expr) nodes(kind nodeKind) []*Node {
	var out []*Node
	e.walk(func(n *Node) {
		if n.kind == kind {
			out = append(out, n)
		}
	})
	return out
}

// ParseError is returned by Parse on any grammar or lexical violation. Pos
// is the byte offset into the source where the problem was found (or, for
// "expected X but ran out of input" errors, the offset of end-of-input).
type ParseError struct {
	Pos int
	Msg string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("rules: expr: parse error at position %d: %s", e.Pos, e.Msg)
}

// Parse reads s in the expression grammar (SPEC-024); a *ParseError names the
// byte position and the offending token or text.
func Parse(s string) (*Expr, error) {
	p := &parser{lex: &lexer{src: s}}
	if err := p.advance(); err != nil {
		return nil, err
	}
	root, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if p.tok.kind != tokEOF {
		return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("unexpected trailing input %s", describeTok(p.tok))}
	}
	return &Expr{root: root, src: s}, nil
}

// Eval evaluates e in a single-actor position, every ref bare, reading held
// and rolling dice through roller (SPEC-024).
func Eval(e *Expr, held EvalContext, roller Roller) (int, error) {
	if e == nil || e.root == nil {
		return 0, fmt.Errorf("rules: expr: eval on nil expression")
	}
	resolve := func(n *Node) (int, error) {
		if err := notEvaluated(n); err != nil {
			return 0, err
		}
		if n.scope != ScopeNone {
			return 0, fmt.Errorf("rules: expr: scoped reference %s not allowed here: Eval is a single-actor position, write a bare reference instead", refDisplay(n))
		}
		switch n.kind {
		case nodeAttrRef:
			v, ok := held.Attrs[n.ident]
			if !ok {
				return 0, fmt.Errorf("rules: expr: unknown attribute %q", n.ident)
			}
			return v, nil
		case nodeResourceRef:
			v, ok := held.Resources[n.ident]
			if !ok {
				return 0, fmt.Errorf("rules: expr: unknown resource %q", n.ident)
			}
			return v, nil
		case nodeMaxRef:
			v, ok := held.Maxima[n.ident]
			if !ok {
				return 0, fmt.Errorf("rules: expr: %s", held.noMaximum(n.ident))
			}
			return v, nil
		default:
			return 0, fmt.Errorf("rules: expr: internal error: resolver called on non-ref node kind %d", n.kind)
		}
	}
	return evalTree(e.root, resolve, roller)
}

func evalRefs(e *Expr, resolve refResolver, roller Roller) (int, error) {
	if e == nil || e.root == nil {
		return 0, fmt.Errorf("rules: expr: eval on nil expression")
	}
	return evalTree(e.root, resolve, roller)
}

// scopedReads is what a step's expression reads: the caster's sheet, the
// target's and the item. Read a scoped ref through this alone: a use's record
// wraps it (VTT-1240).
type scopedReads struct {
	caster, target EvalContext
	item           *Entry
}

// scopedOf is the reads of caster, target and item, which may be nil.
func scopedOf(caster, target EvalContext, item *Entry) scopedReads {
	if item == nil {
		item = &Entry{}
	}
	return scopedReads{caster: caster, target: target, item: item}
}

// number is the value of n, a '@', '#' or '^' ref read with no word.
func (s scopedReads) number(n *Node) (int, error) {
	if err := notEvaluated(n); err != nil {
		return 0, err
	}
	if n.scope == ScopeItem {
		return itemValue(n, s.item.Values)
	}
	var ctx EvalContext
	switch n.scope {
	case ScopeCaster:
		ctx = s.caster
	case ScopeTarget:
		ctx = s.target
	default:
		return 0, fmt.Errorf("rules: expr: bare reference %s not allowed here: this is a two-actor position, write @caster.%s or @target.%s", refDisplay(n), n.ident, n.ident)
	}
	switch n.kind {
	case nodeAttrRef:
		v, ok := ctx.Attrs[n.ident]
		if !ok {
			return 0, fmt.Errorf("rules: expr: unknown attribute %q for %s", n.ident, scopeName(n.scope))
		}
		return v, nil
	case nodeResourceRef:
		v, ok := ctx.Resources[n.ident]
		if !ok {
			return 0, fmt.Errorf("rules: expr: unknown resource %q for %s", n.ident, scopeName(n.scope))
		}
		return v, nil
	case nodeMaxRef:
		v, ok := ctx.Maxima[n.ident]
		if !ok {
			return 0, fmt.Errorf("rules: expr: %s for %s", ctx.noMaximum(n.ident), scopeName(n.scope))
		}
		return v, nil
	default:
		return 0, fmt.Errorf("rules: expr: internal error: resolver called on non-ref node kind %d", n.kind)
	}
}

// words answers the categories and the numbers per value that n's scope
// holds. Keep these ifs, never a switch (tools/mutation-scope.md).
func (s scopedReads) words(n *Node) (map[string]string, map[string]map[string]int, error) {
	if n.scope == ScopeItem {
		return s.item.Categories, s.item.PerValue, nil
	}
	if n.scope == ScopeCaster {
		return s.caster.Categories, s.caster.PerValue, nil
	}
	if n.scope == ScopeTarget {
		return s.target.Categories, s.target.PerValue, nil
	}
	return nil, nil, fmt.Errorf("rules: expr: bare reference %s not allowed here: this is a two-actor position, write a scoped reference instead", refDisplay(n))
}

// word is the value n, a category read, holds.
func (s scopedReads) word(n *Node) (string, error) {
	categories, _, err := s.words(n)
	if err != nil {
		return "", err
	}
	word, held := categories[n.ident]
	if !held {
		return "", fmt.Errorf("rules: expr: %s reads a category that is not held", refDisplay(n))
	}
	return word, nil
}

// numberFor is the number n, read with a word, holds for word.
func (s scopedReads) numberFor(n *Node, word string) (int, error) {
	_, perValue, err := s.words(n)
	if err != nil {
		return 0, err
	}
	v, held := perValue[n.ident][word]
	if !held {
		return 0, fmt.Errorf("rules: expr: %s reads a number that is not held for value %q", refDisplay(n), word)
	}
	return v, nil
}

// wordResolver answers the value a category read holds, or an error.
type wordResolver func(n *Node) (string, error)

// lookedUp is the number n reads of its chart's answer, each key's value read
// through resolve and word. Hand it a lookup Load held to its chart
// (declared.lookup), and no other.
func lookedUp(charts map[string]*Chart, n *Node, resolve refResolver, word wordResolver, roller Roller) (int, error) {
	chart := charts[n.chart]
	given := make([]KeyValue, len(chart.Keys))
	for _, key := range n.keys {
		at := slices.IndexFunc(chart.Keys, func(k ChartKey) bool { return k.Name == key.name })
		v, err := key.given(resolve, word, roller)
		if err != nil {
			return 0, err
		}
		given[at] = v
	}
	answer, err := chart.Lookup(given)
	if err != nil {
		return 0, err
	}
	return answer.Numbers[slices.Index(chart.Numbers, n.ident)], nil
}

// given is what k gives its key: the word written, the value a category read
// holds, or the number its expression comes to.
func (k lookupKey) given(resolve refResolver, word wordResolver, roller Roller) (KeyValue, error) {
	if k.value == nil {
		return KeyValue{Word: k.word}, nil
	}
	if k.value.kind == nodeCategoryRef {
		held, err := word(k.value)
		return KeyValue{Word: held}, err
	}
	v, err := evalTree(k.value, resolve, roller)
	return KeyValue{Number: v}, err
}

// notEvaluated refuses a sum, a bound name, a reading, a category read, a
// number read with a word and a lookup, which Eval is handed nothing to read
// from (VTT-1418).
func notEvaluated(n *Node) error {
	if n.kind == nodeLookup {
		return fmt.Errorf("rules: expr: %s is a lookup of a chart, which is not evaluated here", n.text)
	}
	if n.kind == nodeCategoryRef {
		return fmt.Errorf("rules: expr: %s is a category read, which is not evaluated here", refDisplay(n))
	}
	if n.worded() {
		return fmt.Errorf("rules: expr: %s is a number read per value of a category, which is not evaluated here", refDisplay(n))
	}
	if n.kind == nodeReading {
		return fmt.Errorf("rules: expr: %s is a reading of a roll's dice, which is not evaluated here", n.text)
	}
	if n.kind == nodeSum {
		return fmt.Errorf("rules: expr: %s is a sum over a place, which is not evaluated here", SumRef{Place: n.place, Key: n.ident})
	}
	if n.kind == nodeName {
		return fmt.Errorf("rules: expr: $%s is a bound name, which is not evaluated here", n.ident)
	}
	return nil
}

func itemValue(n *Node, item map[string]int) (int, error) {
	if n.kind != nodeAttrRef {
		return 0, fmt.Errorf("rules: expr: resource reference %s not allowed: an item holds no resource", refDisplay(n))
	}
	v, ok := item[n.ident]
	if !ok {
		return 0, fmt.Errorf("rules: expr: unknown value %q for item", n.ident)
	}
	return v, nil
}

// refDisplay renders n, a ref node, as the grammar writes it: "@brawn",
// "#target.vigor", "^pool_a", "~caster.golf", "@item.quebec[~target.golf]".
func refDisplay(n *Node) string {
	shown := string(refSigils[n.kind])
	if n.scope != ScopeNone {
		shown += scopeName(n.scope) + "."
	}
	shown += n.ident
	if n.index != nil {
		return shown + "[" + refDisplay(n.index) + "]"
	}
	if n.word != "" {
		return shown + "[" + n.word + "]"
	}
	return shown
}

// refResolver answers the value of one ref, maximum, sum, name, reading or
// lookup node, or an error: Eval, a step and a derived part each supply one.
type refResolver func(n *Node) (int, error)

func evalTree(n *Node, resolve refResolver, roller Roller) (int, error) {
	switch n.kind {
	case nodeInt:
		return n.intValue, nil

	case nodeAttrRef, nodeResourceRef, nodeMaxRef, nodeSum, nodeName, nodeReading, nodeCategoryRef, nodeLookup:
		return resolve(n)

	case nodeDice:
		count, err := evalTree(n.diceCount, resolve, roller)
		if err != nil {
			return 0, err
		}
		sides, err := evalTree(n.diceSides, resolve, roller)
		if err != nil {
			return 0, err
		}
		if count < minDiceCount || count > maxDiceCount {
			return 0, fmt.Errorf("rules: expr: dice count %d out of bounds [%d, %d]", count, minDiceCount, maxDiceCount)
		}
		if sides < minDiceSides || sides > maxDiceSides {
			return 0, fmt.Errorf("rules: expr: dice sides %d out of bounds [%d, %d]", sides, minDiceSides, maxDiceSides)
		}
		if roller == nil {
			return 0, fmt.Errorf("rules: expr: dice %dd%d requires a non-nil Roller", count, sides)
		}
		_, total := roller.Roll(count, sides)
		return total, nil

	case nodeBinOp:
		l, err := evalTree(n.left, resolve, roller)
		if err != nil {
			return 0, err
		}
		r, err := evalTree(n.right, resolve, roller)
		if err != nil {
			return 0, err
		}
		switch n.op {
		case '+':
			return l + r, nil
		case '-':
			return l - r, nil
		case '*':
			return l * r, nil
		case '/':
			if r == 0 {
				return 0, fmt.Errorf("rules: expr: division by zero")
			}
			return floorDiv(l, r), nil
		default:
			return 0, fmt.Errorf("rules: expr: internal error: unknown operator %q", n.op)
		}

	case nodeFunc:
		vals := make([]int, len(n.args))
		for i, a := range n.args {
			v, err := evalTree(a, resolve, roller)
			if err != nil {
				return 0, err
			}
			vals[i] = v
		}
		switch n.funcName {
		case "floor":
			return vals[0], nil
		case "half":
			return floorDiv(vals[0], 2), nil
		case "max":
			m := vals[0]
			for _, v := range vals[1:] {
				if v > m {
					m = v
				}
			}
			return m, nil
		case "min":
			m := vals[0]
			for _, v := range vals[1:] {
				if v < m {
					m = v
				}
			}
			return m, nil
		default:
			return 0, fmt.Errorf("rules: expr: internal error: unknown function %q", n.funcName)
		}

	default:
		return 0, fmt.Errorf("rules: expr: internal error: unknown node kind %d", n.kind)
	}
}

// floorDiv computes floor(a/b) for b != 0 — Go's native '/' truncates
// toward zero (-7/2 == -3); this adjusts by 1 whenever truncation and
// flooring disagree, i.e. whenever there's a nonzero remainder AND the
// operands have different signs.
func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// --- lexer ---

type tokenKind int

const (
	tokEOF tokenKind = iota
	tokInt
	tokDice
	tokIdent
	tokAt
	tokHash
	tokCaret
	tokDollar
	tokTilde
	tokLBracket
	tokRBracket
	tokColon
	tokDot
	tokLParen
	tokRParen
	tokComma
	tokPlus
	tokMinus
	tokStar
	tokSlash
)

type token struct {
	kind             tokenKind
	pos              int
	text             string
	intVal           int
	diceN, diceSides int
}

type lexer struct {
	src string
	pos int
}

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

func isIdentCont(c byte) bool {
	return isIdentStart(c) || isDigit(c)
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

// isValidIdentName reports whether s matches the grammar's IDENT production.
// It is built on isIdentStart and isIdentCont so that it cannot drift from
// what Parse accepts after a sigil. The loader refuses a property key, a
// parameter's name and a bound name that fails it.
func isValidIdentName(s string) bool {
	if s == "" || !isIdentStart(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !isIdentCont(s[i]) {
			return false
		}
	}
	return true
}

func (l *lexer) skipSpace() {
	for l.pos < len(l.src) {
		switch l.src[l.pos] {
		case ' ', '\t', '\n', '\r':
			l.pos++
		default:
			return
		}
	}
}

func (l *lexer) next() (token, error) {
	l.skipSpace()
	if l.pos >= len(l.src) {
		return token{kind: tokEOF, pos: l.pos}, nil
	}
	start := l.pos
	c := l.src[l.pos]
	switch {
	case isDigit(c):
		return l.lexNumber()
	case isIdentStart(c):
		return l.lexIdent()
	case c == '@':
		l.pos++
		return token{kind: tokAt, pos: start, text: "@"}, nil
	case c == '#':
		l.pos++
		return token{kind: tokHash, pos: start, text: "#"}, nil
	case c == '^':
		l.pos++
		return token{kind: tokCaret, pos: start, text: "^"}, nil
	case c == '$':
		l.pos++
		return token{kind: tokDollar, pos: start, text: "$"}, nil
	case c == '~':
		l.pos++
		return token{kind: tokTilde, pos: start, text: "~"}, nil
	case c == '[':
		l.pos++
		return token{kind: tokLBracket, pos: start, text: "["}, nil
	case c == ']':
		l.pos++
		return token{kind: tokRBracket, pos: start, text: "]"}, nil
	case c == ':':
		l.pos++
		return token{kind: tokColon, pos: start, text: ":"}, nil
	case c == '.':
		l.pos++
		return token{kind: tokDot, pos: start, text: "."}, nil
	case c == '(':
		l.pos++
		return token{kind: tokLParen, pos: start, text: "("}, nil
	case c == ')':
		l.pos++
		return token{kind: tokRParen, pos: start, text: ")"}, nil
	case c == ',':
		l.pos++
		return token{kind: tokComma, pos: start, text: ","}, nil
	case c == '+':
		l.pos++
		return token{kind: tokPlus, pos: start, text: "+"}, nil
	case c == '-':
		l.pos++
		return token{kind: tokMinus, pos: start, text: "-"}, nil
	case c == '*':
		l.pos++
		return token{kind: tokStar, pos: start, text: "*"}, nil
	case c == '/':
		l.pos++
		return token{kind: tokSlash, pos: start, text: "/"}, nil
	default:
		return token{}, &ParseError{Pos: start, Msg: fmt.Sprintf("unexpected character %q", string(c))}
	}
}

func (l *lexer) lexIdent() (token, error) {
	start := l.pos
	for l.pos < len(l.src) && isIdentCont(l.src[l.pos]) {
		l.pos++
	}
	return token{kind: tokIdent, pos: start, text: l.src[start:l.pos]}, nil
}

// lexNumber scans a digit run, folds it with a 'd' and the digits right after
// it into one DICE token whose bounds it checks, and leaves a 'd' no digit
// follows for the next token (SPEC-024); a literal an int cannot hold is a
// ParseError.
func (l *lexer) lexNumber() (token, error) {
	start := l.pos
	for l.pos < len(l.src) && isDigit(l.src[l.pos]) {
		l.pos++
	}
	countText := l.src[start:l.pos]
	count, err := strconv.Atoi(countText)
	if err != nil {
		return token{}, &ParseError{Pos: start, Msg: fmt.Sprintf("integer literal %q is out of range", countText)}
	}

	if l.pos < len(l.src) && l.src[l.pos] == 'd' && l.pos+1 < len(l.src) && isDigit(l.src[l.pos+1]) {
		l.pos++ // consume 'd' — a digit is confirmed to follow, so this dice literal is complete
		sidesStart := l.pos
		for l.pos < len(l.src) && isDigit(l.src[l.pos]) {
			l.pos++
		}
		sidesText := l.src[sidesStart:l.pos]
		sides, err := strconv.Atoi(sidesText)
		if err != nil {
			return token{}, &ParseError{Pos: sidesStart, Msg: fmt.Sprintf("integer literal %q is out of range", sidesText)}
		}
		if count < minDiceCount || count > maxDiceCount {
			return token{}, &ParseError{Pos: start, Msg: fmt.Sprintf("dice count %d out of bounds [%d, %d]", count, minDiceCount, maxDiceCount)}
		}
		if sides < minDiceSides || sides > maxDiceSides {
			return token{}, &ParseError{Pos: sidesStart, Msg: fmt.Sprintf("dice sides %d out of bounds [%d, %d]", sides, minDiceSides, maxDiceSides)}
		}
		return token{kind: tokDice, pos: start, text: l.src[start:l.pos], diceN: count, diceSides: sides}, nil
	}
	return token{kind: tokInt, pos: start, text: countText, intVal: count}, nil
}

// Dice bounds (enforced at parse time, not just documented): generous
// beyond any real tabletop need, but bounded so a caller's Roller (Task 5)
// is never asked to produce an unbounded number of results from something
// like "1000000000d1000000000" — that literal parses cleanly today
// (well within int64 range, so strconv.Atoi alone would not catch it) and
// would otherwise demand a billion-element roll.
const (
	minDiceCount = 1
	maxDiceCount = 100
	minDiceSides = 1
	maxDiceSides = 1000
)

// --- parser (recursive descent, one token of lookahead) ---

// maxExprDepth bounds recursion through parseExpr — reached only via
// nested '(' groups or nested function-call arguments. No real ruleset
// expression comes remotely close to this; it exists purely so pathological
// input (e.g. thousands of consecutive '(') fails with a clean ParseError
// instead of exhausting the goroutine stack. A Go stack overflow is a fatal,
// unrecoverable runtime error, not a catchable panic — undiscovered by
// go vet or the race detector, but exactly what a parser fuzz target must
// not allow (task brief: "parser must never panic, only error").
const maxExprDepth = 200

type parser struct {
	lex   *lexer
	tok   token
	depth int
}

func (p *parser) advance() error {
	t, err := p.lex.next()
	if err != nil {
		return err
	}
	p.tok = t
	return nil
}

func describeTok(t token) string {
	if t.kind == tokEOF {
		return "end of input"
	}
	return fmt.Sprintf("%q", t.text)
}

// parseExpr := term (('+'|'-') term)*
func (p *parser) parseExpr() (*Node, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxExprDepth {
		return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("expression nested too deeply (max %d)", maxExprDepth)}
	}

	left, err := p.parseTerm()
	if err != nil {
		return nil, err
	}
	for p.tok.kind == tokPlus || p.tok.kind == tokMinus {
		op := byte('+')
		if p.tok.kind == tokMinus {
			op = '-'
		}
		if err := p.advance(); err != nil {
			return nil, err
		}
		right, err := p.parseTerm()
		if err != nil {
			return nil, err
		}
		left = &Node{kind: nodeBinOp, op: op, left: left, right: right}
	}
	return left, nil
}

// parseTerm := factor (('*'|'/') factor)*
func (p *parser) parseTerm() (*Node, error) {
	left, err := p.parseFactor()
	if err != nil {
		return nil, err
	}
	for p.tok.kind == tokStar || p.tok.kind == tokSlash {
		op := byte('*')
		if p.tok.kind == tokSlash {
			op = '/'
		}
		if err := p.advance(); err != nil {
			return nil, err
		}
		right, err := p.parseFactor()
		if err != nil {
			return nil, err
		}
		left = &Node{kind: nodeBinOp, op: op, left: left, right: right}
	}
	return left, nil
}

// sumName is the word of sum(place, key), which takes two keys and no
// expression: keep it out of funcArity.
const sumName = "sum"

// lookupName is the word of a lookup of a chart: keep it out of funcArity.
const lookupName = "lookup"

// categoryNoNumber refuses a category read standing where a number is wanted.
const categoryNoNumber = "a category is no number: it stands in [ ], as a key of a lookup, or in a compare step"

// The words of a reading (SPEC-024). Keep countName out of funcArity.
const (
	countName   = "count"
	whereWord   = "where"
	subjectFace = "face"
	subjectRank = "rank"
)

// aggregates holds what each word of a reading makes of faces, never none.
var aggregates = map[string]func(faces []int32) int32{
	sumName: func(faces []int32) int32 {
		var total int32
		for _, face := range faces {
			total += face
		}
		return total
	},
	countName: func(faces []int32) int32 { return int32(len(faces)) },
	"max":     slices.Max[[]int32],
	"min":     slices.Min[[]int32],
}

var funcArity = map[string]struct {
	exact int // exact >= 1 means "exactly this many"; 0 means "use min"
	min   int
}{
	"floor": {exact: 1},
	"half":  {exact: 1},
	"max":   {min: 2},
	"min":   {min: 2},
}

// parseFactor := primary ('d' primary)?, refusing a dice chain not written in
// parentheses; the sides of a bare 'd' are one primary, never a factor, so a
// bare 'd' cannot absorb a further 'd' (SPEC-024).
func (p *parser) parseFactor() (*Node, error) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxExprDepth {
		return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("expression nested too deeply (max %d)", maxExprDepth)}
	}

	leftPos := p.tok.pos
	left, leftViaParen, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}

	if p.tok.kind != tokIdent {
		return left, nil
	}
	digits, isDiceOp := diceOpSuffix(p.tok.text)
	if !isDiceOp {
		return left, nil
	}
	opPos := p.tok.pos

	// Controller ruling (item 3): left is about to become the dice COUNT
	// operand of a NEW dice. If it is ALREADY a dice — reached via literal
	// fusion, e.g. the "2d3" in "2d3d4" — and did NOT come through
	// explicit parens, that is exactly the ambiguous, whitespace-sensitive
	// shape this rule bans.
	if left.kind == nodeDice && !leftViaParen {
		return nil, ambiguousDiceChainError(leftPos)
	}

	// left is now confirmed to be a legal dice COUNT operand: a literal
	// bound check applies here (not in parsePrimary) because a bare
	// integer is only subject to the dice-count range when it is
	// ACTUALLY used as a count — the same "500" is a perfectly ordinary
	// integer everywhere else in the grammar.
	if left.kind == nodeInt {
		if left.intValue < minDiceCount || left.intValue > maxDiceCount {
			return nil, &ParseError{Pos: leftPos, Msg: fmt.Sprintf("dice count %d out of bounds [%d, %d]", left.intValue, minDiceCount, maxDiceCount)}
		}
	}

	var sides *Node
	if digits == "" {
		// Parse the sides as one primary, never a factor (SPEC-024).
		if err := p.advance(); err != nil {
			return nil, err
		}
		sidesPos := p.tok.pos
		var sidesViaParen bool
		sides, sidesViaParen, err = p.parsePrimary()
		if err != nil {
			return nil, err
		}
		// Symmetric to the count check above: sides may not itself be an
		// unparenthesized dice either (e.g. the "2d6" in "1 d 2d6").
		if sides.kind == nodeDice && !sidesViaParen {
			return nil, ambiguousDiceChainError(sidesPos)
		}
		if sides.kind == nodeInt {
			if sides.intValue < minDiceSides || sides.intValue > maxDiceSides {
				return nil, &ParseError{Pos: sidesPos, Msg: fmt.Sprintf("dice sides %d out of bounds [%d, %d]", sides.intValue, minDiceSides, maxDiceSides)}
			}
		}
	} else {
		// "d"+digits (e.g. "d6"): the identifier scanner already consumed
		// the whole thing as one token (see lexIdent) — split the digits
		// back out as a literal sides operand, checked immediately since
		// it is unambiguously a literal here. Never a dice itself, so no
		// chain check needed on this branch's sides.
		sidesPos := opPos + 1
		n, convErr := strconv.Atoi(digits)
		if convErr != nil {
			return nil, &ParseError{Pos: sidesPos, Msg: fmt.Sprintf("integer literal %q is out of range", digits)}
		}
		if n < minDiceSides || n > maxDiceSides {
			return nil, &ParseError{Pos: sidesPos, Msg: fmt.Sprintf("dice sides %d out of bounds [%d, %d]", n, minDiceSides, maxDiceSides)}
		}
		if err := p.advance(); err != nil { // consume the fused "d123" token
			return nil, err
		}
		sides = &Node{kind: nodeInt, intValue: n}
	}

	dice := &Node{kind: nodeDice, diceCount: left, diceSides: sides}

	// Post-construction chain check: if what immediately follows this
	// freshly-built, unparenthesized dice is ALSO a dice operator, the
	// user has written a further ambiguous chain link (e.g. the leftover
	// trailing 'd 4' after building '2d3' out of '2 d 3 d 4') — reject
	// with the same message instead of letting it degrade into a generic
	// "unexpected trailing input" error.
	if p.tok.kind == tokIdent {
		if _, chained := diceOpSuffix(p.tok.text); chained {
			return nil, ambiguousDiceChainError(p.tok.pos)
		}
	}

	return dice, nil
}

// ambiguousDiceChainError refuses a dice chain not written in parentheses
// (SPEC-024).
func ambiguousDiceChainError(pos int) error {
	return &ParseError{Pos: pos, Msg: "ambiguous dice chain: parenthesize (e.g. (2d3)d4 or 2d(3d4))"}
}

// diceOpSuffix reports whether an identifier's text is the dice operator, "d"
// alone or "d" and digits alone, and answers those digits, none for a bare
// "d"; any other identifier, "dice" or "d6x" among them, is none (SPEC-024).
func diceOpSuffix(text string) (digits string, ok bool) {
	if text == "d" {
		return "", true
	}
	if len(text) > 1 && text[0] == 'd' {
		for i := 1; i < len(text); i++ {
			if !isDigit(text[i]) {
				return "", false
			}
		}
		return text[1:], true
	}
	return "", false
}

// parsePrimary := INT | DICE | read | name | func | reading | lookup |
// '(' expr ')'.
// viaParen is true for the parenthesized branch alone: parseFactor refuses a
// die as a dice operand unless it was written in parentheses. The grammar
// has no unary operator (SPEC-024, TestParseRejectsUnaryMinus).
func (p *parser) parsePrimary() (*Node, bool, error) {
	switch p.tok.kind {
	case tokInt:
		n := &Node{kind: nodeInt, intValue: p.tok.intVal}
		if err := p.advance(); err != nil {
			return nil, false, err
		}
		return n, false, nil

	case tokDice:
		n := &Node{
			kind:      nodeDice,
			diceCount: &Node{kind: nodeInt, intValue: p.tok.diceN},
			diceSides: &Node{kind: nodeInt, intValue: p.tok.diceSides},
		}
		if err := p.advance(); err != nil {
			return nil, false, err
		}
		return n, false, nil

	case tokAt, tokHash, tokCaret:
		n, err := p.parseRead(p.tok.kind)
		return n, false, err

	case tokTilde:
		return nil, false, &ParseError{Pos: p.tok.pos, Msg: categoryNoNumber}

	case tokDollar:
		n, err := p.parseName()
		return n, false, err

	case tokIdent:
		n, err := p.parseFuncCall()
		return n, false, err

	case tokLParen:
		if err := p.advance(); err != nil {
			return nil, false, err
		}
		inner, err := p.parseExpr()
		if err != nil {
			return nil, false, err
		}
		if p.tok.kind != tokRParen {
			return nil, false, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("expected ')', found %s", describeTok(p.tok))}
		}
		if err := p.advance(); err != nil {
			return nil, false, err
		}
		return inner, true, nil

	default:
		return nil, false, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("expected expression, found %s", describeTok(p.tok))}
	}
}

// parseCategory reads s as one category read, '~' (scope '.')? IDENT, and
// nothing beside it (VTT-1409).
func parseCategory(s string) (*Expr, error) {
	p := &parser{lex: &lexer{src: s}}
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.tok.kind != tokTilde {
		return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("expected a category read, written ~key or ~scope.key, found %s", describeTok(p.tok))}
	}
	root, err := p.parseRef(tokTilde)
	if err != nil {
		return nil, err
	}
	if p.tok.kind != tokEOF {
		return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("unexpected trailing input %s", describeTok(p.tok))}
	}
	return &Expr{root: root, src: s}, nil
}

// parseRead parses a ref and, after a '@' ref alone, its word in brackets:
// '[' ('~' ref | IDENT) ']', which holds no expression (VTT-1411).
func (p *parser) parseRead(sigilKind tokenKind) (*Node, error) {
	n, err := p.parseRef(sigilKind)
	if err != nil || p.tok.kind != tokLBracket {
		return n, err
	}
	if sigilKind != tokAt {
		return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("%s takes no word in brackets: only a number, read with '@', is written per value of a category", refDisplay(n))}
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.tok.kind != tokTilde && p.tok.kind != tokIdent {
		return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("brackets hold a category read or one word, found %s", describeTok(p.tok))}
	}
	if p.tok.kind == tokTilde {
		n.index, err = p.parseRef(tokTilde)
	} else {
		n.word, err = p.word("")
	}
	if err != nil {
		return nil, err
	}
	if p.tok.kind != tokRBracket {
		return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("expected ']', found %s: brackets hold a category read or one word, and no expression", describeTok(p.tok))}
	}
	return n, p.advance()
}

// word answers the identifier the parser stands on and moves past it, or
// refuses another token as what want expects.
func (p *parser) word(want string) (string, error) {
	if p.tok.kind != tokIdent {
		return "", &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("%s, found %s", want, describeTok(p.tok))}
	}
	text := p.tok.text
	return text, p.advance()
}

// parseRef parses ('@'|'#'|'^'|'~') (scope '.')? IDENT, sigilKind tokAt,
// tokHash, tokCaret or tokTilde selecting nodeAttrRef, nodeResourceRef,
// nodeMaxRef or nodeCategoryRef. An identifier a '.' follows must be a scope
// word (parseScopeName), or the ParseError names its position; with no '.',
// the ref is bare.
func (p *parser) parseRef(sigilKind tokenKind) (*Node, error) {
	sigilPos := p.tok.pos
	sigilName := "@"
	nodeKindForSigil := nodeAttrRef
	switch sigilKind {
	case tokHash:
		sigilName = "#"
		nodeKindForSigil = nodeResourceRef
	case tokCaret:
		sigilName = "^"
		nodeKindForSigil = nodeMaxRef
	case tokTilde:
		sigilName = "~"
		nodeKindForSigil = nodeCategoryRef
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.tok.kind != tokIdent {
		return nil, &ParseError{Pos: sigilPos, Msg: fmt.Sprintf("expected identifier after '%s'", sigilName)}
	}
	name1 := p.tok.text
	name1Pos := p.tok.pos
	if err := p.advance(); err != nil {
		return nil, err
	}

	if p.tok.kind != tokDot {
		return &Node{kind: nodeKindForSigil, ident: name1, scope: ScopeNone}, nil
	}

	scope, ok := parseScopeName(name1)
	if !ok {
		return nil, &ParseError{Pos: name1Pos, Msg: fmt.Sprintf("unknown scope %q (valid scopes: caster, target, item)", name1)}
	}
	dotPos := p.tok.pos
	if err := p.advance(); err != nil { // consume '.'
		return nil, err
	}
	if p.tok.kind != tokIdent {
		return nil, &ParseError{Pos: dotPos, Msg: "expected identifier after '.'"}
	}
	name2 := p.tok.text
	if err := p.advance(); err != nil {
		return nil, err
	}
	return &Node{kind: nodeKindForSigil, ident: name2, scope: scope}, nil
}

// parseName parses '$' IDENT, a bound name, and refuses a '.' after it.
func (p *parser) parseName() (*Node, error) {
	sigilPos := p.tok.pos
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.tok.kind != tokIdent {
		return nil, &ParseError{Pos: sigilPos, Msg: "expected identifier after '$'"}
	}
	name := p.tok.text
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.tok.kind == tokDot {
		return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("a bound name is written $%s, with no scope and no key", name)}
	}
	return &Node{kind: nodeName, ident: name}, nil
}

func (p *parser) parseFuncCall() (*Node, error) {
	name := p.tok.text
	namePos := p.tok.pos
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.tok.kind != tokLParen {
		return nil, &ParseError{Pos: namePos, Msg: fmt.Sprintf("unexpected identifier %q (bare identifiers are only valid as function calls: floor/max/min/half/sum/count/lookup)", name)}
	}
	if err := p.advance(); err != nil { // consume '('
		return nil, err
	}
	if name == lookupName {
		return p.parseLookup(namePos)
	}
	named := p.tok.kind == tokDollar
	if name == sumName && !named {
		return p.parseSum()
	}
	if name == countName && !named {
		return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("count expects a roll's name, written $name, found %s", describeTok(p.tok))}
	}
	if name == sumName || name == countName {
		roll, err := p.parseName()
		if err != nil {
			return nil, err
		}
		if p.tok.kind != tokRParen && !p.atWhere() {
			return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("expected ')' or 'where', found %s", describeTok(p.tok))}
		}
		return p.parseReading(name, namePos, roll.ident)
	}
	arity, known := funcArity[name]
	if !known {
		return nil, &ParseError{Pos: namePos, Msg: fmt.Sprintf("unknown function %q", name)}
	}

	first, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	_, aggregate := aggregates[name]
	if aggregate && named && first.kind == nodeName && (p.tok.kind == tokRParen || p.atWhere()) {
		return p.parseReading(name, namePos, first.ident)
	}
	args := []*Node{first}
	for p.tok.kind == tokComma {
		if err := p.advance(); err != nil {
			return nil, err
		}
		arg, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		args = append(args, arg)
	}
	if p.tok.kind != tokRParen {
		return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("expected ')' or ',', found %s", describeTok(p.tok))}
	}
	if err := p.advance(); err != nil {
		return nil, err
	}

	if arity.exact > 0 && len(args) != arity.exact {
		return nil, &ParseError{Pos: namePos, Msg: fmt.Sprintf("%s expects exactly %d argument(s), got %d", name, arity.exact, len(args))}
	}
	if arity.min > 0 && len(args) < arity.min {
		return nil, &ParseError{Pos: namePos, Msg: fmt.Sprintf("%s expects at least %d arguments, got %d", name, arity.min, len(args))}
	}

	return &Node{kind: nodeFunc, funcName: name, args: args}, nil
}

// atWhere reports whether the next token opens a reading's condition.
func (p *parser) atWhere() bool {
	return p.tok.kind == tokIdent && p.tok.text == whereWord
}

// parseReading parses what follows a reading's '$' IDENT: its condition,
// 'where' ('face'|'rank') IS expr, or none, and its ')'.
func (p *parser) parseReading(word string, wordPos int, roll string) (*Node, error) {
	n := &Node{kind: nodeReading, funcName: word, ident: roll}
	if p.atWhere() {
		if err := p.advance(); err != nil {
			return nil, err
		}
		if p.tok.kind != tokIdent || (p.tok.text != subjectFace && p.tok.text != subjectRank) {
			return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("a reading's condition is on face or rank, found %s", describeTok(p.tok))}
		}
		n.subject = p.tok.text
		if err := p.advance(); err != nil {
			return nil, err
		}
		if _, known := comparisons[p.tok.text]; p.tok.kind != tokIdent || !known {
			return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("unknown comparison %s: must be one of %s", describeTok(p.tok), strings.Join(comparisonWords, ", "))}
		}
		n.is = p.tok.text
		if err := p.advance(); err != nil {
			return nil, err
		}
		right, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		n.right = right
	}
	if p.tok.kind != tokRParen {
		return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("expected ')', found %s", describeTok(p.tok))}
	}
	n.text = p.lex.src[wordPos : p.tok.pos+1]
	if err := p.advance(); err != nil {
		return nil, err
	}
	return n, nil
}

// parseSum parses the IDENT ',' IDENT ')' after the word sum and its '(': a
// place's key and a property's key, neither an expression.
func (p *parser) parseSum() (*Node, error) {
	if p.tok.kind != tokIdent {
		return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("sum expects a place's key, found %s", describeTok(p.tok))}
	}
	place := p.tok.text
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.tok.kind != tokComma {
		return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("expected ',' after sum's place, found %s", describeTok(p.tok))}
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.tok.kind != tokIdent {
		return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("sum expects a property's key, found %s", describeTok(p.tok))}
	}
	key := p.tok.text
	if err := p.advance(); err != nil {
		return nil, err
	}
	if p.tok.kind != tokRParen {
		return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("expected ')', found %s", describeTok(p.tok))}
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	return &Node{kind: nodeSum, place: place, ident: key}, nil
}

// parseLookup parses what follows lookup's '(': a chart's id, ',' and the
// name of a number of its answer, then ',' key ':' value for each key, and
// ')' (VTT-1417).
func (p *parser) parseLookup(wordPos int) (*Node, error) {
	n := &Node{kind: nodeLookup}
	var err error
	if n.chart, err = p.word("lookup expects a chart's id"); err != nil {
		return nil, err
	}
	if p.tok.kind != tokComma {
		return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("expected ',' after lookup's chart, found %s", describeTok(p.tok))}
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	if n.ident, err = p.word("lookup expects the name of a number of the chart's answer"); err != nil {
		return nil, err
	}
	if p.tok.kind != tokComma {
		return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("lookup expects a value for each key of the chart, written key: value, found %s", describeTok(p.tok))}
	}
	for p.tok.kind == tokComma {
		if err := p.advance(); err != nil {
			return nil, err
		}
		key, err := p.parseLookupKey()
		if err != nil {
			return nil, err
		}
		n.keys = append(n.keys, key)
	}
	if p.tok.kind != tokRParen {
		return nil, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("expected ')' or ',', found %s", describeTok(p.tok))}
	}
	n.text = p.lex.src[wordPos : p.tok.pos+1]
	return n, p.advance()
}

// parseLookupKey parses IDENT ':' and the key's value, told by its first
// token: '~' opens a category read, an identifier no '(' follows is a word,
// and anything else is an expression.
func (p *parser) parseLookupKey() (lookupKey, error) {
	name, err := p.word("lookup expects a key's name")
	if err != nil {
		return lookupKey{}, err
	}
	if p.tok.kind != tokColon {
		return lookupKey{}, &ParseError{Pos: p.tok.pos, Msg: fmt.Sprintf("expected ':' after key %q, found %s", name, describeTok(p.tok))}
	}
	if err := p.advance(); err != nil {
		return lookupKey{}, err
	}
	key := lookupKey{name: name}
	if p.tok.kind == tokTilde {
		key.value, err = p.parseRef(tokTilde)
		return key, err
	}
	if p.tok.kind == tokIdent {
		// Read the further token on a copy: the parser keeps one of lookahead.
		ahead := *p.lex
		next, err := ahead.next()
		if err != nil {
			return lookupKey{}, err
		}
		if next.kind != tokLParen {
			key.word, err = p.word("")
			return key, err
		}
	}
	key.value, err = p.parseExpr()
	return key, err
}
