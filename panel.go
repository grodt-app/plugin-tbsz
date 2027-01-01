package main

import (
	"strings"

	"github.com/grodt-app/grodt/sdk"
	"github.com/shopspring/decimal"
)

// panel is a TBSZ's page when page=1, else the Account panel of the account accountId: its TBSZ on the owner's
// today, or no nodes when it has none, or its account is gone, so that the core draws nothing. A page's header menu
// holds Settings and Remove; a panel ends with its two buttons. After its state, a running TBSZ shows its estimate
// on today (estimateOn): the locked sum, the lock yield, the tax if broken today and the next milestone; one that
// has ended or broken, the figures it keeps (fixedOn): the locked sum, the lock yield and the tax of its day, and
// that later gains are taxed outside it. After a year-3 partial exit, the locked sum is the one it runs on with, and
// the exit's fixed figures follow. Then its dates, the rows its locked sum came from, and that it is an estimate, and
// what it left out.
//
// The panel shows one TBSZ of the account (shownTBSZ). A re-contract (rule 9) shows what it brought from the old TBSZ
// first among the rows its locked sum came from, and a row that opens the old TBSZ's panel; until the old TBSZ's last
// day, only the day its locked sum is known from, and no figure. The old TBSZ, once re-contracted, shows the account
// it went into, the figures of its last day, and a row that opens the new one's panel. When the old TBSZ broke, or
// ended at year 3, both say after their state that the re-contract is not valid (notValidNotice), and the new one's
// figures are those of any TBSZ. A link to another TBSZ's panel keeps page as it came.
func panel(s store, l ledger, req sdk.ViewRequest) (sdk.View, error) {
	all, err := marks(s)
	if err != nil {
		return sdk.View{}, err
	}
	var list []Mark
	for _, m := range all {
		if m.AccountID == req.Params[paramAccount] {
			list = append(list, m)
		}
	}
	if len(list) == 0 {
		return sdk.View{}, nil
	}
	today, err := l.today()
	if err != nil {
		return sdk.View{}, err
	}
	mk, tb, found, err := shownTBSZ(newReading(l, today, all), list, req.Params[paramYear])
	if err != nil || !found {
		return sdk.View{}, err
	}
	st, e := tb.state, tb.figures
	d := datesOf(mk.year())
	params := markParams(mk)
	page := req.Params["page"] == "1"
	settings := sdk.ViewTarget(settingsView, params).InSheet("Settings of TBSZ " + mk.CollectionYear)
	remove := sdk.ActionTarget(removeAction, params).Confirm("Remove TBSZ "+mk.CollectionYear+" of "+tb.account.Name+"?",
		"The account stays as it is, with all its transactions; only its mark as a TBSZ is removed.", "Remove")
	var nodes []sdk.Element
	if page {
		nodes = append(nodes, sdk.PageHeader{
			Title: sdk.W(tb.account.Name),
			Line:  sdk.W(tb.account.Brokerage + " · TBSZ " + mk.CollectionYear),
			Chip:  sdk.Badge{Children: sdk.W(phaseWords[st.phase])},
			Menu: []sdk.PageHeaderMenu{
				{Label: sdk.W("Settings"), OnSelect: settings},
				{Label: sdk.W("Remove"), Tone: "danger", OnSelect: remove},
			},
		})
	} else {
		nodes = append(nodes, sdk.Inline{Gap: "sm", Align: "center", Children: []sdk.Element{
			sdk.Heading{Level: 3, Children: sdk.W("TBSZ " + mk.CollectionYear)},
			sdk.Badge{Children: sdk.W(phaseWords[st.phase])},
		}})
	}
	nodes = append(nodes, stateStat(st, tb.into))
	if l := tb.from; l != nil && l.notValid != nil {
		nodes = append(nodes, notValidNotice(l.mark, mk, *l.notValid))
	}
	if l := tb.into; l != nil && l.notValid != nil {
		nodes = append(nodes, notValidNotice(mk, l.mark, *l.notValid))
	}
	switch {
	case tb.knownFrom != "":
		nodes = append(nodes, sdk.Group{Title: sdk.W("TBSZ"), Children: []sdk.Element{
			groupRow("Locked sum known from", sdk.DateValue(tb.knownFrom))}})
	case st.running():
		nodes = append(nodes, tbszGroup(e), stat("Lock yield today", huf(e.yield), directionOf(e.yield)), taxGroup(e, "Tax if broken today"))
		if e.next.date != "" {
			nodes = append(nodes, nextMilestoneGroup(e))
		}
	case st.phase == reContracted:
		nodes = append(nodes, tbszGroup(e), stat("Fixed lock yield", huf(e.yield), directionOf(e.yield)), taxGroup(e, "Fixed tax"),
			sdk.Text{Children: sdk.W("Its money runs on in TBSZ " + tb.into.mark.CollectionYear + ".")})
	default:
		nodes = append(nodes, tbszGroup(e), stat("Fixed lock yield", huf(e.yield), directionOf(e.yield)), taxGroup(e, "Fixed tax"),
			sdk.Text{Children: sdk.W("Later gains are taxed outside the TBSZ, and are not shown here.")})
	}
	nodes = append(nodes, sdk.Group{Title: sdk.W("Lock periods"), Children: []sdk.Element{
		groupRow("Collection year ends", sdk.DateValue(d.collectionYearEnd)),
		groupRow("Three-year period ends", sdk.DateValue(d.threeYearEnd)),
		groupRow("Five-year period ends", sdk.DateValue(d.fiveYearEnd)),
	}})
	if tb.exit != nil {
		nodes = append(nodes, exitGroup(*tb.exit))
	}
	if tb.knownFrom == "" && len(e.lockedFrom) > 0 {
		section := sdk.Section{Title: sdk.W("Paid in during " + mk.CollectionYear), Children: []sdk.Element{
			sdk.List{Items: lockedRows(e.lockedFrom)}}}
		if tb.inAccount && tb.from != nil {
			section.Children = append(section.Children, sdk.Text{Children: sdk.W("Money paid in during " + mk.CollectionYear +
				" is in the account at the end of TBSZ " + tb.from.mark.CollectionYear + "'s last day, and is not added again.")})
		}
		nodes = append(nodes, section)
	}
	var links []sdk.ListItem
	if tb.from != nil {
		links = append(links, linkRow("Re-contracted from", *tb.from, page))
	}
	if tb.into != nil {
		links = append(links, linkRow("Re-contracted into", *tb.into, page))
	}
	if len(links) > 0 {
		nodes = append(nodes, sdk.List{Items: links})
	}
	nodes = append(nodes, estimateLines(e.leftOut)...)
	if !page {
		nodes = append(nodes, sdk.Inline{Gap: "sm", Children: []sdk.Element{
			sdk.Button{Variant: "secondary", Children: sdk.W("Settings"), OnPress: settings},
			sdk.Button{Variant: "secondary", Children: sdk.W("Remove"), OnPress: remove},
		}})
	}
	return sdk.View{Nodes: nodes}, nil
}

