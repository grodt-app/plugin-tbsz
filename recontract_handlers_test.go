package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/sdk"
)

// reContract marks the account as a TBSZ of the year, signed by 2024, re-contracted from the TBSZ under the key from,
// and checks that it closes the flow.
func reContract(t *testing.T, m *memory, b *books, account, year, from string) {
	t.Helper()
	res := markWith(t, m, b, map[string]string{"accountId": account, "collectionYear": year,
		"extensionAtYear3": extensionAutomatic, "extendedAtYear3": extendedWhole, "signedBy2024": "yes",
		"reContractedFrom": from})
	if _, ok := res.(sdk.CloseResult); !ok {
		t.Fatalf("marking %s %s re-contracted from %s: %#v", account, year, from, res)
	}
}

// panelWith is the Account panel called with the parameters, as the core reads it.
func panelWith(t *testing.T, m *memory, b *books, account, year string) []string {
	t.Helper()
	return shown(reader{t}.view(panel(m, b, sdk.ViewRequest{Params: map[string]string{"accountId": account,
		"collectionYear": year}})))
}

func showsExactly(t *testing.T, what string, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s:\n%s\nwant\n%s", what, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func showsInOrder(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !inOrder(got, want...) {
		t.Errorf("%s:\n%s\nwant, in order,\n%s", what, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// selectLine is the mark form's or Settings' line of the select "Re-contracted from", with its options and value.
const selectLine = "  reContractedFrom (select none:None"

func TestMarkFormOffersTheTBSZsFiveYearsOlder(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	b.accounts["acc-growth"] = sdk.AccountSummary{ID: "acc-growth", Name: "Growth", BrokerageID: "brk-erste", Brokerage: "Erste"}
	b.accounts["acc-short"] = sdk.AccountSummary{ID: "acc-short", Name: "Short", BrokerageID: "brk-erste", Brokerage: "Erste"}
	marked(t, m, b, accMain, "2019", extensionAutomatic, extendedWhole, "yes")
	marked(t, m, b, accKincstar, "2019", extensionAutomatic, extendedWhole, "yes")
	marked(t, m, b, accSide, "2020", extensionAutomatic, extendedWhole, "yes")
	// Neither a TBSZ that ends at year 3 nor a broken one is offered.
	marked(t, m, b, "acc-short", "2019", extensionNewContract, extendedNo, "yes")
	marked(t, m, b, "acc-growth", "2019", extensionAutomatic, extendedWhole, "yes")
	b.row("acc-growth", "2023-06-01", "withdrawal", moneyOut, "1")
	got := markForm(t, m, b, map[string]string{"accountId": accSide, "collectionYear": "2024"})
	want := selectLine + ",acc-kincstar/2019:TBSZ 2019 · Állampapír · Kincstár,acc-main/2019:TBSZ 2019 · Main · Erste) " +
		"Re-contracted from = none"
	if !strings.HasSuffix(got, "\n"+want) {
		t.Errorf("the form:\n%s\nwant last\n%s", got, want)
	}
	// A TBSZ named already is offered no more; the one picked stays picked.
	reContract(t, m, b, accKincstar, "2024", "acc-kincstar/2019")
	got = markForm(t, m, b, map[string]string{"accountId": accSide, "collectionYear": "2024", "reContractedFrom": "acc-main/2019"})
	if want := selectLine + ",acc-main/2019:TBSZ 2019 · Main · Erste) Re-contracted from = acc-main/2019"; !strings.HasSuffix(got, "\n"+want) {
		t.Errorf("the form:\n%s\nwant last\n%s", got, want)
	}
	// With no TBSZ five years older to offer, the form has no such field.
	if got := markForm(t, m, b, map[string]string{"accountId": accSide, "collectionYear": "2026"}); strings.Contains(got, "reContractedFrom") {
		t.Errorf("the form:\n%s", got)
	}
}

// TestMarkReContracted: a TBSZ marked re-contracted from another keeps its key; "none" keeps none.
func TestMarkReContracted(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2019", extensionAutomatic, extendedWhole, "yes")
	reContract(t, m, b, accSide, "2024", "acc-main/2019")
	reContract(t, m, b, accKincstar, "2024", "none")
	if got := m.marks()["acc-side/2024"].ReContractedFrom; got == nil || *got != "acc-main/2019" {
		t.Errorf("re-contracted from %v", got)
	}
	if got := m.marks()["acc-kincstar/2024"].ReContractedFrom; got != nil {
		t.Errorf("none kept as %v", *got)
	}
}

// TestMarkReContractedRefuses: marking checks that the old TBSZ is the owner's, five years older, and named by no other
// TBSZ; and that it reaches the end of its five-year period (67/B. § (10) b)), as far as the plugin can tell: not one
// that ends at year 3, not extended, nor one broken by money withdrawn. Each refusal is beside the field, and keeps
// nothing.
func TestMarkReContractedRefuses(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	b.accounts["acc-growth"] = sdk.AccountSummary{ID: "acc-growth", Name: "Growth", BrokerageID: "brk-erste", Brokerage: "Erste"}
	marked(t, m, b, accMain, "2019", extensionAutomatic, extendedWhole, "yes")
	marked(t, m, b, accKincstar, "2020", extensionAutomatic, extendedWhole, "yes")
	marked(t, m, b, accSide, "2019", extensionNewContract, extendedNo, "yes") // ends on 2022-12-31
	marked(t, m, b, "acc-growth", "2019", extensionAutomatic, extendedWhole, "yes")
	b.row("acc-growth", "2019-02-01", "deposit", moneyIn, "1000000")
	b.row("acc-growth", "2021-06-01", "withdrawal", moneyOut, "1") // broken on 2021-06-01
	reContract(t, m, b, accMain, "2024", "acc-main/2019")
	before := m.marks()
	for from, want := range map[string]string{
		"acc-main/2018":     "Choose one of the options.",
		"acc-kincstar/2020": "Choose a TBSZ of 2019: a re-contract's collection year is five years after the old one's.",
		"acc-main/2019":     "Another TBSZ is already re-contracted from that one.",
		"acc-side/2019": "TBSZ 2019 ends at year 3: only a TBSZ that reaches the end of its five-year period can be " +
			"re-contracted.",
		"acc-growth/2019": "TBSZ 2019 is broken: only a TBSZ that reaches the end of its five-year period can be " +
			"re-contracted.",
	} {
		res := markWith(t, m, b, map[string]string{"accountId": accSide, "collectionYear": "2024",
			"extensionAtYear3": extensionAutomatic, "extendedAtYear3": extendedWhole, "signedBy2024": "yes",
			"reContractedFrom": from})
		if fe, ok := res.(sdk.FieldErrorsResult); !ok || !reflect.DeepEqual(fe.Fields, map[string]string{"reContractedFrom": want}) {
			t.Errorf("from %s: %#v, want %q", from, res, want)
		}
	}
	if !reflect.DeepEqual(m.marks(), before) {
		t.Errorf("kept %v", m.marks())
	}
}

// transferBooks are a demo: a TBSZ 2019 of Main, 5,000,000 Ft paid in during 2019, re-contracted into Side by
// transfers dated 31 December 2024, its last day: 2,000,000 Ft of cash; a fund in two transfers worth 1,000,000 and
// 1,500,000 Ft, costing 1,200,000 and 1,000,000 Ft; and a bond worth 3,000,000 Ft that cost 3,500,000 Ft. Main is
// empty after them. Side had 500,000 Ft paid in during 2024 too, and is worth 9,000,000 Ft today, 2026-11-23.
func transferBooks(t *testing.T) (*memory, *books) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2019", extensionAutomatic, extendedWhole, "yes")
	b.row(accMain, "2019-02-01", "deposit", moneyIn, "5000000")
	for _, amount := range []string{"2000000", "1000000", "1500000", "3000000"} {
		b.row(accMain, "2024-12-31", "transferOut", moneyOut, amount)
	}
	b.worthOnDay(accMain, "2024-12-31", "0")
	b.worthOn(accMain, "0")
	b.row(accSide, "2024-03-01", "deposit", moneyIn, "500000")
	b.transfer(accSide, "2024-12-31", accMain, "2000000", "", "", "")
	b.transfer(accSide, "2024-12-31", accMain, "1000000", "ins-fund", "Fund", "1200000")
	b.transfer(accSide, "2024-12-31", accMain, "3000000", "ins-bond", "Bond", "3500000")
	b.transfer(accSide, "2024-12-31", accMain, "1500000", "ins-fund", "Fund", "1000000")
	b.worthOn(accSide, "9000000")
	return m, b
}

// TestFinding6MarkingAReContractWritesOnlyItsMark: marking the demo's re-contract writes its mark, one document, and
// nothing else: no transaction, no sale and no purchase. The new TBSZ's locked sum takes the cash at its amount and the
// units at the higher of their amount and cost, per instrument: 2,000,000 + 2,500,000 + 3,500,000 Ft, then the 500,000
// Ft paid in otherwise during 2024. The old rule wrote a sale and a purchase.
func TestFinding6MarkingAReContractWritesOnlyItsMark(t *testing.T) {
	m, b := transferBooks(t)
	m.writes = nil
	reContract(t, m, b, accSide, "2024", "acc-main/2019")
	if want := []string{"putDocument tbsz acc-side/2024"}; !reflect.DeepEqual(m.writes, want) {
		t.Errorf("wrote %q, want %q", m.writes, want)
	}
	showsExactly(t, "the new TBSZ's panel", panelOf(t, m, b, accSide), []string{
		"# TBSZ 2024 | Three-year period",
		"State: Three-year period",
		"# TBSZ",
		"Locked sum: 8500000 HUF",
		"Lock yield today: 500000 HUF (up)",
		"# Tax",
		"Tax if broken today: 75000 HUF",
		"Szja ratio 0.15: 75000 HUF",
		"Szocho ratio 0: 0 HUF",
		"# Next milestone",
		"Next milestone: date 2027-12-31",
		"Szja then ratio 0.1: 50000 HUF",
		"Szocho then ratio 0: 0 HUF",
		"Tax then on today's yield: 50000 HUF",
		"# Lock periods",
		"Collection year ends: date 2024-12-31",
		"Three-year period ends: date 2027-12-31",
		"Five-year period ends: date 2029-12-31",
		"# Paid in during 2024",
		"Transfer in from Main · Erste | date 2024-12-31 | 2000000 HUF | ",
		"Fund from Main · Erste, the higher of value and cost | date 2024-12-31 | 2500000 HUF | ",
		"Bond from Main · Erste, the higher of value and cost | date 2024-12-31 | 3500000 HUF | ",
		"Deposit | date 2024-03-01 | 500000 HUF | ",
		"Re-contracted from TBSZ 2019 | Main · Erste | date 2024-12-31 |  → view panel accountId=acc-main collectionYear=2019",
		"Estimate at ECB-based rates, not tax advice.",
		"[Settings] → view settings accountId=acc-side collectionYear=2024 sheet=Settings of TBSZ 2024 | [Remove] → action remove accountId=acc-side collectionYear=2024 confirm=Remove TBSZ 2024 of Side? | The account stays as it is, with all its transactions; only its mark as a TBSZ is removed. | Remove",
	})
}

// TestPanelOfTheOldTBSZ: once another TBSZ names it, the old TBSZ is re-contracted on its last day, into the new one's
// account, with its figures fixed on that day at 0 % (an end): its value then, nothing, plus the 7,500,000 Ft moved out
// that day, less the 5,000,000 Ft locked. A row opens the new TBSZ's panel.
func TestPanelOfTheOldTBSZ(t *testing.T) {
	m, b := transferBooks(t)
	reContract(t, m, b, accSide, "2024", "acc-main/2019")
	showsExactly(t, "the old TBSZ's panel", panelOf(t, m, b, accMain), []string{
		"# TBSZ 2019 | Re-contracted",
		"Re-contracted into: Side · Erste",
		"# TBSZ",
		"Locked sum: 5000000 HUF",
		"Fixed lock yield: 2500000 HUF (up)",
		"# Tax",
		"Fixed tax: 0 HUF",
		"Szja ratio 0: 0 HUF",
		"Szocho ratio 0: 0 HUF",
		"Its money runs on in TBSZ 2024.",
		"# Lock periods",
		"Collection year ends: date 2019-12-31",
		"Three-year period ends: date 2022-12-31",
		"Five-year period ends: date 2024-12-31",
		"# Paid in during 2019",
		"Deposit | date 2019-02-01 | 5000000 HUF | ",
		"Re-contracted into TBSZ 2024 | Side · Erste | date 2024-12-31 |  → view panel accountId=acc-side collectionYear=2024",
		"Estimate at ECB-based rates, not tax advice.",
		"[Settings] → view settings accountId=acc-main collectionYear=2019 sheet=Settings of TBSZ 2019 | [Remove] → action remove accountId=acc-main collectionYear=2019 confirm=Remove TBSZ 2019 of Main? | The account stays as it is, with all its transactions; only its mark as a TBSZ is removed. | Remove",
	})
	if got, want := overviewOf(t, m, b), strings.Join([]string{
		"# TBSZ (plus Mark an account as TBSZ → view mark sheet=Mark an account as TBSZ)",
		"Market value: 9000000 HUF | Estimated tax: 75000 HUF",
		"# 2024 [Three-year period]",
		"Side | Erste | 9000000 HUF | Tax 75000 HUF → view panel accountId=acc-side collectionYear=2024 page=1",
		"# 2019 [Re-contracted]",
		"Main | Erste | 0 HUF | Tax 0 HUF → view panel accountId=acc-main collectionYear=2019 page=1",
		"Estimate at ECB-based rates, not tax advice.",
	}, "\n"); got != want {
		t.Errorf("the overview:\n%s\nwant\n%s", got, want)
	}
}

// ownBooks are finding 5 in the Kincstár's own account: a TBSZ 2019 with 10,000,000 Ft paid in during 2019, which
// bought a bond for 10,000,000 Ft; 1,000,000 Ft more paid in on 2024-06-01, kept as cash. At the end of 31 December
// 2024, P's last day, the bond is worth 9,500,000 Ft; on every other day 9,800,000 Ft.
func ownBooks(t *testing.T) (*memory, *books) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accKincstar, "2019", extensionAutomatic, extendedWhole, "yes")
	b.row(accKincstar, "2019-01-10", "deposit", moneyIn, "10000000")
	b.row(accKincstar, "2024-06-01", "deposit", moneyIn, "1000000")
	b.holdingsOnDay(accKincstar, "2024-12-31", "1000000", holding("ins-bond", "MÁP 2029/Q2", "9500000", "10000000"))
	b.worthOn(accKincstar, "10800000")
	return m, b
}

