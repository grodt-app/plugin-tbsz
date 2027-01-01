package main

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/shopspring/decimal"
)

// p is a pointer to an amount of forints, nil for "".
func p(s string) *decimal.Decimal {
	if s == "" {
		return nil
	}
	v := ft(s)
	return &v
}

// carriedString is what came from an old TBSZ, for comparisons: each row's id, title and forints ("-" without them).
func carriedString(rows []moneyRow) string {
	s := ""
	for _, r := range rows {
		v := "-"
		if r.huf != nil {
			v = r.huf.String()
		}
		s += fmt.Sprintf("[%s %q %s %s] ", r.id, r.title, r.date, v)
	}
	return s
}

// TestFinding3NoSzochoOnAReContractSignedBy2024: a TBSZ 2019 re-contracted in its own account in December 2024, with
// 2,000,000 Ft of cash and a fund worth 8,000,000 Ft that cost 7,000,000 Ft at the end of 31 December 2024: the new
// TBSZ 2024's locked sum is 10,000,000 Ft (rule 9). Worth 12,000,000 Ft on 2026-06-01 and signed by 2024, its yield of
// 2,000,000 Ft is taxed 15 % and no szocho: 300,000 Ft. The old rule charged szocho on every re-contract: 560,000 Ft.
func TestFinding3NoSzochoOnAReContractSignedBy2024(t *testing.T) {
	carried, leftOut := carriedInAccount("2024-12-31", "TBSZ 2019", []cashIn{{"HUF", p("2000000")}},
		[]holdingOnDay{{"fund", "Fund", p("8000000"), p("7000000")}})
	if len(leftOut) != 0 {
		t.Errorf("left out %v", leftOut)
	}
	e := estimateOn(tbsz{2024, extendedWhole, true}, "2026-06-01", ft("12000000"), nil, carried, nil)
	if got, want := e.lockedSum.String()+"; yield "+e.yield.String()+"; tax "+taxString(e.tax),
		"10000000; yield 2000000; tax 300000 + 0 = 300000"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
}

// TestFinding5TheReContractsValue: a bond bought in 2019 for 10,000,000 Ft, worth 9,500,000 Ft at the end of 31
// December 2024, P's last day, and 9,800,000 Ft when the re-contract is marked in March 2025. The new locked sum is the
// higher of its value and its cost on that day, 10,000,000 Ft (67/B. § (10) bb)); its yield on the day it is marked is
// −200,000 Ft, and it is taxed nothing. The old rule took the click day's value: 9,800,000 Ft.
func TestFinding5TheReContractsValue(t *testing.T) {
	carried, _ := carriedInAccount("2024-12-31", "TBSZ 2019", nil,
		[]holdingOnDay{{"bond", "MÁP 2029/Q2", p("9500000"), p("10000000")}})
	if got, want := carriedString(carried), `[carried/bond "MÁP 2029/Q2 of TBSZ 2019, the higher of value and cost" `+
		`2024-12-31 10000000] `; got != want {
		t.Errorf("carried %s\nwant %s", got, want)
	}
	e := estimateOn(tbsz{2024, extendedWhole, true}, "2025-03-15", ft("9800000"), nil, carried, nil)
	if got, want := e.lockedSum.String()+"; yield "+e.yield.String()+"; tax "+taxString(e.tax),
		"10000000; yield -200000; tax 0 + 0 = 0"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
}

