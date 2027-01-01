package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/ui"
	"github.com/shopspring/decimal"
)

func overviewOf(t *testing.T, m *memory, b *books) string {
	t.Helper()
	return strings.Join(shown(reader{t}.view(overview(m, b, sdk.ViewRequest{}))), "\n")
}

func overviewTree(t *testing.T, m *memory, b *books) *ui.ReadTree {
	t.Helper()
	return reader{t}.view(overview(m, b, sdk.ViewRequest{}))
}

func sectionsOf(tree *ui.ReadTree) []sdk.Node {
	var out []sdk.Node
	for _, n := range tree.Nodes {
		if n.Type == "Section" {
			out = append(out, n)
		}
	}
	return out
}

func sectionItems(section sdk.Node) []map[string]any {
	children := childrenOf(section)
	if len(children) != 1 || children[0].Type != "List" {
		return nil
	}
	return itemsOf(children[0])
}

func wordsProp(v any) sdk.Words {
	ws, _ := v.(sdk.Words)
	return ws
}

// headerPlus is the header's + action, checked as the overview's first node in every case below that has one.
func checkHeaderPlus(t *testing.T, tree *ui.ReadTree) {
	t.Helper()
	if len(tree.Nodes) == 0 || tree.Nodes[0].Type != "PageHeader" {
		t.Fatalf("nodes = %v, want a PageHeader first", tree.Nodes)
	}
	header := tree.Nodes[0]
	if got := wordsOf(header.Props["title"]); got != "TBSZ" {
		t.Errorf("the header's title = %q, want TBSZ", got)
	}
	action, ok := header.Props["action"].(sdk.Node)
	if !ok || action.Type != "IconButton" {
		t.Fatalf("the header's action = %#v, want an IconButton", header.Props["action"])
	}
	if icon, _ := action.Props["icon"].(string); icon != "plus" {
		t.Errorf("the header's icon = %q, want plus", icon)
	}
	if got := wordsOf(action.Props["label"]); got != "Mark an account as TBSZ" {
		t.Errorf("the header's label = %q", got)
	}
	tg := targetOf(action.Props["onPress"])
	if tg.View == nil || *tg.View != markViewName {
		t.Errorf("the header's + opens %v, want view %s", tg, markViewName)
	}
	if tg.Sheet == nil || *tg.Sheet != "Mark an account as TBSZ" {
		t.Errorf("the header's sheet = %v, want %q", tg.Sheet, "Mark an account as TBSZ")
	}
}

func TestOverviewWithNoTBSZ(t *testing.T) {
	tree := overviewTree(t, newMemory(t), newBooks(t))
	checkHeaderPlus(t, tree)
	if len(tree.Nodes) != 3 {
		t.Fatalf("nodes = %d, want header, intro and button:\n%s", len(tree.Nodes), strings.Join(shown(tree), "\n"))
	}
	if tree.Nodes[1].Type != "Text" || !strings.Contains(wordsOf(tree.Nodes[1].Props["children"]), "Mark an account as TBSZ to follow its lock periods.") {
		t.Errorf("the intro = %#v", tree.Nodes[1])
	}
	button := tree.Nodes[2]
	if button.Type != "Button" || wordsOf(button.Props["children"]) != "Mark an account as TBSZ" {
		t.Errorf("the button = %#v", button)
	}
	if variant, _ := button.Props["variant"].(string); variant != "primary" {
		t.Errorf("the button's variant = %q, want primary", variant)
	}
	tg := targetOf(button.Props["onPress"])
	if tg.View == nil || *tg.View != markViewName || tg.Sheet == nil || *tg.Sheet != "Mark an account as TBSZ" {
		t.Errorf("the button's target = %#v", tg)
	}
}