// TestPanelOfAReContractInItsOwnAccount is finding 5 through the panel, marked on 2025-03-15: the new TBSZ 2024's
// locked sum is the account at the end of 31 December 2024, its cash, 1,000,000 Ft, plus the bond at the higher of its
// value and its cost, 10,000,000 Ft. The 1,000,000 Ft paid in during 2024 is in that cash, and is not added again (it
// would be 12,000,000 Ft). Worth 10,800,000 Ft today, its yield is −200,000 Ft. The old rule took the bond's value on
// the day it was marked, 9,800,000 Ft.
func TestPanelOfAReContractInItsOwnAccount(t *testing.T) {
	m, b := ownBooks(t)
	b.day = "2025-03-15"
	reContract(t, m, b, accKincstar, "2024", "acc-kincstar/2019")
	showsExactly(t, "the new TBSZ's panel", panelOf(t, m, b, accKincstar), []string{
		"# TBSZ 2024 | Three-year period",
		"State: Three-year period",
		"# TBSZ",
		"Locked sum: 11000000 HUF",
		"Lock yield today: -200000 HUF (down)",
		"# Tax",
		"Tax if broken today: 0 HUF",
		"Szja ratio 0.15: 0 HUF",
		"Szocho ratio 0: 0 HUF",
		"# Next milestone",
		"Next milestone: date 2027-12-31",
		"Szja then ratio 0.1: 0 HUF",
		"Szocho then ratio 0: 0 HUF",
		"Tax then on today's yield: 0 HUF",
		"# Lock periods",
		"Collection year ends: date 2024-12-31",
		"Three-year period ends: date 2027-12-31",
		"Five-year period ends: date 2029-12-31",
		"# Paid in during 2024",
		"Cash of TBSZ 2019 | date 2024-12-31 | 1000000 HUF | ",
		"MÁP 2029/Q2 of TBSZ 2019, the higher of value and cost | date 2024-12-31 | 10000000 HUF | ",
		"Money paid in during 2024 is in the account at the end of TBSZ 2019's last day, and is not added again.",
		"Re-contracted from TBSZ 2019 | Állampapír · Kincstár | date 2024-12-31 |  → view panel accountId=acc-kincstar collectionYear=2019",
		"Estimate at ECB-based rates, not tax advice.",
		"[Settings] → view settings accountId=acc-kincstar collectionYear=2024 sheet=Settings of TBSZ 2024 | [Remove] → action remove accountId=acc-kincstar collectionYear=2024 confirm=Remove TBSZ 2024 of Állampapír? | The account stays as it is, with all its transactions; only its mark as a TBSZ is removed. | Remove",
	})
	showsInOrder(t, "the old TBSZ's panel", panelWith(t, m, b, accKincstar, "2019"),
		"# TBSZ 2019 | Re-contracted", "Re-contracted into: Állampapír · Kincstár", "Locked sum: 10000000 HUF",
		"Fixed lock yield: 500000 HUF (up)", "Fixed tax: 0 HUF",
		"Re-contracted into TBSZ 2024 | Állampapír · Kincstár | date 2024-12-31 |  → view panel accountId=acc-kincstar collectionYear=2024")
}