// TestCarriedInAccountIsCashAndTheHigherOfValueAndCost: in P's own account, the account at the end of P's last day: its
// cash in every currency, and each holding at the higher of its value and its cost (rule 9). A holding the core cannot
// value counts at its cost, one without a cost at its value, and each is named; one with neither, and cash without a
// rate, is left out, and named.
func TestCarriedInAccountIsCashAndTheHigherOfValueAndCost(t *testing.T) {
	carried, leftOut := carriedInAccount("2024-12-31", "TBSZ 2019",
		[]cashIn{{"HUF", p("1000000")}, {"EUR", p("400000")}, {"USD", nil}},
		[]holdingOnDay{
			{"up", "Up", p("3000000"), p("2000000")},
			{"down", "Down", p("1500000"), p("2500000")},
			{"novalue", "No value", nil, p("700000")},
			{"nocost", "No cost", p("600000"), nil},
			{"none", "Nothing", nil, nil},
		})
	if got, want := carriedString(carried), `[carried/cash "Cash of TBSZ 2019" 2024-12-31 1400000] `+
		`[carried/up "Up of TBSZ 2019, the higher of value and cost" 2024-12-31 3000000] `+
		`[carried/down "Down of TBSZ 2019, the higher of value and cost" 2024-12-31 2500000] `+
		`[carried/novalue "No value of TBSZ 2019, the higher of value and cost" 2024-12-31 700000] `+
		`[carried/nocost "No cost of TBSZ 2019, the higher of value and cost" 2024-12-31 600000] `+
		`[carried/none "Nothing of TBSZ 2019, the higher of value and cost" 2024-12-31 -] `; got != want {
		t.Errorf("carried %s\nwant %s", got, want)
	}
	if got, want := leftOut, []string{
		"no USD/HUF rate on 2024-12-31",
		"no value for No value on 2024-12-31, counted at its cost",
		"no cost for No cost on 2024-12-31, counted at its value",
		"no value or cost for Nothing on 2024-12-31",
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("left out %q\nwant %q", got, want)
	}
	for _, r := range carried {
		if !r.paidIn || r.date != "2024-12-31" {
			t.Errorf("%+v is not paid in on P's last day", r)
		}
	}
}

// transferIn is a transfer in from the account from, in forints; units moved, when given, with their instrument and
// the forints they cost ("" for no rate).
func transferIn(id, date, from, huf string, units *movedUnits) moneyRow {
	f := in(id, date, "transferIn", huf)
	f.otherID, f.other, f.units = from, "Main · Erste", units
	return f
}

// TestFinding6NoSaleAndPurchase: a TBSZ 2019 of Main re-contracted into Side by transfers dated 31 December 2024, its
// last day: 2,000,000 Ft of cash counts at its amount; a fund moved in two transfers, worth 1,000,000 and 1,500,000
// Ft and costing 1,200,000 and 1,000,000 Ft, counts at the higher of the two sums, 2,500,000 Ft, per instrument, not
// per transfer (which would be 2,700,000 Ft); a bond worth 3,000,000 Ft that cost 3,500,000 Ft counts at its cost.
// The new locked sum is 8,000,000 Ft, and the money paid in during 2024 otherwise, a deposit of 500,000 Ft, adds to
// it. A transfer from Main on another day, or from another account that day, is not the re-contract's, and is paid in
// as any other row. The old rule wrote a sale and a purchase at the click day's value.
func TestFinding6NoSaleAndPurchase(t *testing.T) {
	rows := []moneyRow{
		in("dep", "2024-03-01", "deposit", "500000"),
		transferIn("early", "2024-06-01", accMain, "100000", nil),
		transferIn("cash", "2024-12-31", accMain, "2000000", nil),
		transferIn("fund1", "2024-12-31", accMain, "1000000", &movedUnits{"ins-fund", "Fund", p("1200000"), ""}),
		transferIn("bond", "2024-12-31", accMain, "3000000", &movedUnits{"ins-bond", "Bond", p("3500000"), ""}),
		transferIn("fund2", "2024-12-31", accMain, "1500000", &movedUnits{"ins-fund", "Fund", p("1000000"), ""}),
		transferIn("kincstar", "2024-12-31", accKincstar, "50000", nil),
		out("wd", "2025-02-01", "withdrawal", "1"),
	}
	carried, rest, leftOut := carriedByTransfers("2024-12-31", accMain, rows)
	if got, want := carriedString(carried), `[cash "" 2024-12-31 2000000] `+
		`[carried/ins-fund "Fund from Main · Erste, the higher of value and cost" 2024-12-31 2500000] `+
		`[carried/ins-bond "Bond from Main · Erste, the higher of value and cost" 2024-12-31 3500000] `; got != want {
		t.Errorf("carried %s\nwant %s", got, want)
	}
	if got, want := ids(rest), []string{"dep", "early", "kincstar", "wd"}; !reflect.DeepEqual(got, want) {
		t.Errorf("the rest %v, want %v", got, want)
	}
	if len(leftOut) != 0 {
		t.Errorf("left out %v", leftOut)
	}
	e := estimateOn(tbsz{2024, extendedWhole, true}, "2025-01-15", ft("9000000"), nil, append(carried, rest...), nil)
	if got, want := estimateString(e), "locked 8650000 from [cash carried/ins-fund carried/ins-bond dep early kincstar]; "+
		"yield 350000; tax 52500 + 0 = 52500; on 2027-12-31 at 0.1 + 0: 35000 + 0 = 35000"; got != want {
		t.Errorf("%s\nwant %s", got, want)
	}
}

