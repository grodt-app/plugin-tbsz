package main

import (
	"fmt"

	"github.com/shopspring/decimal"
)

// The re-contract (rule 9; Szja tv. 67/B. § (10) b), (10a)): a TBSZ marked "re-contracted from" an
// old TBSZ P has P's Y+5 as its collection year, and its locked sum is what came from P on P's last day, 31 December
// Y+5, valued as (10) bb) says, plus any other money paid in during its collection year. The user moves the units and
// cash themselves; the plugin writes nothing. Pure functions of plain values, as the money rules are: what came from P
// is given to estimateOn as rows paid in on P's last day, so that the locked sum, the yield, the breaks, the ends and
// the year-3 partial exit work on it as on any TBSZ.

// movedUnits are the units a transfer moved, as the money rules read them: their instrument and its name, and what
// they cost in forints, each lot at the core's rate of the day of the row that opened it, nil without one of those
// rates, and unconverted then naming it.
type movedUnits struct {
	instrumentID, name string
	costHUF            *decimal.Decimal
	unconverted        string
}

// holdingOnDay is a holding of an account at the end of a day, as rule 9 reads it: its instrument and name, and its
// value and its cost in forints, as the core's figures have them, each nil when the core has none.
type holdingOnDay struct {
	id, name    string
	value, cost *decimal.Decimal
}

// cashIn is an account's cash in one currency at the end of a day: its currency, and its value in forints at that day's
// rate, nil without that rate.
type cashIn struct {
	currency string
	huf      *decimal.Decimal
}

// reContractType is the type of the rows a re-contract brought, as the money rules list them beside the core's.
const reContractType = "reContract"

// higherOfValueAndCost is the title of a holding or of units carried at the higher of their value and their cost.
const higherOfValueAndCost = ", the higher of value and cost"

// carriedInAccount is what a re-contract in P's own account brought from P, named from (such as "TBSZ 2019"): the
// account at the end of day, P's last day, as rows paid in on that day (rule 9). Its cash, in every currency, counts
// at its value in forints, one row; each holding at the higher of its value and its cost, one row each. A holding with
// no value counts at its cost, and one with no cost at its value, each named in leftOut; one with neither, and cash in
// a currency without a rate that day, is left out, and named. The money paid in during that year is in the account's
// value on that day already, and is not added again: the caller gives estimateOn none of the rows up to that day.
func carriedInAccount(day, from string, cash []cashIn, holdings []holdingOnDay) (carried []moneyRow, leftOut []string) {
	if len(cash) > 0 {
		sum := decimal.Zero
		for _, c := range cash {
			if c.huf == nil {
				leftOut = append(leftOut, fmt.Sprintf("no %s/%s rate on %s", c.currency, forints, day))
				continue
			}
			sum = sum.Add(*c.huf)
		}
		carried = append(carried, carriedRow("carried/cash", day, "Cash of "+from, &sum, decimal.Zero, forints, ""))
	}
	for _, h := range holdings {
		huf, unconverted, named := valueOrCost(h.value, h.cost,
			fmt.Sprintf("no value for %s on %s, counted at its cost", h.name, day),
			fmt.Sprintf("no cost for %s on %s, counted at its value", h.name, day),
			fmt.Sprintf("no value or cost for %s on %s", h.name, day))
		leftOut = append(leftOut, named...)
		carried = append(carried, carriedRow("carried/"+h.id, day, h.name+" of "+from+higherOfValueAndCost, huf,
			decimal.Zero, forints, unconverted))
	}
	return carried, leftOut
}