// TestFinding10TheLastDaysFigures: a re-contract marked any time after the old TBSZ's last day takes the figures of
// that day, not of the day it was marked: the locked sum is 11,000,000 Ft whether marked on 1 January 2025, in March
// 2025 or in November 2026, though the bond is worth 9,800,000 Ft on each of those days. The old rule took the click
// day's figures, and could be recorded only from 1 January 2025.
func TestFinding10TheLastDaysFigures(t *testing.T) {
	for _, day := range []string{"2024-12-31", "2025-01-01", "2025-03-15", "2026-11-23"} {
		m, b := ownBooks(t)
		b.day = day
		reContract(t, m, b, accKincstar, "2024", "acc-kincstar/2019")
		showsInOrder(t, "marked on "+day, panelOf(t, m, b, accKincstar), "Locked sum: 11000000 HUF")
	}
}

// TestAReContractMarkedBeforeTheLastDay: marked on 23 November 2024, before the old TBSZ's last day, the new TBSZ's
// locked sum is known only from 31 December 2024. Until then the account's panel shows the old TBSZ, which runs on and
// has a real tax if broken today, with a row that opens the new one (the spec: "it shows the one that runs"); the new
// one, opened by that row, shows that day, and no figure. From that day the account's panel shows the new one.
func TestAReContractMarkedBeforeTheLastDay(t *testing.T) {
	m, b := ownBooks(t)
	b.day = "2024-11-23"
	reContract(t, m, b, accKincstar, "2024", "acc-kincstar/2019")
	showsExactly(t, "the account's panel", panelOf(t, m, b, accKincstar), []string{
		"# TBSZ 2019 | Two-year period",
		"State: Two-year period",
		"# TBSZ",
		"Locked sum: 10000000 HUF",
		"Lock yield today: 800000 HUF (up)",
		"# Tax",
		"Tax if broken today: 80000 HUF",
		"Szja ratio 0.1: 80000 HUF",
		"Szocho ratio 0: 0 HUF",
		"# Next milestone",
		"Next milestone: date 2024-12-31",
		"Szja then ratio 0: 0 HUF",
		"Szocho then ratio 0: 0 HUF",
		"Tax then on today's yield: 0 HUF",
		"# Lock periods",
		"Collection year ends: date 2019-12-31",
		"Three-year period ends: date 2022-12-31",
		"Five-year period ends: date 2024-12-31",
		"# Paid in during 2019",
		"Deposit | date 2019-01-10 | 10000000 HUF | ",
		"Re-contracted into TBSZ 2024 | Állampapír · Kincstár | date 2024-12-31 |  → view panel accountId=acc-kincstar collectionYear=2024",
		"Estimate at ECB-based rates, not tax advice.",
		"[Settings] → view settings accountId=acc-kincstar collectionYear=2019 sheet=Settings of TBSZ 2019 | [Remove] → action remove accountId=acc-kincstar collectionYear=2019 confirm=Remove TBSZ 2019 of Állampapír? | The account stays as it is, with all its transactions; only its mark as a TBSZ is removed. | Remove",
	})
	showsExactly(t, "the new TBSZ's panel", panelWith(t, m, b, accKincstar, "2024"), []string{
		"# TBSZ 2024 | Collection year",
		"State: Collection year",
		"# TBSZ",
		"Locked sum known from: date 2024-12-31",
		"# Lock periods",
		"Collection year ends: date 2024-12-31",
		"Three-year period ends: date 2027-12-31",
		"Five-year period ends: date 2029-12-31",
		"Re-contracted from TBSZ 2019 | Állampapír · Kincstár | date 2024-12-31 |  → view panel accountId=acc-kincstar collectionYear=2019",
		"Estimate at ECB-based rates, not tax advice.",
		"[Settings] → view settings accountId=acc-kincstar collectionYear=2024 sheet=Settings of TBSZ 2024 | [Remove] → action remove accountId=acc-kincstar collectionYear=2024 confirm=Remove TBSZ 2024 of Állampapír? | The account stays as it is, with all its transactions; only its mark as a TBSZ is removed. | Remove",
	})
	if got, want := overviewOf(t, m, b), strings.Join([]string{
		"# TBSZ (plus Mark an account as TBSZ → view mark sheet=Mark an account as TBSZ)",
		"Market value: 10800000 HUF | Estimated tax: 80000 HUF",
		"# 2024 [Collection year]",
		"Állampapír | Kincstár | From date 2024-12-31 |  → view panel accountId=acc-kincstar collectionYear=2024 page=1",
		"# 2019 [Two-year period]",
		"Állampapír | Kincstár | 10800000 HUF | Tax 80000 HUF → view panel accountId=acc-kincstar collectionYear=2019 page=1",
		"Estimate at ECB-based rates, not tax advice.",
	}, "\n"); got != want {
		t.Errorf("the overview:\n%s\nwant\n%s", got, want)
	}
	b.day = "2024-12-31"
	showsInOrder(t, "on the last day", panelOf(t, m, b, accKincstar), "Locked sum: 11000000 HUF")
}

