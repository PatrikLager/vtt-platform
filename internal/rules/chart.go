package rules

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
)

type chartJSON struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Visibility  *string        `json:"visibility"`
	Keys        []chartKeyJSON `json:"keys"`
	// A pointer, and pointers in it: nothing of an answer has a default.
	Answer *chartAnswerJSON  `json:"answer"`
	Rows   []json.RawMessage `json:"rows"`
}

type chartKeyJSON struct {
	Name     string    `json:"name"`
	Number   *bool     `json:"number"`
	Category *string   `json:"category"`
	Words    *[]string `json:"words"`
}

type chartAnswerJSON struct {
	Word    *bool     `json:"word"`
	Numbers *[]string `json:"numbers"`
}

// chartRows is one list of rows, entered by one key: a number by upTo,
// ascending, the row after them all open, and a word by at. The list holds
// answers under a chart's last key and inner, a list for each row, before it.
type chartRows struct {
	upTo    []int
	at      map[string]int
	answers []chartAnswer
	inner   []chartRows
}

// chartAnswer is one answer as written, numbers in the order of Chart.Numbers.
type chartAnswer struct {
	word    string
	numbers []*Expr
}

// The fields of a row that say which of its key's values it is for.
const (
	rowUpTo = "up_to"
	rowIs   = "is"
)

// chartFields are a chart file's fields as the format spells them (VTT-1436).
var chartFields = []string{"id", "name", "description", "visibility", "keys", "answer", "rows"}

// rowWords are the fields of a row no number of an answer may be named.
var rowWords = []string{rowUpTo, rowIs, "word", "answers"}

const (
	openRow       = "must not be set: the last row is open"
	onlyLastOpen  = "must be set: only the last row is open"
	answersNumber = ": an answer's number reads the chart's number keys, as $name, and nothing else"
)

// loadCharts reads every file of dir against the properties declared, and
// answers the charts and their files, each keyed by id (VTT-1432).
func loadCharts(dir string, props []Property) (map[string]*Chart, map[string]string, error) {
	paths, err := jsonFilesIn(dir)
	if err != nil {
		return nil, nil, err
	}
	charts, files := map[string]*Chart{}, map[string]string{}
	for _, path := range paths {
		l := &chartLoader{path: path, props: props}
		if err := l.load(); err != nil {
			return nil, nil, err
		}
		if earlier, dup := files[l.chart.ID]; dup {
			return nil, nil, fieldErr(path, "id", fmt.Sprintf("duplicate chart id %q, declared by %s", l.chart.ID, earlier))
		}
		charts[l.chart.ID], files[l.chart.ID] = l.chart, path
	}
	return charts, files, nil
}

// chartLoader reads one file of charts/. categories holds, for each key of
// the chart, the category it names, or nil.
type chartLoader struct {
	path       string
	props      []Property
	chart      *Chart
	categories []*Property
}

// writtenName refuses text, the what of the chart, unless an expression can
// write it and an event can hold it.
func (l *chartLoader) writtenName(field, what, text string) error {
	if !isValidIdentName(text) {
		return fieldErr(l.path, field, fmt.Sprintf("%s %q must match ^[A-Za-z_][A-Za-z0-9_]*$: an expression writes it", what, text))
	}
	if len(text) > maxIDBytes {
		return fieldErr(l.path, field, fmt.Sprintf("must be at most %d bytes, got %d", maxIDBytes, len(text)))
	}
	return nil
}