// TestOverviewSectionsBadgesDetails: a year whose TBSZs are all in one phase carries that phase as the section's
// badge and brokerage alone as each row's detail; a year of mixed phases has no badge, and each row's detail carries
// its own phase.
func TestOverviewSectionsBadgesDetails(t *testing.T) {
	for _, c := range []struct {
		name    string
		setup   func(m *memory, b *books)
		year    string
		badge   string // "" for none
		details []string
	}{
		{
			name: "two of 2025 in one phase",
			setup: func(m *memory, b *books) {
				marked(t, m, b, accMain, "2025", extensionAutomatic, extendedWhole, "no")
				marked(t, m, b, accSide, "2025", extensionAutomatic, extendedWhole, "no")
			},
			year: "2025", badge: "Three-year period", details: []string{"Erste", "Erste"},
		},
		{
			name: "one running and one broken in 2024",
			setup: func(m *memory, b *books) {
				marked(t, m, b, accMain, "2024", extensionAutomatic, extendedWhole, "yes")
				marked(t, m, b, accSide, "2024", extensionAutomatic, extendedWhole, "yes")
				b.row(accSide, "2024-03-01", "deposit", moneyIn, "1000000")
				b.row(accSide, "2026-02-10", "withdrawal", moneyOut, "100000")
				b.worthOnDay(accSide, "2026-02-10", "1200000")
			},
			year: "2024", badge: "", details: []string{"Erste · Three-year period", "Erste · Broken"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			m, b := newMemory(t), newBooks(t)
			c.setup(m, b)
			tree := overviewTree(t, m, b)
			checkHeaderPlus(t, tree)
			sections := sectionsOf(tree)
			if len(sections) != 1 {
				t.Fatalf("sections = %d, want one:\n%s", len(sections), strings.Join(shown(tree), "\n"))
			}
			section := sections[0]
			if got := wordsOf(section.Props["title"]); got != c.year {
				t.Errorf("the section's title = %q, want %q", got, c.year)
			}
			badge, hasBadge := section.Props["badge"].(sdk.Node)
			if c.badge == "" {
				if hasBadge {
					t.Errorf("the section's badge = %#v, want none", badge)
				}
			} else if !hasBadge || wordsOf(badge.Props["children"]) != c.badge {
				t.Errorf("the section's badge = %#v, want %q", section.Props["badge"], c.badge)
			}
			items := sectionItems(section)
			if len(items) != len(c.details) {
				t.Fatalf("items = %d, want %d", len(items), len(c.details))
			}
			for i, want := range c.details {
				if got := wordsOf(items[i]["detail"]); got != want {
					t.Errorf("item %d's detail = %q, want %q", i, got, want)
				}
				tg, _ := items[i]["onPress"].(sdk.Target)
				if tg.View == nil || *tg.View != panelView || tg.Params["page"] != "1" {
					t.Errorf("item %d's target = %#v, want panel page=1", i, tg)
				}
			}
		})
	}
}

// TestOverviewRowValueWords: a row's value is the account's value, and under it "Tax " and the tax.
func TestOverviewRowValueWords(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2025", extensionAutomatic, extendedWhole, "no")
	b.row(accMain, "2025-02-03", "deposit", moneyIn, "1000000")
	b.worthOn(accMain, "1500000")
	tree := overviewTree(t, m, b)
	sections := sectionsOf(tree)
	if len(sections) != 1 {
		t.Fatalf("sections = %d:\n%s", len(sections), strings.Join(shown(tree), "\n"))
	}
	items := sectionItems(sections[0])
	if len(items) != 1 {
		t.Fatalf("items = %d", len(items))
	}
	stack, ok := items[0]["value"].(sdk.Node)
	if !ok || stack.Type != "Stack" {
		t.Fatalf("the row's value = %#v, want a Stack", items[0]["value"])
	}
	parts := childrenOf(stack)
	if len(parts) != 2 {
		t.Fatalf("the row's value parts = %d, want 2", len(parts))
	}
	if got, want := wordsProp(parts[0].Props["children"]), (sdk.Words{huf(decimal.NewFromInt(1500000))}); !reflect.DeepEqual(got, want) {
		t.Errorf("the row's value words = %#v, want %#v", got, want)
	}
	if got, want := wordsProp(parts[1].Props["children"]), (sdk.Words{sdk.TextValue("Tax "), huf(decimal.NewFromInt(140000))}); !reflect.DeepEqual(got, want) {
		t.Errorf("the row's tax words = %#v, want %#v", got, want)
	}
}