// TestSettingsReContractedFrom: Settings show and save "re-contracted from", with the marking's checks; None removes it.
func TestSettingsReContractedFrom(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2019", extensionAutomatic, extendedWhole, "yes")
	marked(t, m, b, accKincstar, "2019", extensionAutomatic, extendedWhole, "yes")
	marked(t, m, b, accSide, "2024", extensionAutomatic, extendedWhole, "yes")
	reContract(t, m, b, accKincstar, "2024", "acc-kincstar/2019")
	side := map[string]string{"accountId": accSide, "collectionYear": "2024"}
	got := strings.Join(shown(reader{t}.view(settingsOf(m, b, sdk.ViewRequest{Params: side}))), "\n")
	if want := selectLine + ",acc-main/2019:TBSZ 2019 · Main · Erste) Re-contracted from = none"; !strings.HasSuffix(got, "\n"+want) {
		t.Errorf("the settings:\n%s\nwant last\n%s", got, want)
	}
	save := func(values map[string]string) sdk.ActionResult {
		return reader{t}.result(saveSettings(m, b, sdk.ActionRequest{Params: side, Values: values}))
	}
	named := sdk.FieldErrorsResult{Fields: map[string]string{"reContractedFrom": "Another TBSZ is already re-contracted from that one."}}
	if res := save(map[string]string{"reContractedFrom": "acc-kincstar/2019"}); !reflect.DeepEqual(res, named) {
		t.Errorf("a TBSZ named already: %#v", res)
	}
	if _, ok := save(map[string]string{"reContractedFrom": "acc-main/2019"}).(sdk.RefreshResult); !ok {
		t.Fatal("not saved")
	}
	if got := m.marks()["acc-side/2024"].ReContractedFrom; got == nil || *got != "acc-main/2019" {
		t.Errorf("re-contracted from %v", got)
	}
	got = strings.Join(shown(reader{t}.view(settingsOf(m, b, sdk.ViewRequest{Params: side}))), "\n")
	if want := selectLine + ",acc-main/2019:TBSZ 2019 · Main · Erste) Re-contracted from = acc-main/2019"; !strings.HasSuffix(got, "\n"+want) {
		t.Errorf("the settings:\n%s\nwant last\n%s", got, want)
	}
	// Its own settings saved again keep it; None removes it.
	if _, ok := save(map[string]string{"signedBy2024": "no", "reContractedFrom": "acc-main/2019"}).(sdk.RefreshResult); !ok {
		t.Fatal("not saved again")
	}
	if _, ok := save(map[string]string{"reContractedFrom": "none"}).(sdk.RefreshResult); !ok {
		t.Fatal("none not saved")
	}
	if got := m.marks()["acc-side/2024"]; got.ReContractedFrom != nil || got.SignedBy2024 {
		t.Errorf("kept %+v", got)
	}
}