func (l *chartLoader) load() error {
	var raw chartJSON
	if err := decodeStrict(l.path, &raw); err != nil {
		return err
	}
	written, err := os.ReadFile(l.path)
	if err != nil {
		return fmt.Errorf("rules: %s: %w", l.path, err)
	}
	if key, twice := duplicateKey(written); twice {
		return fieldErr(l.path, key, "is written twice: a chart holds a field once")
	}
	var fields map[string]json.RawMessage
	if err := json.NewDecoder(bytes.NewReader(written)).Decode(&fields); err != nil {
		return fmt.Errorf("rules: %s: %w", l.path, err)
	}
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		if !slices.Contains(chartFields, key) {
			return fieldErr(l.path, key, "is not a field of a chart, which holds "+listed(chartFields))
		}
	}
	l.chart = &Chart{ID: raw.ID, Name: raw.Name, Description: raw.Description}
	if raw.ID == "" {
		return fieldErr(l.path, "id", "must not be empty")
	}
	if err := l.writtenName("id", "id", raw.ID); err != nil {
		return err
	}
	if raw.Name == "" {
		return fieldErr(l.path, "name", "must not be empty")
	}
	if raw.Description == "" {
		return fieldErr(l.path, "description", "must not be empty")
	}
	if raw.Visibility == nil {
		return fieldErr(l.path, "visibility", `must be set, "seen" or "dm": a chart states who reads its rows`)
	}
	if *raw.Visibility != ChartSeen && *raw.Visibility != ChartDM {
		return fieldErr(l.path, "visibility", fmt.Sprintf(`must be "seen" or "dm", got %q`, *raw.Visibility))
	}
	l.chart.Visibility = *raw.Visibility
	if len(raw.Keys) != 1 && len(raw.Keys) != 2 {
		return fieldErr(l.path, "keys", "must hold one key or two")
	}
	for i, key := range raw.Keys {
		if err := l.key(fmt.Sprintf("keys[%d]", i), key); err != nil {
			return err
		}
	}
	if err := l.answerForm(raw.Answer); err != nil {
		return err
	}
	rows, err := l.rows("rows", raw.Rows, 0)
	l.chart.rows, l.chart.RowsWritten = rows, raw.Rows
	return err
}

// key checks one key, which states exactly one of the three kinds, and adds
// it to the chart.
func (l *chartLoader) key(field string, raw chartKeyJSON) error {
	if err := l.writtenName(field+".name", "key name", raw.Name); err != nil {
		return err
	}
	if slices.ContainsFunc(l.chart.Keys, func(k ChartKey) bool { return k.Name == raw.Name }) {
		return fieldErr(l.path, field+".name", fmt.Sprintf("duplicate key name %q", raw.Name))
	}
	kinds := 0
	for _, stated := range []bool{raw.Number != nil, raw.Category != nil, raw.Words != nil} {
		if stated {
			kinds++
		}
	}
	if kinds != 1 {
		return fieldErr(l.path, field, `must state exactly one of "number", "category" and "words"`)
	}
	key := ChartKey{Name: raw.Name}
	var category *Property
	// Keep these ifs, never a switch (tools/mutation-scope.md).
	if raw.Number != nil {
		if !*raw.Number {
			return fieldErr(l.path, field+".number", `must be true: a key of another kind states its "category" or its "words"`)
		}
		key.Number = true
	}
	if raw.Category != nil {
		at := slices.IndexFunc(l.props, func(p Property) bool { return p.Key == *raw.Category })
		if at < 0 {
			return fieldErr(l.path, field+".category", fmt.Sprintf("names %q, which no property declares", *raw.Category))
		}
		category = &l.props[at]
		if category.Type != PropertyCategory {
			return fieldErr(l.path, field+".category", fmt.Sprintf("names %s property %q; a key is a category the ruleset declares", category.Type, category.Key))
		}
		key.Category = category.Key
	}
	if raw.Words != nil {
		if len(*raw.Words) == 0 {
			return fieldErr(l.path, field+".words", "must hold at least one word")
		}
		for i, word := range *raw.Words {
			at := fmt.Sprintf("%s.words[%d]", field, i)
			if err := l.writtenName(at, "word", word); err != nil {
				return err
			}
			if slices.Contains(key.Words, word) {
				return fieldErr(l.path, at, fmt.Sprintf("duplicate word %q", word))
			}
			key.Words = append(key.Words, word)
		}
	}
	l.chart.Keys, l.categories = append(l.chart.Keys, key), append(l.categories, category)
	return nil
}

// answerForm checks what the chart states every answer to hold.
func (l *chartLoader) answerForm(raw *chartAnswerJSON) error {
	if raw == nil {
		return fieldErr(l.path, "answer", mustBeSet)
	}
	if raw.Word == nil {
		return fieldErr(l.path, "answer.word", "must be set, true or false")
	}
	if raw.Numbers == nil {
		return fieldErr(l.path, "answer.numbers", "must be set, [] for an answer of no number")
	}
	if !*raw.Word && len(*raw.Numbers) == 0 {
		return fieldErr(l.path, "answer", "must hold a word or a number")
	}
	l.chart.Word = *raw.Word
	for i, name := range *raw.Numbers {
		at := fmt.Sprintf("answer.numbers[%d]", i)
		if slices.Contains(rowWords, name) {
			return fieldErr(l.path, at, fmt.Sprintf("%q is a field of a row and names no number", name))
		}
		if err := l.writtenName(at, "number name", name); err != nil {
			return err
		}
		if slices.Contains(l.chart.Numbers, name) {
			return fieldErr(l.path, at, fmt.Sprintf("duplicate number name %q", name))
		}
		l.chart.Numbers = append(l.chart.Numbers, name)
	}
	return nil
}