// groupRow is a label and its value as words.
func groupRow(label string, v sdk.Value) sdk.GroupRow {
	return sdk.GroupRow{Label: sdk.W(label), Value: sdk.Words{v}}
}

// tbszGroup is the locked sum.
func tbszGroup(e estimate) sdk.Group {
	return sdk.Group{Title: sdk.W("TBSZ"), Children: []sdk.Element{
		groupRow("Locked sum", huf(e.lockedSum)),
	}}
}

// taxGroup is the tax, labelled as given, with its two taxes and their rates.
func taxGroup(e estimate, taxLabel string) sdk.Group {
	return sdk.Group{Title: sdk.W("Tax"), Children: []sdk.Element{
		groupRow(taxLabel, huf(e.tax.total())),
		taxGroupRow("Szja", e.rates.szja, e.tax.szja),
		taxGroupRow("Szocho", e.rates.szocho, e.tax.szocho),
	}}
}

// taxGroupRow is a tax with its rate in its label and its amount as its value.
func taxGroupRow(title string, rate, amount decimal.Decimal) sdk.GroupRow {
	return sdk.GroupRow{Label: sdk.Words{sdk.TextValue(title + " "), sdk.RatioValue(rate)}, Value: sdk.Words{huf(amount)}}
}

// nextMilestoneGroup is the next milestone's date, its two taxes and rates then, and the tax then on today's yield.
func nextMilestoneGroup(e estimate) sdk.Group {
	return sdk.Group{Title: sdk.W("Next milestone"), Children: []sdk.Element{
		groupRow("Next milestone", sdk.DateValue(e.next.date)),
		taxGroupRow("Szja then", e.next.rates.szja, e.next.tax.szja),
		taxGroupRow("Szocho then", e.next.rates.szocho, e.next.tax.szocho),
		groupRow("Tax then on today's yield", huf(e.next.tax.total())),
	}}
}

