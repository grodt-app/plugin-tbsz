package main

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/grodt-app/grodt/sdk"
	"github.com/shopspring/decimal"
)

// overview is the screen of the navigation entry "TBSZ": a header whose + marks an account, the market value and
// estimated tax of the TBSZs that run with figures, when one runs; one section per collection year, newest first,
// each a row with its account, brokerage and, when its year is not all in one phase, its state on the owner's today,
// and its value and tax: if broken today while it runs, else the fixed ones of the day it ended or broke
// (standingOf); each row opens its panel as a page; that the figures are an estimate, and what they left out. A TBSZ
// whose account the plugin can no longer read is left out. With no TBSZ yet, a line says what a TBSZ is, and the
// button to mark one. A re-contract whose locked sum is known only from the old TBSZ's last day, still to come, shows
// that day instead of a figure, and is not in the figures at the top (rule 9).
func overview(s store, l ledger, _ sdk.ViewRequest) (sdk.View, error) {
	today, err := l.today()
	if err != nil {
		return sdk.View{}, err
	}
	all, err := marks(s)
	if err != nil {
		return sdk.View{}, err
	}
	type row struct {
		mark Mark
		standing
	}
	read := newReading(l, today, all)
	var rows []row
	for _, m := range all {
		tb, found, err := read.standingOf(m)
		if err != nil {
			return sdk.View{}, err
		}
		if found {
			rows = append(rows, row{m, tb})
		}
	}
	markTarget := sdk.ViewTarget(markViewName, nil).InSheet("Mark an account as TBSZ")
	header := sdk.PageHeader{Title: sdk.W("TBSZ"), Action: sdk.IconButton{Icon: "plus", Label: sdk.W("Mark an account as TBSZ"),
		OnPress: markTarget}}
	if len(rows) == 0 {
		return sdk.View{Nodes: []sdk.Element{header, sdk.Text{Children: sdk.W("A TBSZ (tartós befektetési számla) is a Hungarian " +
			"long-term investment account: the yield on what is paid in during its collection year is taxed less the " +
			"longer it is kept, and not at all after five years. Mark an account as TBSZ to follow its lock periods.")},
			sdk.Button{Variant: "primary", Children: sdk.W("Mark an account as TBSZ"), OnPress: markTarget}}}, nil
	}
	slices.SortStableFunc(rows, func(a, b row) int {
		return cmp.Or(-cmp.Compare(a.mark.year(), b.mark.year()), cmp.Compare(a.account.Name, b.account.Name),
			cmp.Compare(a.account.Brokerage, b.account.Brokerage), cmp.Compare(a.mark.AccountID, b.mark.AccountID))
	})
	nodes := []sdk.Element{header}
	marketValue, estimatedTax, running := decimal.Zero, decimal.Zero, false
	var leftOut []string
	for _, r := range rows {
		if r.state.running() && r.knownFrom == "" {
			marketValue, estimatedTax, running = marketValue.Add(r.value), estimatedTax.Add(r.figures.tax.total()), true
		}
		for _, lo := range r.figures.leftOut {
			leftOut = append(leftOut, fmt.Sprintf("TBSZ %s of %s: %s", r.mark.CollectionYear, r.account.Name, lo))
		}
	}
	if running {
		figure := func(label string, x decimal.Decimal) sdk.Stack {
			return sdk.Stack{Gap: "hair", Children: []sdk.Element{
				sdk.Text{Variant: "label", Tone: "muted", Children: sdk.W(label)},
				sdk.Text{Variant: "headline", Children: sdk.Words{huf(x)}}}}
		}
		nodes = append(nodes, sdk.Inline{Gap: "lg", Even: true, Align: "start", Children: []sdk.Element{
			figure("Market value", marketValue), figure("Estimated tax", estimatedTax)}})
	}
	for i := 0; i < len(rows); {
		j := i
		for j < len(rows) && rows[j].mark.CollectionYear == rows[i].mark.CollectionYear {
			j++
		}
		year := rows[i].mark.CollectionYear
		phase, same := rows[i].state.phase, true
		for _, r := range rows[i:j] {
			if r.state.phase != phase {
				same = false
			}
		}
		section := sdk.Section{Title: sdk.W(year)}
		if same {
			section.Badge = sdk.Badge{Children: sdk.W(phaseWords[phase])}
		}
		var items []sdk.ListItem
		for _, r := range rows[i:j] {
			detail := r.account.Brokerage
			if !same {
				detail += " · " + phaseWords[r.state.phase]
			}
			params := markParams(r.mark)
			params["page"] = "1"
			var value sdk.Element
			if r.knownFrom == "" {
				value = sdk.Stack{Gap: "hair", Align: "end", Children: []sdk.Element{
					sdk.Text{Inline: true, Variant: "body-strong", Children: sdk.Words{huf(r.value)}},
					sdk.Text{Inline: true, Variant: "label", Tone: "muted",
						Children: sdk.Words{sdk.TextValue("Tax "), huf(r.figures.tax.total())}}}}
			} else {
				value = sdk.Text{Inline: true, Variant: "label", Tone: "muted",
					Children: sdk.Words{sdk.TextValue("From "), sdk.DateValue(r.knownFrom)}}
			}
			items = append(items, sdk.ListItem{
				Title:   sdk.W(r.account.Name),
				Detail:  sdk.W(detail),
				OnPress: sdk.ViewTarget(panelView, params),
				Value:   value,
			})
		}
		section.Children = []sdk.Element{sdk.List{Items: items}}
		nodes = append(nodes, section)
		i = j
	}
	nodes = append(nodes, estimateLines(leftOut)...)
	return sdk.View{Nodes: nodes}, nil
}