// rows reads the list written under field for the chart's key at depth: its
// fields, then which value each row is for, then what each row holds.
func (l *chartLoader) rows(field string, written []json.RawMessage, depth int) (chartRows, error) {
	if len(written) == 0 {
		return chartRows{}, fieldErr(l.path, field, "must hold a row")
	}
	last := depth == len(l.chart.Keys)-1
	held := []string{"answers"}
	if last {
		held = l.chart.Numbers
		if l.chart.Word {
			held = append([]string{"word"}, held...)
		}
	}
	list := make([]map[string]json.RawMessage, len(written))
	for i, raw := range written {
		at := fmt.Sprintf("%s[%d]", field, i)
		if json.Unmarshal(raw, &list[i]) != nil || list[i] == nil {
			return chartRows{}, fieldErr(l.path, at, "must be an object holding a row")
		}
		if key, twice := duplicateKey(raw); twice {
			return chartRows{}, fieldErr(l.path, at+"."+key, "is written twice: a row holds a field once")
		}
		for _, key := range slices.Sorted(maps.Keys(list[i])) {
			if key != rowUpTo && key != rowIs && !slices.Contains(held, key) {
				return chartRows{}, fieldErr(l.path, at+"."+key, "is not a field of this row, which holds "+listed(append([]string{rowUpTo, rowIs}, held...)))
			}
		}
	}
	out, err := l.entered(field, list, depth)
	if err != nil {
		return chartRows{}, err
	}
	for i, fields := range list {
		at := fmt.Sprintf("%s[%d]", field, i)
		if last {
			answer, err := l.answer(at, fields)
			if err != nil {
				return chartRows{}, err
			}
			out.answers = append(out.answers, answer)
			continue
		}
		inner, err := l.answers(at+".answers", fields["answers"], depth+1)
		if err != nil {
			return chartRows{}, err
		}
		out.inner = append(out.inner, inner)
	}
	return out, nil
}

// listed is words, each quoted, as a sentence lists them.
func listed(words []string) string {
	shown := make([]string, 0, len(words))
	for _, word := range words {
		shown = append(shown, fmt.Sprintf("%q", word))
	}
	if len(shown) == 1 {
		return shown[0]
	}
	return strings.Join(shown[:len(shown)-1], ", ") + " and " + shown[len(shown)-1]
}

func (l *chartLoader) answers(field string, raw json.RawMessage, depth int) (chartRows, error) {
	if raw == nil {
		return chartRows{}, fieldErr(l.path, field, "must be set: a row of a chart of two keys holds its answers")
	}
	var written []json.RawMessage
	if json.Unmarshal(raw, &written) != nil || written == nil {
		return chartRows{}, fieldErr(l.path, field, "must be a list of answers")
	}
	return l.rows(field, written, depth)
}

// entered answers how list is entered by the chart's key at depth, each kind
// of key by its own check. Keep these ifs, never a switch
// (tools/mutation-scope.md).
func (l *chartLoader) entered(field string, list []map[string]json.RawMessage, depth int) (chartRows, error) {
	key := l.chart.Keys[depth]
	if key.Number {
		return l.byNumber(field, key, list)
	}
	byIs, byUpTo := false, false
	for _, fields := range list {
		_, is := fields[rowIs]
		_, upTo := fields[rowUpTo]
		byIs, byUpTo = byIs || is, byUpTo || upTo
	}
	values := key.Words
	if category := l.categories[depth]; category != nil {
		values = nil
		for _, v := range category.Values {
			values = append(values, v.Key)
		}
		if !byIs && category.Ordered {
			return l.byBands(field, key, category, list)
		}
	}
	if !byIs && byUpTo {
		return chartRows{}, fieldErr(l.path, field, fmt.Sprintf("is written by %q, and key %q is no ordered category: write a row for each value by %q", rowUpTo, key.Name, rowIs))
	}
	if !byIs {
		return chartRows{}, fieldErr(l.path, field, fmt.Sprintf("writes no row by %q, and key %q is no ordered category: a row is written for each value by %q", rowIs, key.Name, rowIs))
	}
	return l.byValue(field, key, values, list)
}