// stat is a label and its value, between them, the value strong or, with a direction, a figure.
func stat(label string, v sdk.Value, dir *string) sdk.Inline {
	var second sdk.Element
	if dir == nil {
		second = sdk.Text{Variant: "body-strong", Children: sdk.Words{v}}
	} else {
		second = sdk.Figure{Figure: &sdk.FigureFigure{Text: sdk.Words{v}, Direction: *dir}}
	}
	return sdk.Inline{Justify: "between", Children: []sdk.Element{
		sdk.Text{Children: sdk.W(label)}, second}}
}

// listItem is a row as a list item: its title, detail and target when given, and its value, with a second value
// muted under it, or coloured with a direction.
func listItem(title sdk.Value, detail, value, second *sdk.Value, target *sdk.Target, dir *string) sdk.ListItem {
	item := sdk.ListItem{Title: sdk.Words{title}}
	if detail != nil {
		item.Detail = sdk.Words{*detail}
	}
	if target != nil {
		item.OnPress = *target
	}
	if value != nil {
		if second == nil {
			if dir == nil {
				item.Value = sdk.Text{Inline: true, Variant: "body-strong", Children: sdk.Words{*value}}
			} else {
				item.Value = sdk.Figure{Figure: &sdk.FigureFigure{Text: sdk.Words{*value}, Direction: *dir}}
			}
		} else {
			var secondEl sdk.Element
			if dir == nil {
				secondEl = sdk.Text{Inline: true, Variant: "label", Tone: "muted", Children: sdk.Words{*second}}
			} else {
				secondEl = sdk.Figure{Figure: &sdk.FigureFigure{Text: sdk.Words{*second}, Direction: *dir}, Size: "small"}
			}
			item.Value = sdk.Stack{Gap: "hair", Align: "end", Children: []sdk.Element{
				sdk.Text{Inline: true, Variant: "body-strong", Children: sdk.Words{*value}}, secondEl}}
		}
	}
	return item
}

// notValidNotice says that the re-contract of the TBSZ of the mark into from that of old is not valid, because old
// broke, or ended at year 3, as void says, and on which day: only a TBSZ that reaches the end of its five-year period
// can be re-contracted (67/B. § (10) b)), so the new one's locked sum is its own money paid in.
func notValidNotice(old, into Mark, void state) sdk.Notice {
	how := "broke on"
	if void.phase == endedAtYear3 {
		how = "ended at year 3 on"
	}
	return sdk.Notice{Children: sdk.Words{
		sdk.TextValue("Re-contract not valid: TBSZ " + old.CollectionYear + " " + how + " "),
		sdk.DateValue(void.on),
		sdk.TextValue(". Only a TBSZ that reaches the end of its five-year period can be re-contracted, so TBSZ " +
			into.CollectionYear + "'s locked sum is only its own money paid in."),
	}}
}

// linkRow is a row that names another TBSZ of the owner, the re-contract's day and the TBSZ's account, and opens its
// panel, as a page when page is set.
func linkRow(title string, to link, page bool) sdk.ListItem {
	account, day := sdk.TextValue(accountWords(to.account)), sdk.DateValue(to.day)
	params := markParams(to.mark)
	if page {
		params["page"] = "1"
	}
	target := sdk.ViewTarget(panelView, params)
	return listItem(sdk.TextValue(title+" TBSZ "+to.mark.CollectionYear), &account, &day, nil, &target, nil)
}

// exitGroup are the fixed figures of a year-3 partial exit (rule 7): the part taken and its day, its share of the
// account, its lock yield, its two taxes with their rates and their total, and the locked sum before it, which the
// rows paid in during the collection year add up to.
func exitGroup(x partialExit) sdk.Group {
	return sdk.Group{Title: sdk.W("Year-3 partial exit"), Children: []sdk.Element{
		sdk.GroupRow{Label: sdk.Words{sdk.TextValue("Part taken on "), sdk.DateValue(x.date)}, Value: sdk.Words{huf(x.taken)}},
		groupRow("Its share of the account", sdk.RatioValue(x.share)),
		groupRow("Its lock yield", huf(x.yield)),
		taxGroupRow("Szja", x.rates.szja, x.tax.szja),
		taxGroupRow("Szocho", x.rates.szocho, x.tax.szocho),
		groupRow("Fixed tax", huf(x.tax.total())),
		groupRow("Locked sum before", huf(x.before)),
	}}
}

