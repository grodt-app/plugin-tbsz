package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/manifest"
	"github.com/grodt-app/grodt/sdk/ui"
)

// memory is the core's storage of the owner's documents, in memory, as the manifest declares its collections: it
// refuses a document without one of its collection's indexed fields, or with one of another type.
type memory struct {
	t       *testing.T
	indexed map[string]map[string]string
	docs    map[string]map[string]json.RawMessage
	writes  []string // every write, as "putDocument <collection> <key>" or "deleteDocument <collection> <key>"
}

func newMemory(t *testing.T) *memory {
	b, err := os.ReadFile("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := manifest.Read("tbsz", b)
	if err != nil {
		t.Fatal(err)
	}
	mem := &memory{t: t, indexed: map[string]map[string]string{}, docs: map[string]map[string]json.RawMessage{}}
	for name, c := range m.Collections {
		mem.indexed[name] = c.Indexed
		mem.docs[name] = map[string]json.RawMessage{}
	}
	return mem
}

func (m *memory) put(col, key string, doc any) error {
	idx, ok := m.indexed[col]
	if !ok {
		return fmt.Errorf("no collection %s", col)
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	var fields map[string]any
	if err := json.Unmarshal(b, &fields); err != nil {
		return err
	}
	for f, typ := range idx {
		if _, ok := fields[f].(string); !ok || typ != "string" {
			return fmt.Errorf("%s %s: the indexed field %s is not a %s: %v", col, key, f, typ, fields[f])
		}
	}
	m.docs[col][key] = b
	m.writes = append(m.writes, "putDocument "+col+" "+key)
	return nil
}

func (m *memory) get(col, key string, doc any) (bool, error) {
	b, ok := m.docs[col][key]
	if !ok {
		return false, nil
	}
	return true, sdk.Document{JSON: b}.Decode(doc)
}

func (m *memory) delete(col, key string) (bool, error) {
	_, ok := m.docs[col][key]
	delete(m.docs[col], key)
	m.writes = append(m.writes, "deleteDocument "+col+" "+key)
	return ok, nil
}

func (m *memory) query(col string, q query) (sdk.Page, error) {
	idx := m.indexed[col]
	field := func(b json.RawMessage, f string) string {
		var fields map[string]any
		json.Unmarshal(b, &fields)
		s, _ := fields[f].(string)
		return s
	}
	var keys []string
	for _, k := range slices.Sorted(maps.Keys(m.docs[col])) {
		ok := true
		for _, w := range q.where {
			if _, declared := idx[w.field]; !declared {
				return sdk.Page{}, fmt.Errorf("%s is not indexed in %s", w.field, col)
			}
			c := strings.Compare(field(m.docs[col][k], w.field), w.value)
			ok = ok && map[string]bool{"eq": c == 0, "lt": c < 0, "lte": c <= 0, "gt": c > 0, "gte": c >= 0}[w.op]
		}
		if ok {
			keys = append(keys, k)
		}
	}
	from, _ := strconv.Atoi(q.cursor)
	limit := cmp.Or(q.limit, 100)
	if limit > 1000 {
		return sdk.Page{}, fmt.Errorf("limit %d", limit)
	}
	var page sdk.Page
	for i := from; i < len(keys) && i < from+limit; i++ {
		page.Documents = append(page.Documents, sdk.Document{Key: keys[i], JSON: m.docs[col][keys[i]]})
	}
	if from+limit < len(keys) {
		page.Next = strconv.Itoa(from + limit)
	}
	return page, nil
}

// marks is every mark kept, by key.
func (m *memory) marks() map[string]Mark {
	out := map[string]Mark{}
	for k, b := range m.docs[colMarks] {
		var mk Mark
		if err := json.Unmarshal(b, &mk); err != nil {
			m.t.Fatal(err)
		}
		out[k] = mk
	}
	return out
}

// books is the owner's ledger, as the plugin reads it: their today; their accounts, each with its brokerage; each
// account's figures, on the days given and the same on every other day (zero when not given); and each account's rows
// paid in and withdrawn.
type books struct {
	t        *testing.T
	day      string
	accounts map[string]sdk.AccountSummary
	worth    map[string]sdk.DateFigures
	worthBy  map[string]map[string]sdk.DateFigures // by account, then day
	money    map[string][]sdk.MoneyRow
	reads    int // the reads of figures and of rows
}

// The owner's accounts in the tests: two at Erste, one at the Kincstár.
const (
	accMain     = "acc-main"
	accSide     = "acc-side"
	accKincstar = "acc-kincstar"
)

func newBooks(t *testing.T) *books {
	b := &books{t: t, day: "2026-11-23", accounts: map[string]sdk.AccountSummary{},
		worth: map[string]sdk.DateFigures{}, worthBy: map[string]map[string]sdk.DateFigures{}, money: map[string][]sdk.MoneyRow{}}
	for _, a := range []sdk.AccountSummary{
		{ID: accMain, Name: "Main", Currency: "HUF", BrokerageID: "brk-erste", Brokerage: "Erste"},
		{ID: accSide, Name: "Side", Currency: "HUF", BrokerageID: "brk-erste", Brokerage: "Erste"},
		{ID: accKincstar, Name: "Állampapír", Currency: "HUF", BrokerageID: "brk-kincstar", Brokerage: "Kincstár"},
	} {
		b.accounts[a.ID] = a
	}
	return b
}

// worthOn sets the account's value in forints, cash included, on every day, and what the core left out of it.
func (b *books) worthOn(account, value string, leftOut ...string) {
	b.worth[account] = sdk.DateFigures{Value: ft(value), Partial: len(leftOut) > 0, LeftOut: leftOut}
}

// worthOnDay sets the account's value in forints, cash included, at the end of day, and what the core left out of it.
func (b *books) worthOnDay(account, day, value string, leftOut ...string) {
	if b.worthBy[account] == nil {
		b.worthBy[account] = map[string]sdk.DateFigures{}
	}
	b.worthBy[account][day] = sdk.DateFigures{Value: ft(value), Partial: len(leftOut) > 0, LeftOut: leftOut}
}

// holdingsOnDay sets the account's figures at the end of day: its cash in forints and its holdings, each made by
// holding; its value is their sum, a holding without a value left out.
func (b *books) holdingsOnDay(account, day, cash string, holdings ...sdk.HoldingFigures) {
	c := ft(cash)
	f := sdk.DateFigures{Value: c, Cash: c, CashByCurrency: []sdk.CurrencyCash{{Currency: "HUF", Amount: c, Value: &c}},
		Holdings: holdings}
	for _, h := range holdings {
		if h.Value != nil {
			f.Value = f.Value.Add(*h.Value)
		}
	}
	if b.worthBy[account] == nil {
		b.worthBy[account] = map[string]sdk.DateFigures{}
	}
	b.worthBy[account][day] = f
}

// holding is a holding of the instrument id named name, worth value and costing cost forints, "" for none.
func holding(id, name, value, cost string) sdk.HoldingFigures {
	return sdk.HoldingFigures{InstrumentID: id, Kind: "equity", Symbol: id, Name: name, Currency: "HUF",
		Quantity: ft("1"), Value: p(value), Cost: p(cost)}
}

// transfer adds to the account a transfer in from the account from, of amount forints; with units, of the instrument
// id named name and costing cost forints, when id is given.
func (b *books) transfer(account, date, from, amount, id, name, cost string) *sdk.MoneyRow {
	r := b.row(account, date, "transferIn", moneyIn, amount)
	other := b.accounts[from]
	r.OtherAccount = &other
	if id != "" {
		r.Units = &sdk.MovedUnits{InstrumentID: id, Kind: "equity", Symbol: id, Name: name, Currency: "HUF",
			Quantity: ft("1"), Cost: ft(cost), CostValue: p(cost)}
	}
	return r
}

// moneyIn and moneyOut say whether a row the fake adds is paid in or withdrawn (sdk.MoneyRow.PaidIn).
const (
	moneyIn  = true
	moneyOut = false
)

// row adds a row paid in (moneyIn) or withdrawn (moneyOut) to the account, of amount forints.
func (b *books) row(account, date, txType string, paidIn bool, amount string) *sdk.MoneyRow {
	v := ft(amount)
	r := sdk.MoneyRow{ID: fmt.Sprintf("row-%d", len(b.money[account])+1), Date: date, Type: txType,
		PaidIn: paidIn, Amount: sdk.Money{Amount: v, Currency: "HUF"}, Value: &v}
	b.money[account] = append(b.money[account], r)
	return &b.money[account][len(b.money[account])-1]
}

func (b *books) today() (string, error) { return b.day, nil }

func (b *books) figures(accountID, currency string, dates ...string) (sdk.AccountFigures, error) {
	b.reads++
	if len(dates) == 0 || len(dates) > sdk.MaxFigureDates || currency != "HUF" {
		b.t.Errorf("figures of %s asked in %q on %v", accountID, currency, dates)
	}
	a, ok := b.accounts[accountID]
	if !ok {
		return sdk.AccountFigures{}, fmt.Errorf("ledger: the owner has no account %q: %w", accountID, sdk.ErrNotFound)
	}
	f := sdk.AccountFigures{Account: a, Currency: currency}
	for _, d := range dates {
		w, ok := b.worthBy[accountID][d]
		if !ok {
			w = b.worth[accountID]
		}
		w.Date = d
		f.Dates = append(f.Dates, w)
	}
	return f, nil
}

func (b *books) paidInAndWithdrawn(accountID, currency, from, to string) (sdk.PaidInAndWithdrawn, error) {
	b.reads++
	if currency != "HUF" || from > to || len(from) != 10 || len(to) != 10 {
		b.t.Errorf("rows of %s asked in %q from %q to %q", accountID, currency, from, to)
	}
	a, ok := b.accounts[accountID]
	if !ok {
		return sdk.PaidInAndWithdrawn{}, fmt.Errorf("ledger: the owner has no account %q: %w", accountID, sdk.ErrNotFound)
	}
	p := sdk.PaidInAndWithdrawn{Account: a, Currency: currency, From: from, To: to, Rows: []sdk.MoneyRow{}}
	for _, r := range b.money[accountID] {
		if r.Date < from || r.Date > to {
			continue
		}
		p.Rows = append(p.Rows, r)
		if r.Value == nil && !slices.Contains(p.LeftOut, r.Unconverted) {
			p.Partial, p.LeftOut = true, append(p.LeftOut, r.Unconverted)
		}
	}
	return p, nil
}

// reader reads views and action results as the core does: strictly, with the SDK's reader.
type reader struct{ t *testing.T }

func (r reader) view(v sdk.View, err error) *ui.ReadTree {
	t := r.t
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if v.Nodes == nil {
		v.Nodes = []sdk.Element{} // as sdk.Plugin.View sends it
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ui.ReadView(b)
	if err != nil {
		t.Fatalf("the core refuses the view: %v\n%s", err, b)
	}
	return got
}

func (r reader) result(res sdk.ActionResult, err error) sdk.ActionResult {
	t := r.t
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ui.ReadActionResult(b)
	if err != nil {
		t.Fatalf("the core refuses the result: %v\n%s", err, b)
	}
	return got
}

// shown is what a view shows, one line each: "# heading", a text, "label: value" for a stat, "title | detail | value
// | second value" for a row, "[label] → target" for a button, and "form → target" with "field name (type) = value"
// for a form; with its rows, buttons and form fields.
func shown(v *ui.ReadTree) []string {
	var lines []string
	for _, n := range v.Nodes {
		showNode(n, &lines)
	}
	return lines
}

func showNode(n sdk.Node, lines *[]string) {
	switch n.Type {
	case "Heading":
		*lines = append(*lines, "# "+wordsOf(n.Props["children"]))
	case "Text":
		*lines = append(*lines, wordsOf(n.Props["children"]))
	case "PageHeader":
		line := "# " + wordsOf(n.Props["title"])
		if lineWords := wordsOf(n.Props["line"]); lineWords != "" {
			line += " | " + lineWords
		}
		if chip, ok := n.Props["chip"].(sdk.Node); ok {
			line += " [" + compact(chip) + "]"
		}
		if action, ok := n.Props["action"].(sdk.Node); ok {
			line += " (" + compact(action) + ")"
		}
		if menu, ok := n.Props["menu"].([]map[string]any); ok {
			for _, item := range menu {
				label := wordsOf(item["label"])
				if tone, _ := item["tone"].(string); tone != "" {
					label += " (" + tone + ")"
				}
				if tg, ok := item["onSelect"].(sdk.Target); ok {
					line += " menu:" + label + " → " + target(tg)
				} else {
					line += " menu:" + label
				}
			}
		}
		*lines = append(*lines, line)
	case "Section":
		line := "# " + wordsOf(n.Props["title"])
		if badge, ok := n.Props["badge"].(sdk.Node); ok {
			line += " [" + compact(badge) + "]"
		}
		*lines = append(*lines, line)
		for _, c := range childrenOf(n) {
			showNode(c, lines)
		}
	case "Group":
		*lines = append(*lines, "# "+wordsOf(n.Props["title"]))
		for _, c := range childrenOf(n) {
			showNode(c, lines)
		}
	case "GroupRow":
		line := wordsOf(n.Props["label"]) + ": " + wordsOf(n.Props["value"])
		if hint := wordsOf(n.Props["hint"]); hint != "" {
			line += " (" + hint + ")"
		}
		if tg, ok := n.Props["onPress"].(sdk.Target); ok {
			line += " → " + target(tg)
		}
		*lines = append(*lines, line)
	case "Notice":
		*lines = append(*lines, wordsOf(n.Props["children"]))
	case "Inline":
		if justify, _ := n.Props["justify"].(string); justify == "between" {
			children := childrenOf(n)
			if len(children) == 2 {
				label := wordsOf(children[0].Props["children"])
				value, dir := valueOfNode(children[1])
				line := label + ": " + value
				if dir != "" {
					line += " (" + dir + ")"
				}
				*lines = append(*lines, line)
				return
			}
		}
		var parts []string
		for _, c := range childrenOf(n) {
			parts = append(parts, compact(c))
		}
		*lines = append(*lines, strings.Join(parts, " | "))
	case "Stack":
		*lines = append(*lines, compact(n))
	case "Badge":
		*lines = append(*lines, wordsOf(n.Props["children"]))
	case "Figure":
		text, dir := valueOfNode(n)
		line := text
		if dir != "" {
			line += " (" + dir + ")"
		}
		*lines = append(*lines, line)
	case "IconButton":
		*lines = append(*lines, compact(n))
	case "List":
		for _, item := range itemsOf(n) {
			line := strings.Join([]string{wordsOf(item["title"]), wordsOf(item["detail"]), rowValue(item["value"]), rowSecond(item["value"])}, " | ")
			if tg, ok := item["onPress"].(sdk.Target); ok {
				line += " → " + target(tg)
			}
			*lines = append(*lines, line)
		}
	case "Button":
		*lines = append(*lines, "["+wordsOf(n.Props["children"])+"] → "+target(targetOf(n.Props["onPress"])))
	case "Form":
		line := "form"
		if on, _ := n.Props["onChange"].(bool); on {
			line += " (live)"
		}
		children := childrenOf(n)
		var submitLabel string
		for _, c := range children {
			if c.Type == "Submit" {
				submitLabel = wordsOf(c.Props["children"])
			}
		}
		if tg, ok := n.Props["onSubmit"].(sdk.Target); ok {
			line += " [" + submitLabel + "] → " + target(tg)
		}
		*lines = append(*lines, line)
		for _, c := range children {
			if c.Type == "Submit" {
				continue
			}
			showField(c, lines)
		}
	default:
		*lines = append(*lines, fmt.Sprintf("%s %#v", n.Type, n.Props))
	}
}

func childrenOf(n sdk.Node) []sdk.Node {
	children, _ := n.Props["children"].([]sdk.Node)
	return children
}

// compact is a node as it shows inside another: words, a badge's words, "[label] → target" for a button, and for a
// stack of a label and a value, "label: value".
func compact(n sdk.Node) string {
	switch n.Type {
	case "Heading":
		return "# " + wordsOf(n.Props["children"])
	case "Text", "Badge":
		return wordsOf(n.Props["children"])
	case "Button":
		return "[" + wordsOf(n.Props["children"]) + "] → " + target(targetOf(n.Props["onPress"]))
	case "IconButton":
		icon, _ := n.Props["icon"].(string)
		return icon + " " + wordsOf(n.Props["label"]) + " → " + target(targetOf(n.Props["onPress"]))
	case "Figure":
		text, dir := valueOfNode(n)
		if dir != "" {
			return text + " (" + dir + ")"
		}
		return text
	case "Stack":
		children := childrenOf(n)
		var parts []string
		for _, c := range children {
			parts = append(parts, compact(c))
		}
		if len(parts) == 2 {
			return parts[0] + ": " + parts[1]
		}
		return strings.Join(parts, " | ")
	case "Inline":
		var parts []string
		for _, c := range childrenOf(n) {
			parts = append(parts, compact(c))
		}
		return strings.Join(parts, " | ")
	}
	return n.Type
}

func showField(n sdk.Node, lines *[]string) {
	switch n.Type {
	case "AccountField", "TextField", "SelectField":
		*lines = append(*lines, "  "+field(n))
	case "FieldGroup":
		*lines = append(*lines, "  group: "+wordsOf(n.Props["title"]))
		for _, c := range childrenOf(n) {
			showField(c, lines)
		}
	default:
		showNode(n, lines)
	}
}

func field(n sdk.Node) string {
	name, _ := n.Props["name"].(string)
	label := wordsOf(n.Props["label"])
	value := "-"
	if v, ok := n.Props["defaultValue"].(string); ok && v != "" {
		value = v
	}
	switch n.Type {
	case "AccountField":
		return name + " (account) " + label + " = " + value
	case "TextField":
		return name + " (text) " + label + " = " + value
	case "SelectField":
		var opts []string
		if options, ok := n.Props["options"].([]sdk.Option); ok {
			for _, o := range options {
				opts = append(opts, o.Value+":"+o.Label)
			}
		}
		return name + " (select " + strings.Join(opts, ",") + ") " + label + " = " + value
	}
	return fmt.Sprintf("%T", n)
}

func wordsOf(v any) string {
	ws, ok := v.(sdk.Words)
	if !ok {
		return ""
	}
	var b strings.Builder
	for i := range ws {
		b.WriteString(val(&ws[i]))
	}
	return b.String()
}

func val(x *sdk.Value) string {
	switch {
	case x == nil:
		return ""
	case x.Text != nil:
		return *x.Text
	case x.Date != nil:
		return "date " + *x.Date
	case x.Ratio != nil:
		return "ratio " + x.Ratio.String()
	case x.Number != nil:
		return x.Number.String()
	}
	if x.Amount == nil || x.Currency == nil {
		return ""
	}
	return x.Amount.String() + " " + *x.Currency
}

func itemsOf(n sdk.Node) []map[string]any {
	items, _ := n.Props["items"].([]map[string]any)
	return items
}

func targetOf(v any) sdk.Target {
	tg, _ := v.(sdk.Target)
	return tg
}

// valueOfNode is a value node's words and, for a figure, its direction.
func valueOfNode(n sdk.Node) (string, string) {
	if n.Type == "Figure" {
		fig, _ := n.Props["figure"].(map[string]any)
		dir, _ := fig["direction"].(string)
		return wordsOf(fig["text"]), dir
	}
	return wordsOf(n.Props["children"]), ""
}

func rowValue(v any) string {
	node, ok := v.(sdk.Node)
	if !ok {
		return ""
	}
	if node.Type == "Stack" {
		children, _ := node.Props["children"].([]sdk.Node)
		if len(children) == 0 {
			return ""
		}
		text, _ := valueOfNode(children[0])
		return text
	}
	text, dir := valueOfNode(node)
	if dir != "" && node.Type == "Figure" {
		// A row's figure keeps its direction in the second column's style; shown plain here.
		_ = dir
	}
	return text
}

func rowSecond(v any) string {
	node, ok := v.(sdk.Node)
	if !ok || node.Type != "Stack" {
		return ""
	}
	children, _ := node.Props["children"].([]sdk.Node)
	if len(children) < 2 {
		return ""
	}
	text, _ := valueOfNode(children[1])
	return text
}

func target(t sdk.Target) string {
	name := "view "
	if t.Action != nil {
		name = "action " + *t.Action
	} else if t.View != nil {
		name += *t.View
	}
	for _, k := range slices.Sorted(maps.Keys(t.Params)) {
		name += " " + k + "=" + t.Params[k]
	}
	if t.Sheet != nil {
		name += " sheet=" + *t.Sheet
	}
	if t.Confirmation != nil {
		name += " confirm=" + t.Confirmation.Title + " | " + t.Confirmation.Line + " | " + t.Confirmation.Label
	}
	return name
}