// byNumber reads rows whose up_to ascend, the last of them open.
func (l *chartLoader) byNumber(field string, key ChartKey, list []map[string]json.RawMessage) (chartRows, error) {
	var out chartRows
	for i, fields := range list {
		at := fmt.Sprintf("%s[%d]", field, i)
		if _, is := fields[rowIs]; is {
			return out, fieldErr(l.path, at+"."+rowIs, fmt.Sprintf("key %q is a number: its rows are written by %q", key.Name, rowUpTo))
		}
		raw, bounded, err := l.bound(at, fields, i == len(list)-1)
		if err != nil || !bounded {
			return out, err
		}
		var n int
		if json.Unmarshal(raw, &n) != nil || string(raw) == "null" {
			return out, fieldErr(l.path, at+"."+rowUpTo, wholeNumber)
		}
		if i > 0 && n <= out.upTo[i-1] {
			return out, fieldErr(l.path, at+"."+rowUpTo, "must be above the up_to before it")
		}
		out.upTo = append(out.upTo, n)
	}
	return out, nil
}

// bound answers the up_to of the row at, which every row but the last holds.
func (l *chartLoader) bound(at string, fields map[string]json.RawMessage, last bool) (json.RawMessage, bool, error) {
	raw, bounded := fields[rowUpTo]
	if last && bounded {
		return nil, false, fieldErr(l.path, at+"."+rowUpTo, openRow)
	}
	if !last && !bounded {
		return nil, false, fieldErr(l.path, at+"."+rowUpTo, onlyLastOpen)
	}
	return raw, bounded, nil
}

// byBands reads rows that each reach up to a value later in category's order
// than the row before, the last of them open and taking every value left.
func (l *chartLoader) byBands(field string, key ChartKey, category *Property, list []map[string]json.RawMessage) (chartRows, error) {
	out := chartRows{at: map[string]int{}}
	next := 0
	for i, fields := range list {
		at := fmt.Sprintf("%s[%d]", field, i)
		raw, bounded, err := l.bound(at, fields, i == len(list)-1)
		if err != nil {
			return out, err
		}
		end := len(category.Values) - 1
		if bounded {
			value, err := textField(l.path, at+"."+rowUpTo, raw)
			if err != nil {
				return out, err
			}
			if end = category.place(value); end < 0 {
				return out, fieldErr(l.path, at+"."+rowUpTo, fmt.Sprintf("%q is no value of key %q", value, key.Name))
			}
			if end < next {
				return out, fieldErr(l.path, at+"."+rowUpTo, fmt.Sprintf("%q is not after %q in the order of category %q", value, category.Values[next-1].Key, category.Key))
			}
		}
		for ; next <= end; next++ {
			out.at[category.Values[next].Key] = i
		}
	}
	return out, nil
}

// byValue reads rows that each name one of values, every value once.
func (l *chartLoader) byValue(field string, key ChartKey, values []string, list []map[string]json.RawMessage) (chartRows, error) {
	out := chartRows{at: map[string]int{}}
	for i, fields := range list {
		at := fmt.Sprintf("%s[%d]", field, i)
		raw, is := fields[rowIs]
		if _, upTo := fields[rowUpTo]; upTo {
			if is {
				return out, fieldErr(l.path, at+"."+rowUpTo, fmt.Sprintf("stands beside %q: a row is for one value, or reaches up to one", rowIs))
			}
			return out, fieldErr(l.path, at+"."+rowUpTo, fmt.Sprintf("stands in a list written by %q: a list is written one way throughout", rowIs))
		}
		if !is {
			return out, fieldErr(l.path, at+"."+rowIs, fmt.Sprintf("must be set: every row of a list written by %q names its value", rowIs))
		}
		value, err := textField(l.path, at+"."+rowIs, raw)
		if err != nil {
			return out, err
		}
		if !slices.Contains(values, value) {
			return out, fieldErr(l.path, at+"."+rowIs, fmt.Sprintf("%q is no value of key %q", value, key.Name))
		}
		if _, given := out.at[value]; given {
			return out, fieldErr(l.path, at+"."+rowIs, fmt.Sprintf("gives value %q a second row", value))
		}
		out.at[value] = i
	}
	for _, value := range values {
		if _, given := out.at[value]; !given {
			return out, fieldErr(l.path, field, fmt.Sprintf("holds no row for value %q of key %q", value, key.Name))
		}
	}
	return out, nil
}