// TestRemoveRefusesATBSZAnotherNames: a TBSZ that another names as re-contracted from cannot be removed: the action
// refuses with a message; once the other is removed, it can be.
func TestRemoveRefusesATBSZAnotherNames(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2019", extensionAutomatic, extendedWhole, "yes")
	reContract(t, m, b, accSide, "2024", "acc-main/2019")
	old := map[string]string{"accountId": accMain, "collectionYear": "2019"}
	why := "TBSZ 2019 cannot be removed while TBSZ 2024 of Side · Erste is re-contracted from it. Remove that one " +
		"first, or set its Re-contracted from to None in its Settings."
	res := reader{t}.result(remove(m, b, sdk.ActionRequest{Params: old}))
	if msg, ok := res.(sdk.MessageResult); !ok || msg.Text != why {
		t.Errorf("removed: %#v", res)
	}
	if _, ok := m.marks()["acc-main/2019"]; !ok {
		t.Fatal("removed")
	}
	reader{t}.result(remove(m, b, sdk.ActionRequest{Params: map[string]string{"accountId": accSide, "collectionYear": "2024"}}))
	if _, ok := (reader{t}).result(remove(m, b, sdk.ActionRequest{Params: old})).(sdk.CloseResult); !ok {
		t.Error("not removed once free")
	}
	if len(m.marks()) != 0 {
		t.Errorf("kept %v", m.marks())
	}
}