// carriedByTransfers is what a re-contract in another account brought from P, whose account is fromAccount: of the new
// account's rows, the transfers in from P's account dated day, P's last day (rule 9), and rest, every other row. Cash
// counts at its amount, the row as it is; units count, per instrument, at the higher of the transfers' amounts in
// forints (what the units were worth that day) and the cost of the units they moved, one row per instrument, in the
// order the rows first name it. Units whose cost has no forint rate count at the amount, and those whose amount has
// none at their cost, each named in leftOut; with neither, they are left out, and named.
func carriedByTransfers(day, fromAccount string, rows []moneyRow) (carried, rest []moneyRow, leftOut []string) {
	type group struct {
		at               int // its row in carried
		amount, cost     *decimal.Decimal
		own              decimal.Decimal
		currency, name   string
		other            string
		noAmount, noCost string
	}
	groups := map[string]*group{}
	var order []string
	for _, r := range rows {
		if !r.paidIn || r.txType != "transferIn" || r.date != day || r.otherID != fromAccount || fromAccount == "" {
			rest = append(rest, r)
			continue
		}
		if r.units == nil {
			carried = append(carried, r)
			continue
		}
		g, ok := groups[r.units.instrumentID]
		if !ok {
			g = &group{at: len(carried), amount: ptr(decimal.Zero), cost: ptr(decimal.Zero), currency: r.currency,
				name: r.units.name, other: r.other}
			groups[r.units.instrumentID] = g
			order = append(order, r.units.instrumentID)
			carried = append(carried, moneyRow{})
		}
		g.own = g.own.Add(r.amount)
		g.amount = addKnown(g.amount, r.huf)
		g.cost = addKnown(g.cost, r.units.costHUF)
		if r.huf == nil && g.noAmount == "" {
			g.noAmount = r.unconverted
		}
		if r.units.costHUF == nil && g.noCost == "" {
			g.noCost = r.units.unconverted
		}
	}
	for _, id := range order {
		g := groups[id]
		huf, unconverted, named := valueOrCost(g.amount, g.cost, g.noAmount+", so "+g.name+" counted at its cost",
			g.noCost+", so "+g.name+" counted at its amount", g.noAmount)
		leftOut = append(leftOut, named...)
		carried[g.at] = carriedRow("carried/"+id, day, g.name+" from "+g.other+higherOfValueAndCost, huf, g.own,
			g.currency, unconverted)
	}
	return carried, rest, leftOut
}

// carriedRow is a row paid in on day that a re-contract brought, titled title: huf forints, or, when nil, its own
// amount in currency, which unconverted says it has no forints for.
func carriedRow(id, day, title string, huf *decimal.Decimal, own decimal.Decimal, currency, unconverted string) moneyRow {
	f := moneyRow{id: id, date: day, txType: reContractType, paidIn: true, amount: own, currency: currency, huf: huf,
		unconverted: unconverted, title: title}
	if huf != nil {
		f.amount, f.currency = *huf, forints
	}
	return f
}

// valueOrCost is what units count at by rule 9, in forints, from their value and their cost, each nil when unknown: the
// higher of the two; with one of them, that one, and named says which is missing, noValue or noCost; with neither,
// none, and unconverted and named both say neither.
func valueOrCost(value, cost *decimal.Decimal, noValue, noCost, neither string) (huf *decimal.Decimal, unconverted string,
	named []string) {
	switch {
	case value != nil && cost != nil:
		return ptr(decimal.Max(*value, *cost)), "", nil
	case value == nil && cost != nil:
		return cost, "", []string{noValue}
	case value != nil:
		return value, "", []string{noCost}
	}
	return nil, neither, []string{neither}
}

// addKnown is sum + x, nil when either is.
func addKnown(sum, x *decimal.Decimal) *decimal.Decimal {
	if sum == nil || x == nil {
		return nil
	}
	return ptr(sum.Add(*x))
}

func ptr(d decimal.Decimal) *decimal.Decimal { return &d }

// onlyFiveYears is why a TBSZ that ends at year 3, or is broken, cannot be re-contracted (67/B. § (10) b)).
const onlyFiveYears = "only a TBSZ that reaches the end of its five-year period can be re-contracted."

// reContractError says why the TBSZ under the key self, of the collection year year, cannot be marked re-contracted
// from the TBSZ under the key from, among all the owner's marks, or "" when it can: the old TBSZ is one of them, the
// owner's; its collection year is year − 5; it does not end at year 3, not extended, for only a TBSZ that reaches the
// last day of its five-year period can be re-contracted; and no other TBSZ names it already (rule 9). Each is a field
// error. Whether it is broken needs the ledger (reading.reContractRefusal).
func reContractError(all []Mark, self string, year int, from string) string {
	var old *Mark
	for i, m := range all {
		if m.key() == from {
			old = &all[i]
		}
	}
	switch {
	case old == nil:
		return "Choose one of the options."
	case old.year() != year-5:
		return fmt.Sprintf("Choose a TBSZ of %d: a re-contract's collection year is five years after the old one's.", year-5)
	case old.ExtendedAtYear3 == extendedNo:
		return "TBSZ " + old.CollectionYear + " ends at year 3: " + onlyFiveYears
	}
	for _, m := range all {
		if m.key() != self && m.ReContractedFrom != nil && *m.ReContractedFrom == from {
			return "Another TBSZ is already re-contracted from that one."
		}
	}
	return ""
}