// figuresOf is the headline figures node, or nil when there is none.
func figuresOf(tree *ui.ReadTree) *sdk.Node {
	for i := range tree.Nodes {
		if tree.Nodes[i].Type == "Inline" {
			if even, _ := tree.Nodes[i].Props["even"].(bool); even {
				return &tree.Nodes[i]
			}
		}
	}
	return nil
}

func figureWords(t *testing.T, tree *ui.ReadTree) (market, tax sdk.Words) {
	t.Helper()
	inline := figuresOf(tree)
	if inline == nil {
		t.Fatalf("no headline figures:\n%s", strings.Join(shown(tree), "\n"))
	}
	stacks := childrenOf(*inline)
	if len(stacks) != 2 {
		t.Fatalf("figures = %d, want 2", len(stacks))
	}
	words := func(stack sdk.Node, label string) sdk.Words {
		parts := childrenOf(stack)
		if len(parts) != 2 || wordsOf(parts[0].Props["children"]) != label {
			t.Fatalf("the %s figure = %#v", label, stack)
		}
		return wordsProp(parts[1].Props["children"])
	}
	return words(stacks[0], "Market value"), words(stacks[1], "Estimated tax")
}

// TestOverviewMarketValueSumsOnlyRunningWithFigures: the headline figures sum running TBSZs with figures only; a
// broken one, and a re-contract not yet known from, are left out.
func TestOverviewMarketValueSumsOnlyRunningWithFigures(t *testing.T) {
	for _, c := range []struct {
		name        string
		day         string
		setup       func(m *memory, b *books)
		market, tax int64
		fromWords   bool // a row shows "From " and its day, with no figure
	}{
		{
			name: "broken left out",
			setup: func(m *memory, b *books) {
				marked(t, m, b, accKincstar, "2025", extensionNewContract, extendedNo, "no")
				b.row(accKincstar, "2025-02-03", "deposit", moneyIn, "1000000")
				b.worthOn(accKincstar, "1500000")
				marked(t, m, b, accSide, "2022", extensionAutomatic, extendedWhole, "yes")
				b.row(accSide, "2022-02-03", "deposit", moneyIn, "2000000")
				b.worthOn(accSide, "2333333")
				b.accounts["acc-growth"] = sdk.AccountSummary{ID: "acc-growth", Name: "Growth", BrokerageID: "brk-erste", Brokerage: "Erste"}
				marked(t, m, b, "acc-growth", "2024", extensionAutomatic, extendedWhole, "yes")
				b.row("acc-growth", "2024-03-01", "deposit", moneyIn, "1000000")
				b.row("acc-growth", "2026-02-10", "withdrawal", moneyOut, "100000")
				b.worthOnDay("acc-growth", "2026-02-10", "1200000")
				b.worthOn("acc-growth", "5000000")
			},
			market: 3833333, tax: 173333,
		},
		{
			name: "re-contract not yet known left out",
			day:  "2024-11-23",
			setup: func(m *memory, b *books) {
				marked(t, m, b, accMain, "2019", extensionAutomatic, extendedWhole, "yes")
				b.row(accMain, "2019-01-10", "deposit", moneyIn, "10000000")
				b.row(accMain, "2024-06-01", "deposit", moneyIn, "1000000")
				b.worthOn(accMain, "10800000")
				reContract(t, m, b, accMain, "2024", "acc-main/2019")
				marked(t, m, b, accKincstar, "2024", extensionAutomatic, extendedWhole, "no")
				b.row(accKincstar, "2024-02-03", "deposit", moneyIn, "1000000")
				b.worthOn(accKincstar, "2000000")
			},
			market: 12800000, tax: 360000, fromWords: true,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			m, b := newMemory(t), newBooks(t)
			if c.day != "" {
				b.day = c.day
			}
			c.setup(m, b)
			tree := overviewTree(t, m, b)
			market, tax := figureWords(t, tree)
			if want := (sdk.Words{huf(decimal.NewFromInt(c.market))}); !reflect.DeepEqual(market, want) {
				t.Errorf("Market value = %#v, want %#v", market, want)
			}
			if want := (sdk.Words{huf(decimal.NewFromInt(c.tax))}); !reflect.DeepEqual(tax, want) {
				t.Errorf("Estimated tax = %#v, want %#v", tax, want)
			}
			if c.fromWords {
				found := false
				for _, s := range sectionsOf(tree) {
					for _, item := range sectionItems(s) {
						if node, ok := item["value"].(sdk.Node); ok && node.Type == "Text" {
							if got := wordsProp(node.Props["children"]); reflect.DeepEqual(got, (sdk.Words{sdk.TextValue("From "), sdk.DateValue("2024-12-31")})) {
								found = true
							}
						}
					}
				}
				if !found {
					t.Errorf("no From row:\n%s", strings.Join(shown(tree), "\n"))
				}
			}
		})
	}
}