// TestCarriedByTransfersWithoutARate: units whose cost has no forint rate count at the transfers' amount, and those
// whose amount has none at their cost, each named; with neither, they are left out, and named.
func TestCarriedByTransfersWithoutARate(t *testing.T) {
	noAmount := transferIn("b", "2024-12-31", accMain, "0", &movedUnits{"ins-b", "B", p("700000"), ""})
	noAmount.huf, noAmount.unconverted = nil, "no EUR/HUF rate on 2024-12-31"
	neither := transferIn("c", "2024-12-31", accMain, "0", &movedUnits{"ins-c", "C", nil, "no USD/HUF rate on 2019-03-01"})
	neither.huf, neither.unconverted = nil, "no USD/HUF rate on 2024-12-31"
	rows := []moneyRow{
		transferIn("a", "2024-12-31", accMain, "600000", &movedUnits{"ins-a", "A", nil, "no USD/HUF rate on 2019-03-01"}),
		noAmount, neither,
	}
	carried, _, leftOut := carriedByTransfers("2024-12-31", accMain, rows)
	if got, want := carriedString(carried), `[carried/ins-a "A from Main · Erste, the higher of value and cost" 2024-12-31 600000] `+
		`[carried/ins-b "B from Main · Erste, the higher of value and cost" 2024-12-31 700000] `+
		`[carried/ins-c "C from Main · Erste, the higher of value and cost" 2024-12-31 -] `; got != want {
		t.Errorf("carried %s\nwant %s", got, want)
	}
	if got, want := leftOut, []string{
		"no USD/HUF rate on 2019-03-01, so A counted at its amount",
		"no EUR/HUF rate on 2024-12-31, so B counted at its cost",
		"no USD/HUF rate on 2024-12-31",
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("left out %q\nwant %q", got, want)
	}
}

// TestReContractChecks: a TBSZ can be re-contracted from another of the owner's TBSZs, five years older, that no
// other TBSZ names already, and that does not end at year 3 (rule 9); the TBSZ itself may name the one it already
// names.
func TestReContractChecks(t *testing.T) {
	all := []Mark{
		read(t, Mark{AccountID: accMain, CollectionYear: "2019"}),
		read(t, Mark{AccountID: accSide, CollectionYear: "2019"}),
		read(t, Mark{AccountID: accSide, CollectionYear: "2020"}),
		read(t, Mark{AccountID: accKincstar, CollectionYear: "2024", ReContractedFrom: ptrTo("acc-side/2019")}),
		read(t, Mark{AccountID: accMain, CollectionYear: "2020", ExtendedAtYear3: extendedNo}),
	}
	for _, c := range []struct {
		self, from string
		year       int
		want       string
	}{
		{"acc-main/2024", "acc-main/2019", 2024, ""},
		{"acc-side/2024", "acc-main/2019", 2024, ""},
		{"acc-main/2024", "acc-gone/2019", 2024, "Choose one of the options."},
		{"acc-main/2024", "acc-side/2020", 2024, "Choose a TBSZ of 2019: a re-contract's collection year is five years after the old one's."},
		{"acc-main/2024", "acc-side/2019", 2024, "Another TBSZ is already re-contracted from that one."},
		{"acc-kincstar/2024", "acc-side/2019", 2024, ""},
		{"acc-kincstar/2025", "acc-main/2020", 2025, "TBSZ 2020 ends at year 3: only a TBSZ that reaches the end of its " +
			"five-year period can be re-contracted."},
	} {
		if got := reContractError(all, c.self, c.year, c.from); got != c.want {
			t.Errorf("%s from %s: %q, want %q", c.self, c.from, got, c.want)
		}
	}
}

// read is the mark with its year read, as the plugin reads a stored one.
func read(t *testing.T, m Mark) Mark {
	t.Helper()
	if err := m.read(); err != nil {
		t.Fatal(err)
	}
	return m
}

func ptrTo(s string) *string { return &s }