// notValid are the lines of a panel whose re-contract is not valid, because the old TBSZ 2019 broke on the day.
func notValid(day string) []string {
	return []string{"Re-contract not valid: TBSZ 2019 broke on date " + day +
		". Only a TBSZ that reaches the end of its five-year period can be re-contracted, so TBSZ 2024's locked sum is " +
		"only its own money paid in."}
}

// TestAReContractFromATBSZThatBrokeLater: the demo's re-contract into Side, marked while TBSZ 2019 ran, which a
// withdrawal of 100,000 Ft back-dated to 1 March 2022 then broke, worth 5,900,000 Ft that day. Only a TBSZ that reaches
// the end of its five-year period can be re-contracted (67/B. § (10) b)), so both panels say the re-contract is not
// valid, and why. The new TBSZ takes no locked sum from the old one: its locked sum is its own money paid in during
// 2024, as any TBSZ's (rule 4), the transfers at their amounts, 8,000,000 Ft, not 8,500,000 Ft. The old one is broken,
// its yield of 1,000,000 Ft fixed on that day at 15 %.
func TestAReContractFromATBSZThatBrokeLater(t *testing.T) {
	m, b := transferBooks(t)
	reContract(t, m, b, accSide, "2024", "acc-main/2019")
	b.row(accMain, "2022-03-01", "withdrawal", moneyOut, "100000")
	b.worthOnDay(accMain, "2022-03-01", "5900000")
	showsExactly(t, "the new TBSZ's panel", panelOf(t, m, b, accSide), append(append([]string{
		"# TBSZ 2024 | Three-year period",
		"State: Three-year period",
	}, notValid("2022-03-01")...),
		"# TBSZ",
		"Locked sum: 8000000 HUF",
		"Lock yield today: 1000000 HUF (up)",
		"# Tax",
		"Tax if broken today: 150000 HUF",
		"Szja ratio 0.15: 150000 HUF",
		"Szocho ratio 0: 0 HUF",
		"# Next milestone",
		"Next milestone: date 2027-12-31",
		"Szja then ratio 0.1: 100000 HUF",
		"Szocho then ratio 0: 0 HUF",
		"Tax then on today's yield: 100000 HUF",
		"# Lock periods",
		"Collection year ends: date 2024-12-31",
		"Three-year period ends: date 2027-12-31",
		"Five-year period ends: date 2029-12-31",
		"# Paid in during 2024",
		"Deposit | date 2024-03-01 | 500000 HUF | ",
		"Transfer in from Main · Erste | date 2024-12-31 | 2000000 HUF | ",
		"Transfer in from Main · Erste | date 2024-12-31 | 1000000 HUF | ",
		"Transfer in from Main · Erste | date 2024-12-31 | 3000000 HUF | ",
		"Transfer in from Main · Erste | date 2024-12-31 | 1500000 HUF | ",
		"Re-contracted from TBSZ 2019 | Main · Erste | date 2024-12-31 |  → view panel accountId=acc-main collectionYear=2019",
		"Estimate at ECB-based rates, not tax advice.",
		"[Settings] → view settings accountId=acc-side collectionYear=2024 sheet=Settings of TBSZ 2024 | [Remove] → action remove accountId=acc-side collectionYear=2024 confirm=Remove TBSZ 2024 of Side? | The account stays as it is, with all its transactions; only its mark as a TBSZ is removed. | Remove",
	))
	showsExactly(t, "the old TBSZ's panel", panelOf(t, m, b, accMain), append(append([]string{
		"# TBSZ 2019 | Broken",
		"Broken on: date 2022-03-01",
	}, notValid("2022-03-01")...),
		"# TBSZ",
		"Locked sum: 5000000 HUF",
		"Fixed lock yield: 1000000 HUF (up)",
		"# Tax",
		"Fixed tax: 150000 HUF",
		"Szja ratio 0.15: 150000 HUF",
		"Szocho ratio 0: 0 HUF",
		"Later gains are taxed outside the TBSZ, and are not shown here.",
		"# Lock periods",
		"Collection year ends: date 2019-12-31",
		"Three-year period ends: date 2022-12-31",
		"Five-year period ends: date 2024-12-31",
		"# Paid in during 2019",
		"Deposit | date 2019-02-01 | 5000000 HUF | ",
		"Re-contracted into TBSZ 2024 | Side · Erste | date 2024-12-31 |  → view panel accountId=acc-side collectionYear=2024",
		"Estimate at ECB-based rates, not tax advice.",
		"[Settings] → view settings accountId=acc-main collectionYear=2019 sheet=Settings of TBSZ 2019 | [Remove] → action remove accountId=acc-main collectionYear=2019 confirm=Remove TBSZ 2019 of Main? | The account stays as it is, with all its transactions; only its mark as a TBSZ is removed. | Remove",
	))
	if got, want := overviewOf(t, m, b), strings.Join([]string{
		"# TBSZ (plus Mark an account as TBSZ → view mark sheet=Mark an account as TBSZ)",
		"Market value: 9000000 HUF | Estimated tax: 150000 HUF",
		"# 2024 [Three-year period]",
		"Side | Erste | 9000000 HUF | Tax 150000 HUF → view panel accountId=acc-side collectionYear=2024 page=1",
		"# 2019 [Broken]",
		"Main | Erste | 5900000 HUF | Tax 150000 HUF → view panel accountId=acc-main collectionYear=2019 page=1",
		"Estimate at ECB-based rates, not tax advice.",
	}, "\n"); got != want {
		t.Errorf("the overview:\n%s\nwant\n%s", got, want)
	}
}