// TestOverviewListsEveryTBSZByCollectionYear: the headline figures, which count no TBSZ that has ended or broken;
// then one section per collection year, newest first, over a row per TBSZ, by account: its value and tax, opening
// its panel as a page; then that it is an estimate, and what it left out. A TBSZ whose account is gone is left out,
// and so is a year with only such.
func TestOverviewListsEveryTBSZByCollectionYear(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	b.accounts["acc-gone"] = sdk.AccountSummary{ID: "acc-gone", Name: "Old", BrokerageID: "brk-erste", Brokerage: "Erste"}
	b.accounts["acc-lost"] = sdk.AccountSummary{ID: "acc-lost", Name: "Lost", BrokerageID: "brk-erste", Brokerage: "Erste"}
	b.accounts["acc-growth"] = sdk.AccountSummary{ID: "acc-growth", Name: "Growth", BrokerageID: "brk-erste", Brokerage: "Erste"}
	b.accounts["acc-short"] = sdk.AccountSummary{ID: "acc-short", Name: "Short", BrokerageID: "brk-erste", Brokerage: "Erste"}
	marked(t, m, b, accSide, "2022", extensionAutomatic, extendedWhole, "yes")
	marked(t, m, b, "acc-short", "2022", extensionNewContract, extendedNo, "yes")
	marked(t, m, b, accKincstar, "2025", extensionNewContract, extendedNo, "no")
	marked(t, m, b, accMain, "2019", extensionAutomatic, extendedWhole, "yes")
	marked(t, m, b, "acc-growth", "2024", extensionAutomatic, extendedWhole, "yes")
	marked(t, m, b, "acc-gone", "2022", extensionAutomatic, extendedWhole, "yes")
	marked(t, m, b, "acc-lost", "2023", extensionAutomatic, extendedWhole, "yes")
	delete(b.accounts, "acc-gone")
	delete(b.accounts, "acc-lost")
	// The demo's TBSZ 2025: 75,000 + 65,000 Ft on a yield of 500,000 Ft.
	b.row(accKincstar, "2025-02-03", "deposit", moneyIn, "1000000")
	b.worthOn(accKincstar, "1500000")
	// A TBSZ 2022 signed by 2024, in its two-year period: 10 % of 333,333 Ft, and no szocho.
	b.row(accSide, "2022-02-03", "deposit", moneyIn, "2000000")
	b.worthOn(accSide, "2333333", "no price for XYZ Corp")
	// A TBSZ 2019 ended on 2024-12-31, at 0 % on a yield of 4,000,000 Ft; a TBSZ 2022 not extended, ended at year 3 on
	// 2025-12-31, with nothing locked and nothing then.
	b.row(accMain, "2019-02-03", "deposit", moneyIn, "5000000")
	b.worthOn(accMain, "9000000")
	// A TBSZ 2024 signed by 2024, broken on 2026-02-10: 15 % of 1,200,000 + 100,000 − 1,000,000 Ft, and no szocho.
	b.row("acc-growth", "2024-03-01", "deposit", moneyIn, "1000000")
	b.row("acc-growth", "2026-02-10", "withdrawal", moneyOut, "100000")
	b.worthOnDay("acc-growth", "2026-02-10", "1200000", "no price for ABC Inc")
	b.worthOn("acc-growth", "5000000")
	want := strings.Join([]string{
		"# TBSZ (plus Mark an account as TBSZ → view mark sheet=Mark an account as TBSZ)",
		"Market value: 3833333 HUF | Estimated tax: 173333 HUF",
		"# 2025 [Three-year period]",
		"Állampapír | Kincstár | 1500000 HUF | Tax 140000 HUF → view panel accountId=acc-kincstar collectionYear=2025 page=1",
		"# 2024 [Broken]",
		"Growth | Erste | 1200000 HUF | Tax 45000 HUF → view panel accountId=acc-growth collectionYear=2024 page=1",
		"# 2022",
		"Short | Erste · Ended at year 3 | 0 HUF | Tax 0 HUF → view panel accountId=acc-short collectionYear=2022 page=1",
		"Side | Erste · Two-year period | 2333333 HUF | Tax 33333 HUF → view panel accountId=acc-side collectionYear=2022 page=1",
		"# 2019 [Ended]",
		"Main | Erste | 9000000 HUF | Tax 0 HUF → view panel accountId=acc-main collectionYear=2019 page=1",
		"Estimate at ECB-based rates, not tax advice.",
		"Partial: TBSZ 2024 of Growth: no price for ABC Inc; TBSZ 2022 of Side: no price for XYZ Corp.",
	}, "\n")
	if got := overviewOf(t, m, b); got != want {
		t.Errorf("the overview:\n%s\nwant\n%s", got, want)
	}
}