// estimateLines say that the figures are an estimate (rule 10), and, when they left something out, what.
func estimateLines(leftOut []string) []sdk.Element {
	lines := []sdk.Element{sdk.Text{Variant: "small", Tone: "muted", Children: sdk.W("Estimate at ECB-based rates, not tax advice.")}}
	if len(leftOut) == 0 {
		return lines
	}
	return append(lines, sdk.Text{Variant: "small", Tone: "muted",
		Children: sdk.W(clip("Partial: "+strings.Join(leftOut, "; "), sdk.MaxText-1) + ".")})
}

// clip is s cut to at most n characters, its end replaced by "…" when cut.
func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

// lockedRows are the rows a locked sum came from, each with its type in words, its date and its amount in forints,
// and its own amount when that is in another currency; without a rate, its own amount alone.
func lockedRows(from []moneyRow) []sdk.ListItem {
	var rows []sdk.ListItem
	for _, f := range from {
		title := paidInWords[f.txType]
		if title == "" {
			title = f.txType
		}
		if f.other != "" {
			title += " from " + f.other
		}
		if f.title != "" {
			title = f.title
		}
		date, own := sdk.DateValue(f.date), sdk.MoneyValue(f.amount, f.currency)
		var value *sdk.Value = &own
		var second *sdk.Value
		if f.huf == nil && f.txType == reContractType && f.currency == forints {
			value = nil // what a re-contract brought with neither value nor cost: no amount to show
		}
		if f.huf != nil {
			v := huf(*f.huf)
			value = &v
			if f.currency != forints {
				second = &own
			}
		}
		rows = append(rows, listItem(sdk.TextValue(clip(title, sdk.MaxLabel)), &date, value, second, nil, nil))
	}
	return rows
}

// paidInWords are the words of the core's types of rows paid in.
var paidInWords = map[string]string{
	"deposit":    "Deposit",
	"transferIn": "Transfer in",
	"buy":        "Buy paid from outside",
}

// huf is amount in forints, rounded to whole forints as the core shows them: the core refuses a view's amount of more
// than 8 decimals, and a forint value the core converted at an exchange rate can have up to 16.
func huf(amount decimal.Decimal) sdk.Value {
	r, _ := sdk.RoundCash(amount, forints)
	return sdk.MoneyValue(r, forints)
}

// directionOf colours an amount as the core colours a gain: up above zero, down below, flat at zero.
func directionOf(d decimal.Decimal) *string {
	dir := [...]string{"down", "flat", "up"}[d.Sign()+1]
	return &dir
}

// shownTBSZ is the TBSZ of one account's marks, list, that its panel shows on the reading's today, with its standing: that
// of the collection year year when it is given ("" for none); else the latest that runs with its figures known, or,
// when none does, the latest of all. So while a re-contract in the same account waits for the old TBSZ's last day
// (standing.knownFrom), the old one, which runs, is shown, and the new one from that day. found is false when there is
// none, or its account is gone.
func shownTBSZ(r *reading, list []Mark, year string) (mk Mark, s standing, found bool, err error) {
	// first says whether the TBSZ a is shown before b.
	first := func(a, b standing, ay, by int) bool {
		if ra, rb := a.state.running() && a.knownFrom == "", b.state.running() && b.knownFrom == ""; ra != rb {
			return ra
		}
		return ay > by
	}
	for _, m := range list {
		if year != "" && m.CollectionYear != year {
			continue
		}
		ms, ok, err := r.standingOf(m)
		if err != nil {
			return Mark{}, standing{}, false, err
		}
		if ok && (!found || first(ms, s, m.year(), mk.year())) {
			mk, s, found = m, ms, true
		}
	}
	return mk, s, found, nil
}

// stateStat is the state in words: the period it runs in, the day it ended or broke, or, re-contracted, the account
// of the TBSZ it went into.
func stateStat(st state, into *link) sdk.Inline {
	switch st.phase {
	case reContracted:
		return stat("Re-contracted into", sdk.TextValue(accountWords(into.account)), nil)
	case broken:
		return stat("Broken on", sdk.DateValue(st.on), nil)
	case endedAtYear3:
		return stat("Ended at year 3 on", sdk.DateValue(st.on), nil)
	case ended:
		return stat("Ended on", sdk.DateValue(st.on), nil)
	}
	return stat("State", sdk.TextValue(phaseWords[st.phase]), nil)
}

// phaseWords are the words of each phase.
var phaseWords = map[phase]string{
	inCollectionYear:  "Collection year",
	inThreeYearPeriod: "Three-year period",
	inTwoYearPeriod:   "Two-year period",
	endedAtYear3:      "Ended at year 3",
	ended:             "Ended",
	broken:            "Broken",
	reContracted:      "Re-contracted",
}