// TestAReContractInItsOwnAccountFromATBSZThatBrokeLater: finding 5's re-contract in the Kincstár's own account, marked
// on 2025-03-15, then a withdrawal of 100,000 Ft back-dated to 1 May 2021 broke TBSZ 2019. The account's panel shows
// the new TBSZ, which runs, and that the re-contract is not valid; its locked sum is its own money paid in during 2024,
// the 1,000,000 Ft deposit, not the account at the end of TBSZ 2019's last day, so the rest of the account's value is
// lock yield.
func TestAReContractInItsOwnAccountFromATBSZThatBrokeLater(t *testing.T) {
	m, b := ownBooks(t)
	b.day = "2025-03-15"
	reContract(t, m, b, accKincstar, "2024", "acc-kincstar/2019")
	b.row(accKincstar, "2021-05-01", "withdrawal", moneyOut, "100000")
	showsExactly(t, "the account's panel", panelOf(t, m, b, accKincstar), append(append([]string{
		"# TBSZ 2024 | Three-year period",
		"State: Three-year period",
	}, notValid("2021-05-01")...),
		"# TBSZ",
		"Locked sum: 1000000 HUF",
		"Lock yield today: 9800000 HUF (up)",
		"# Tax",
		"Tax if broken today: 1470000 HUF",
		"Szja ratio 0.15: 1470000 HUF",
		"Szocho ratio 0: 0 HUF",
		"# Next milestone",
		"Next milestone: date 2027-12-31",
		"Szja then ratio 0.1: 980000 HUF",
		"Szocho then ratio 0: 0 HUF",
		"Tax then on today's yield: 980000 HUF",
		"# Lock periods",
		"Collection year ends: date 2024-12-31",
		"Three-year period ends: date 2027-12-31",
		"Five-year period ends: date 2029-12-31",
		"# Paid in during 2024",
		"Deposit | date 2024-06-01 | 1000000 HUF | ",
		"Re-contracted from TBSZ 2019 | Állampapír · Kincstár | date 2024-12-31 |  → view panel accountId=acc-kincstar collectionYear=2019",
		"Estimate at ECB-based rates, not tax advice.",
		"[Settings] → view settings accountId=acc-kincstar collectionYear=2024 sheet=Settings of TBSZ 2024 | [Remove] → action remove accountId=acc-kincstar collectionYear=2024 confirm=Remove TBSZ 2024 of Állampapír? | The account stays as it is, with all its transactions; only its mark as a TBSZ is removed. | Remove",
	))
	showsInOrder(t, "the old TBSZ's panel", panelWith(t, m, b, accKincstar, "2019"), append(append([]string{
		"# TBSZ 2019 | Broken", "Broken on: date 2021-05-01"}, notValid("2021-05-01")...),
		"Re-contracted into TBSZ 2024 | Állampapír · Kincstár | date 2024-12-31 |  → view panel accountId=acc-kincstar collectionYear=2024")...)
}