// TestOverviewRoundsForints: a value the core converted at an exchange rate, 1,500,000.6234567890123456 Ft, makes the
// lock yield 500,000.6234… Ft: the overview reads without the core refusing it, and shows the value rounded to whole
// forints, 1,500,001 Ft.
func TestOverviewRoundsForints(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accKincstar, "2025", extensionNewContract, extendedNo, "no")
	b.row(accKincstar, "2025-02-03", "deposit", moneyIn, "1000000")
	b.worthOn(accKincstar, "1500000.6234567890123456")
	want := strings.Join([]string{
		"# TBSZ (plus Mark an account as TBSZ → view mark sheet=Mark an account as TBSZ)",
		"Market value: 1500001 HUF | Estimated tax: 140000 HUF",
		"# 2025 [Three-year period]",
		"Állampapír | Kincstár | 1500001 HUF | Tax 140000 HUF → view panel accountId=acc-kincstar collectionYear=2025 page=1",
		"Estimate at ECB-based rates, not tax advice.",
	}, "\n")
	if got := overviewOf(t, m, b); got != want {
		t.Errorf("the overview:\n%s\nwant\n%s", got, want)
	}
}

// TestOverviewOfEndedTBSZsOnly: with no TBSZ running, there are no headline figures; the fixed figures are still an
// estimate.
func TestOverviewOfEndedTBSZsOnly(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2019", extensionAutomatic, extendedWhole, "yes")
	b.row(accMain, "2019-02-03", "deposit", moneyIn, "1000000")
	b.worthOnDay(accMain, "2024-12-31", "1500000")
	want := strings.Join([]string{
		"# TBSZ (plus Mark an account as TBSZ → view mark sheet=Mark an account as TBSZ)",
		"# 2019 [Ended]",
		"Main | Erste | 1500000 HUF | Tax 0 HUF → view panel accountId=acc-main collectionYear=2019 page=1",
		"Estimate at ECB-based rates, not tax advice.",
	}, "\n")
	if got := overviewOf(t, m, b); got != want {
		t.Errorf("the overview:\n%s\nwant\n%s", got, want)
	}
	if figures := figuresOf(overviewTree(t, m, b)); figures != nil {
		t.Errorf("headline figures with none running: %#v", figures)
	}
}