// answer reads the word and the numbers the chart states, each of the row at.
func (l *chartLoader) answer(at string, fields map[string]json.RawMessage) (chartAnswer, error) {
	var out chartAnswer
	if l.chart.Word {
		raw, written := fields["word"]
		if !written {
			return out, fieldErr(l.path, at+".word", mustBeSet)
		}
		word, err := textField(l.path, at+".word", raw)
		if err != nil {
			return out, err
		}
		if err := checkLabel(l.path, at+".word", word); err != nil {
			return out, err
		}
		out.word, l.chart.Labels = word, appendNew(l.chart.Labels, word)
	}
	for _, name := range l.chart.Numbers {
		field := at + "." + name
		raw, written := fields[name]
		if !written {
			return out, fieldErr(l.path, field, mustBeSet)
		}
		src, err := textField(l.path, field, raw)
		if err != nil {
			return out, err
		}
		e, err := l.number(field, src)
		if err != nil {
			return out, err
		}
		out.numbers = append(out.numbers, e)
	}
	return out, nil
}

// number parses an answer's number, an expression of the chart's number keys
// alone (VTT-1414).
func (l *chartLoader) number(field, src string) (*Expr, error) {
	e, err := Parse(src)
	if err != nil {
		return nil, fieldErr(l.path, field, err.Error())
	}
	held := ""
	if e.HasDice() {
		held = "holds a die"
	}
	for _, n := range slices.Concat(e.nodes(nodeSum), e.readings(), e.lookups()) {
		if held == "" {
			held = "holds " + n.written()
		}
	}
	for _, ref := range e.ScopedRefs() {
		if held == "" {
			held = "reads " + ref.String()
		}
	}
	if held != "" {
		return nil, fieldErr(l.path, field, held+answersNumber)
	}
	for _, name := range e.Names() {
		if !slices.ContainsFunc(l.chart.Keys, func(k ChartKey) bool { return k.Number && k.Name == name }) {
			return nil, fieldErr(l.path, field, fmt.Sprintf("reads $%s, which is no number key of the chart", name)+answersNumber)
		}
	}
	return e, nil
}

// Lookup is what c answers given, one value for each key of c in its order:
// the row each value falls in, and that row's numbers computed from the
// number keys (VTT-1432, VTT-1414).
func (c *Chart) Lookup(given []KeyValue) (Answer, error) {
	if len(given) != len(c.Keys) {
		return Answer{}, fmt.Errorf("rules: chart %q: is looked up by %d key(s), and %d value(s) were given", c.ID, len(c.Keys), len(given))
	}
	rows, row := &c.rows, 0
	for i, key := range c.Keys {
		if i > 0 {
			rows = &rows.inner[row]
		}
		var held bool
		if row, held = rows.row(key, given[i]); !held {
			return Answer{}, fmt.Errorf("rules: chart %q: %q is no value of key %q", c.ID, given[i].Word, key.Name)
		}
	}
	answer := rows.answers[row]
	out := Answer{Word: answer.word}
	for i, e := range answer.numbers {
		v, err := evalTree(e.root, func(n *Node) (int, error) { return c.keyed(n, given) }, nil)
		if err != nil {
			return Answer{}, fmt.Errorf("rules: chart %q: number %q: %w", c.ID, c.Numbers[i], err)
		}
		out.Numbers = append(out.Numbers, v)
	}
	return out, nil
}

// keyed is the number given the key n names. Hand it a name alone: Load
// lets an answer's number read nothing else.
func (c *Chart) keyed(n *Node, given []KeyValue) (int, error) {
	at := slices.IndexFunc(c.Keys, func(k ChartKey) bool { return k.Name == n.ident })
	if n.kind != nodeName || at < 0 {
		return 0, fmt.Errorf("rules: expr: an answer's number reads the chart's number keys alone")
	}
	return given[at].Number, nil
}

// row is the place of the row v falls in, and whether there is one.
func (r *chartRows) row(key ChartKey, v KeyValue) (int, bool) {
	if !key.Number {
		at, held := r.at[v.Word]
		return at, held
	}
	for i, upTo := range r.upTo {
		if v.Number <= upTo {
			return i, true
		}
	}
	return len(r.upTo), true
}
