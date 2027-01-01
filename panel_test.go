package main

import (
	"strings"
	"testing"

	"github.com/grodt-app/grodt/sdk"
)

// panelOf is the Account panel of the account, as the core reads it.
func panelOf(t *testing.T, m *memory, b *books, account string) []string {
	t.Helper()
	return shown(reader{t}.view(panel(m, b, sdk.ViewRequest{Params: map[string]string{"accountId": account}})))
}

func TestPanelOfAnAccountWithoutATBSZHasNoBlocks(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	if lines := panelOf(t, m, b, accMain); len(lines) != 0 {
		t.Errorf("an account without a TBSZ shows:\n%s", strings.Join(lines, "\n"))
	}
}

// inOrder says whether lines holds each of want, in that order.
func inOrder(lines []string, want ...string) bool {
	for _, l := range lines {
		if len(want) > 0 && l == want[0] {
			want = want[1:]
		}
	}
	return len(want) == 0
}

// TestPanelShowsTheLockPeriods is a demo: a TBSZ 2022 shows its state on the owner's today, 2026-11-23, and
// its three last days; another account shows nothing.
func TestPanelShowsTheLockPeriods(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2022", extensionAutomatic, extendedWhole, "yes")
	want := []string{
		"# TBSZ 2022 | Two-year period",
		"State: Two-year period",
		"# Lock periods",
		"Collection year ends: date 2022-12-31",
		"Three-year period ends: date 2025-12-31",
		"Five-year period ends: date 2027-12-31",
		"[Settings] → view settings accountId=acc-main collectionYear=2022 sheet=Settings of TBSZ 2022 | [Remove] → action remove accountId=acc-main collectionYear=2022 confirm=Remove TBSZ 2022 of Main? | The account stays as it is, with all its transactions; only its mark as a TBSZ is removed. | Remove",
	}
	if got := panelOf(t, m, b, accMain); !inOrder(got, want...) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("the panel:\n%s\nwant, in order,\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if lines := panelOf(t, m, b, accSide); len(lines) != 0 {
		t.Errorf("another account shows:\n%s", strings.Join(lines, "\n"))
	}
}

// TestPanelDemo is a demo: deposit 1,000,000 Ft in 2025 into a TBSZ 2025, buy and sell for 1,500,000 Ft. The
// core lists only the deposit as paid in, and values the account at its cash, 1,500,000 Ft. On the owner's today,
// 2026-11-23, the panel shows a locked sum of 1,000,000 Ft, a yield of 500,000 Ft, and 75,000 + 65,000 = 140,000 Ft if
// broken today; then 50,000 + 40,000 = 90,000 Ft on 31 December 2028; the deposit it came from; and that it is an
// estimate.
func TestPanelDemo(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2025", extensionAutomatic, extendedWhole, "no")
	b.row(accMain, "2025-02-03", "deposit", moneyIn, "1000000")
	b.worthOn(accMain, "1500000")
	want := []string{
		"# TBSZ 2025 | Three-year period",
		"State: Three-year period",
		"# TBSZ",
		"Locked sum: 1000000 HUF",
		"Lock yield today: 500000 HUF (up)",
		"# Tax",
		"Tax if broken today: 140000 HUF",
		"Szja ratio 0.15: 75000 HUF",
		"Szocho ratio 0.13: 65000 HUF",
		"# Next milestone",
		"Next milestone: date 2028-12-31",
		"Szja then ratio 0.1: 50000 HUF",
		"Szocho then ratio 0.08: 40000 HUF",
		"Tax then on today's yield: 90000 HUF",
		"# Lock periods",
		"Collection year ends: date 2025-12-31",
		"Three-year period ends: date 2028-12-31",
		"Five-year period ends: date 2030-12-31",
		"# Paid in during 2025",
		"Deposit | date 2025-02-03 | 1000000 HUF | ",
		"Estimate at ECB-based rates, not tax advice.",
		"[Settings] → view settings accountId=acc-main collectionYear=2025 sheet=Settings of TBSZ 2025 | [Remove] → action remove accountId=acc-main collectionYear=2025 confirm=Remove TBSZ 2025 of Main? | The account stays as it is, with all its transactions; only its mark as a TBSZ is removed. | Remove",
	}
	if got := panelOf(t, m, b, accMain); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the panel:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestPanelRoundsForints: a value the core converted at an exchange rate, 1,500,000.6234567890123456 Ft, makes the
// lock yield 500,000.6234… Ft: the panel reads without the core refusing it, and shows the yield rounded to whole
// forints, 500,001 Ft.
func TestPanelRoundsForints(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accKincstar, "2025", extensionNewContract, extendedNo, "no")
	b.row(accKincstar, "2025-02-03", "deposit", moneyIn, "1000000")
	b.worthOn(accKincstar, "1500000.6234567890123456")
	want := []string{"Locked sum: 1000000 HUF", "Lock yield today: 500001 HUF (up)", "Tax if broken today: 140000 HUF"}
	if got := panelOf(t, m, b, accKincstar); !inOrder(got, want...) {
		t.Errorf("the panel:\n%s\nwant, in order,\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestPanelLockedSumRows: the rows the locked sum came from are exactly those the core lists as paid in dated in the
// collection year, each in forints, with its own amount beside when it is in another currency, a transfer with its
// other account; a row the core has no rate for shows its own amount, and the partial line names it, after what the
// account's value left out. A deposit after the collection year is not among them.
func TestPanelLockedSumRows(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2025", extensionAutomatic, extendedWhole, "no")
	eur := b.row(accMain, "2025-03-01", "deposit", moneyIn, "400000")
	eur.Amount = sdk.Money{Amount: ft("1000"), Currency: "EUR"}
	tin := b.row(accMain, "2025-04-01", "transferIn", moneyIn, "300000")
	tin.OtherAccount = &sdk.AccountSummary{ID: accSide, Name: "Side", Brokerage: "Erste"}
	b.row(accMain, "2025-05-01", "buy", moneyIn, "200000")
	usd := b.row(accMain, "2025-06-01", "deposit", moneyIn, "0")
	usd.Amount, usd.Value, usd.Unconverted = sdk.Money{Amount: ft("100"), Currency: "USD"}, nil, "no USD/HUF rate on 2025-06-01"
	b.row(accMain, "2026-01-05", "deposit", moneyIn, "500000")
	b.worthOn(accMain, "1500000", "no price for XYZ Corp")
	got := panelOf(t, m, b, accMain)
	want := []string{
		"# TBSZ",
		"Locked sum: 900000 HUF",
		"Lock yield today: 600000 HUF (up)",
		"# Paid in during 2025",
		"Deposit | date 2025-03-01 | 400000 HUF | 1000 EUR",
		"Transfer in from Side · Erste | date 2025-04-01 | 300000 HUF | ",
		"Buy paid from outside | date 2025-05-01 | 200000 HUF | ",
		"Deposit | date 2025-06-01 | 100 USD | ",
		"Estimate at ECB-based rates, not tax advice.",
		"Partial: no price for XYZ Corp; no USD/HUF rate on 2025-06-01.",
		"[Settings] → view settings accountId=acc-main collectionYear=2025 sheet=Settings of TBSZ 2025 | [Remove] → action remove accountId=acc-main collectionYear=2025 confirm=Remove TBSZ 2025 of Main? | The account stays as it is, with all its transactions; only its mark as a TBSZ is removed. | Remove",
	}
	if !inOrder(got, want...) {
		t.Errorf("the panel:\n%s\nwant, in order,\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if n := strings.Count(strings.Join(got, "\n"), "| date 2026-"); n != 0 {
		t.Errorf("%d rows after the collection year:\n%s", n, strings.Join(got, "\n"))
	}
}

// TestPanelOfANegativeYield: a lock yield below zero taxes nothing.
func TestPanelOfANegativeYield(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2025", extensionAutomatic, extendedWhole, "no")
	b.row(accMain, "2025-02-03", "deposit", moneyIn, "1000000")
	b.worthOn(accMain, "800000")
	want := []string{"Lock yield today: -200000 HUF (down)", "Tax if broken today: 0 HUF", "Szja ratio 0.15: 0 HUF",
		"Szocho ratio 0.13: 0 HUF", "Tax then on today's yield: 0 HUF"}
	if got := panelOf(t, m, b, accMain); !inOrder(got, want...) {
		t.Errorf("the panel:\n%s\nwant, in order,\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestPanelOfABrokenTBSZ is a demo: a TBSZ 2025 with 1,000,000 Ft locked, broken by 200,000 Ft withdrawn on
// 2026-03-12, in year 1 of its three-year period. It keeps the figures of that day, at its rates: the account's value
// at the end of it, 1,300,000 Ft, plus the 200,000 Ft, less the locked sum, is a yield of 500,000 Ft, taxed 75,000 +
// 65,000 Ft. Today's value, a later deposit and a later withdrawal change nothing; there is no next milestone, and a
// line says that later gains are taxed outside the TBSZ (finding 4).
func TestPanelOfABrokenTBSZ(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2025", extensionAutomatic, extendedWhole, "no")
	b.row(accMain, "2025-02-03", "deposit", moneyIn, "1000000")
	b.row(accMain, "2026-03-12", "withdrawal", moneyOut, "200000")
	b.row(accMain, "2026-05-01", "deposit", moneyIn, "800000")
	b.row(accMain, "2026-06-01", "withdrawal", moneyOut, "50000")
	b.worthOnDay(accMain, "2026-03-12", "1300000")
	b.worthOn(accMain, "2900000")
	want := []string{
		"# TBSZ 2025 | Broken",
		"Broken on: date 2026-03-12",
		"# TBSZ",
		"Locked sum: 1000000 HUF",
		"Fixed lock yield: 500000 HUF (up)",
		"# Tax",
		"Fixed tax: 140000 HUF",
		"Szja ratio 0.15: 75000 HUF",
		"Szocho ratio 0.13: 65000 HUF",
		"Later gains are taxed outside the TBSZ, and are not shown here.",
		"# Lock periods",
		"Collection year ends: date 2025-12-31",
		"Three-year period ends: date 2028-12-31",
		"Five-year period ends: date 2030-12-31",
		"# Paid in during 2025",
		"Deposit | date 2025-02-03 | 1000000 HUF | ",
		"Estimate at ECB-based rates, not tax advice.",
		"[Settings] → view settings accountId=acc-main collectionYear=2025 sheet=Settings of TBSZ 2025 | [Remove] → action remove accountId=acc-main collectionYear=2025 confirm=Remove TBSZ 2025 of Main? | The account stays as it is, with all its transactions; only its mark as a TBSZ is removed. | Remove",
	}
	if got := panelOf(t, m, b, accMain); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the panel:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestPanelOfAnEndedTBSZ is another demo: a TBSZ 2019 signed by 2024 shows "Ended on 31 Dec 2024", with the
// figures of that day at 0 %: 9,000,000 Ft then, less the 5,000,000 Ft locked. Today's value and a withdrawal after it
// change nothing (finding 4); what that day's value left out is named.
func TestPanelOfAnEndedTBSZ(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2019", extensionAutomatic, extendedWhole, "yes")
	b.row(accMain, "2019-02-03", "deposit", moneyIn, "5000000")
	b.row(accMain, "2025-03-01", "withdrawal", moneyOut, "1000000")
	b.worthOnDay(accMain, "2024-12-31", "9000000", "no price for XYZ Corp")
	b.worthOn(accMain, "12000000")
	want := []string{
		"# TBSZ 2019 | Ended",
		"Ended on: date 2024-12-31",
		"# TBSZ",
		"Locked sum: 5000000 HUF",
		"Fixed lock yield: 4000000 HUF (up)",
		"# Tax",
		"Fixed tax: 0 HUF",
		"Szja ratio 0: 0 HUF",
		"Szocho ratio 0: 0 HUF",
		"Later gains are taxed outside the TBSZ, and are not shown here.",
		"# Lock periods",
		"Collection year ends: date 2019-12-31",
		"Three-year period ends: date 2022-12-31",
		"Five-year period ends: date 2024-12-31",
		"# Paid in during 2019",
		"Deposit | date 2019-02-03 | 5000000 HUF | ",
		"Estimate at ECB-based rates, not tax advice.",
		"Partial: no price for XYZ Corp.",
		"[Settings] → view settings accountId=acc-main collectionYear=2019 sheet=Settings of TBSZ 2019 | [Remove] → action remove accountId=acc-main collectionYear=2019 confirm=Remove TBSZ 2019 of Main? | The account stays as it is, with all its transactions; only its mark as a TBSZ is removed. | Remove",
	}
	if got := panelOf(t, m, b, accMain); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the panel:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestPanelOfATBSZEndedAtYear3: not extended at year 3, a TBSZ 2022 signed after 2024 ends on 31 December 2025 at 10 %
// (+8 %) (finding 11), on the figures of that day.
func TestPanelOfATBSZEndedAtYear3(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accKincstar, "2022", extensionNewContract, extendedNo, "no")
	b.row(accKincstar, "2022-02-03", "deposit", moneyIn, "1000000")
	b.worthOnDay(accKincstar, "2025-12-31", "2000000")
	b.worthOn(accKincstar, "3000000")
	want := []string{"Ended at year 3 on: date 2025-12-31", "Locked sum: 1000000 HUF", "Fixed lock yield: 1000000 HUF (up)",
		"# Tax",
		"Fixed tax: 180000 HUF", "Szja ratio 0.1: 100000 HUF", "Szocho ratio 0.08: 80000 HUF"}
	got := panelOf(t, m, b, accKincstar)
	if !inOrder(got, want...) || strings.Contains(strings.Join(got, "\n"), "milestone") {
		t.Errorf("the panel:\n%s\nwant, in order,\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestPanelStates: on the owner's today, 2026-11-23, a TBSZ in each of its states; the 2024 one with a withdrawal on
// 2026-02-01.
func TestPanelStates(t *testing.T) {
	for _, c := range []struct {
		year, extended, want string
	}{
		{"2026", extendedWhole, "State: Collection year"},
		{"2025", extendedWhole, "State: Three-year period"},
		{"2023", extendedNo, "State: Three-year period"},
		{"2022", extendedPart, "State: Two-year period"},
		{"2022", extendedNo, "Ended at year 3 on: date 2025-12-31"},
		{"2021", extendedWhole, "State: Two-year period"},
		{"2020", extendedWhole, "Ended on: date 2025-12-31"},
		{"2010", extendedNo, "Ended at year 3 on: date 2013-12-31"},
		{"2024", extendedWhole, "Broken on: date 2026-02-01"},
	} {
		m, b := newMemory(t), newBooks(t)
		ext := extensionAutomatic
		if c.extended == extendedNo {
			ext = extensionNewContract
		}
		marked(t, m, b, accMain, c.year, ext, c.extended, "yes")
		if c.year == "2024" {
			b.row(accMain, "2026-02-01", "withdrawal", moneyOut, "1")
		}
		if got := panelOf(t, m, b, accMain); len(got) < 2 || got[1] != c.want {
			t.Errorf("%s extended %s: %q, want %q", c.year, c.extended, got, c.want)
		}
	}
}

// TestPanelOfAnAccountThatHeldTwo: an account that held two TBSZs shows the one that runs, or the latest; the
// overview's row names the one it opens.
func TestPanelOfAnAccountThatHeldTwo(t *testing.T) {
	heading := func(m *memory, b *books, params map[string]string) string {
		lines := shown(reader{t}.view(panel(m, b, sdk.ViewRequest{Params: params})))
		if len(lines) == 0 {
			return ""
		}
		return lines[0]
	}
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2019", extensionAutomatic, extendedWhole, "yes") // ended 2024-12-31
	marked(t, m, b, accMain, "2013", extensionAutomatic, extendedWhole, "yes") // ended 2018-12-31
	if got := heading(m, b, map[string]string{"accountId": accMain}); got != "# TBSZ 2019 | Ended" {
		t.Errorf("both ended: %s", got)
	}
	marked(t, m, b, accMain, "2025", extensionAutomatic, extendedWhole, "yes")
	if got := heading(m, b, map[string]string{"accountId": accMain}); got != "# TBSZ 2025 | Three-year period" {
		t.Errorf("one runs: %s", got)
	}
	if got := heading(m, b, map[string]string{"accountId": accMain, "collectionYear": "2013"}); got != "# TBSZ 2013 | Ended" {
		t.Errorf("the one asked for: %s", got)
	}
	if got := heading(m, b, map[string]string{"accountId": accMain, "collectionYear": "2016"}); got != "" {
		t.Errorf("one it never held: %s", got)
	}
	if got := heading(m, b, map[string]string{"accountId": accSide, "collectionYear": "2019"}); got != "" {
		t.Errorf("another account's: %s", got)
	}
}

// TestFinding9BondsAtTheCoresValue pins what the old rule did too (where the law is open): a bond counts at
// the core's value, with no cost floor, whichever provider holds it. A TBSZ 2024 at the Kincstár with 10,000,000 Ft
// locked holds a bond bought for 10,000,000 Ft and worth 9,500,000 Ft: its lock yield is −500,000 Ft and it is taxed
// nothing, not 0 on a floor of 10,000,000 Ft. Broken, it keeps its break day's value, again with no floor.
func TestFinding9BondsAtTheCoresValue(t *testing.T) {
	bond := func(value string) sdk.DateFigures {
		v, cost := ft(value), ft("10000000")
		return sdk.DateFigures{Value: v, Cash: ft("0"), Holdings: []sdk.HoldingFigures{{InstrumentID: "ins-bond",
			Kind: "bond", Symbol: "2029/Q2", Currency: "HUF", Quantity: ft("10000000"), Value: &v, Cost: &cost}}}
	}
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accKincstar, "2024", extensionNewContract, extendedNo, "yes")
	b.row(accKincstar, "2024-01-10", "deposit", moneyIn, "10000000")
	b.worth[accKincstar] = bond("9500000")
	if got, want := panelOf(t, m, b, accKincstar), []string{"Locked sum: 10000000 HUF",
		"Lock yield today: -500000 HUF (down)", "Tax if broken today: 0 HUF"}; !inOrder(got, want...) {
		t.Errorf("the panel:\n%s\nwant, in order,\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	b.row(accKincstar, "2026-04-01", "income", moneyOut, "300000") // a coupon paid out
	b.worthBy[accKincstar] = map[string]sdk.DateFigures{"2026-04-01": bond("9600000")}
	if got, want := panelOf(t, m, b, accKincstar), []string{"Broken on: date 2026-04-01", "Locked sum: 10000000 HUF",
		"Fixed lock yield: -100000 HUF (down)", "Fixed tax: 0 HUF"}; !inOrder(got, want...) {
		t.Errorf("the panel:\n%s\nwant, in order,\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// exitBooks are a demo: a TBSZ 2021 extended in part and signed by 2024, 900,000 Ft paid in during 2021,
// worth 1,200,000 Ft at the end of 31 December 2024 after a third of it, 600,000 Ft, was taken that day, and 1,500,000
// Ft on every other day.
func exitBooks(t *testing.T) (*memory, *books) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2021", extensionAutomatic, extendedPart, "yes")
	b.row(accMain, "2021-02-03", "deposit", moneyIn, "900000")
	b.row(accMain, "2024-12-31", "withdrawal", moneyOut, "600000")
	b.worthOnDay(accMain, "2024-12-31", "1200000")
	b.worthOn(accMain, "1500000")
	return m, b
}

// exitLines are the panel's lines of the demo's partial exit: the part taken, a third, with its day; its share; its
// lock yield, a third of 1,200,000 + 600,000 − 900,000 Ft; its tax, fixed, at 10 % and no szocho; and the locked sum
// before it, which the rows paid in during 2021 add up to.
var exitLines = []string{
	"# Year-3 partial exit",
	"Part taken on date 2024-12-31: 600000 HUF",
	"Its share of the account: ratio 0.33333333",
	"Its lock yield: 300000 HUF",
	"Szja ratio 0.1: 30000 HUF",
	"Szocho ratio 0: 0 HUF",
	"Fixed tax: 30000 HUF",
	"Locked sum before: 900000 HUF",
}

// TestPanelOfAYear3PartialExit is a demo: on the owner's today, 2026-11-23, the TBSZ runs on in its
// two-year period with two thirds of its locked sum, 600,000 Ft: its lock yield today is 1,500,000 − 600,000 Ft, taxed
// 10 % if broken today, nothing on 31 December 2026. The partial exit's figures are shown, fixed. The overview's row
// and total follow the TBSZ that runs on.
func TestPanelOfAYear3PartialExit(t *testing.T) {
	m, b := exitBooks(t)
	want := append([]string{
		"# TBSZ 2021 | Two-year period",
		"State: Two-year period",
		"# TBSZ",
		"Locked sum: 600000 HUF",
		"Lock yield today: 900000 HUF (up)",
		"# Tax",
		"Tax if broken today: 90000 HUF",
		"Szja ratio 0.1: 90000 HUF",
		"Szocho ratio 0: 0 HUF",
		"# Next milestone",
		"Next milestone: date 2026-12-31",
		"Szja then ratio 0: 0 HUF",
		"Szocho then ratio 0: 0 HUF",
		"Tax then on today's yield: 0 HUF",
		"# Lock periods",
		"Collection year ends: date 2021-12-31",
		"Three-year period ends: date 2024-12-31",
		"Five-year period ends: date 2026-12-31",
	}, append(exitLines,
		"# Paid in during 2021",
		"Deposit | date 2021-02-03 | 900000 HUF | ",
		"Estimate at ECB-based rates, not tax advice.",
		"[Settings] → view settings accountId=acc-main collectionYear=2021 sheet=Settings of TBSZ 2021 | [Remove] → action remove accountId=acc-main collectionYear=2021 confirm=Remove TBSZ 2021 of Main? | The account stays as it is, with all its transactions; only its mark as a TBSZ is removed. | Remove",
	)...)
	if got := panelOf(t, m, b, accMain); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the panel:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got, want := overviewOf(t, m, b), strings.Join([]string{
		"# TBSZ (plus Mark an account as TBSZ → view mark sheet=Mark an account as TBSZ)",
		"Market value: 1500000 HUF | Estimated tax: 90000 HUF",
		"# 2021 [Two-year period]",
		"Main | Erste | 1500000 HUF | Tax 90000 HUF → view panel accountId=acc-main collectionYear=2021 page=1",
	}, "\n"); !strings.HasPrefix(got, want) {
		t.Errorf("the overview:\n%s\nwant first\n%s", got, want)
	}
}

// TestPanelAfterAYear3PartialExit: the demo's TBSZ broken in year 4 by 100,000 Ft withdrawn on 1 September 2025, worth
// 1,300,000 Ft at the end of that day, keeps a yield of 1,300,000 + 100,000 − 600,000 Ft, taxed 10 %; not broken, it
// ends on 31 December 2026 at 0, on 1,600,000 − 600,000 Ft. Both still show the partial exit. What that day's value
// left out is named.
func TestPanelAfterAYear3PartialExit(t *testing.T) {
	m, b := exitBooks(t)
	b.row(accMain, "2025-09-01", "withdrawal", moneyOut, "100000")
	b.worthOnDay(accMain, "2025-09-01", "1300000")
	want := append([]string{"Broken on: date 2025-09-01", "Locked sum: 600000 HUF", "Fixed lock yield: 800000 HUF (up)",
		"# Tax",
		"Fixed tax: 80000 HUF", "Szja ratio 0.1: 80000 HUF"}, exitLines...)
	if got := panelOf(t, m, b, accMain); !inOrder(got, want...) {
		t.Errorf("broken in year 4:\n%s\nwant, in order,\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	m, b = exitBooks(t)
	b.day = "2027-02-01"
	b.worthOnDay(accMain, "2024-12-31", "1200000", "no price for XYZ Corp")
	b.worthOnDay(accMain, "2026-12-31", "1600000")
	want = append([]string{"Ended on: date 2026-12-31", "Locked sum: 600000 HUF", "Fixed lock yield: 1000000 HUF (up)",
		"Fixed tax: 0 HUF"}, append(exitLines, "Partial: no price for XYZ Corp.")...)
	if got := panelOf(t, m, b, accMain); !inOrder(got, want...) {
		t.Errorf("ended:\n%s\nwant, in order,\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestPanelOfAPartExtensionWithNoExit: extended in part with no money withdrawn on 31 December 2024, the TBSZ runs on
// whole, and shows no partial exit.
func TestPanelOfAPartExtensionWithNoExit(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2021", extensionAutomatic, extendedPart, "yes")
	b.row(accMain, "2021-02-03", "deposit", moneyIn, "900000")
	b.worthOn(accMain, "1500000")
	got := panelOf(t, m, b, accMain)
	if want := []string{"Locked sum: 900000 HUF", "Lock yield today: 600000 HUF (up)", "Tax if broken today: 60000 HUF"}; !inOrder(got, want...) ||
		strings.Contains(strings.Join(got, "\n"), "partial exit") {
		t.Errorf("the panel:\n%s\nwant, in order, and no partial exit,\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestPanelOfAShareThatDoesNotEnd: a share of 1/7 that does not end, and the amounts from it, reach the core as whole
// forints, and its ratio with at most 8 decimals, which its strict reader takes; today's yield is 1,500,000 − 771,429 Ft.
func TestPanelOfAShareThatDoesNotEnd(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2021", extensionAutomatic, extendedPart, "no")
	b.row(accMain, "2021-02-03", "deposit", moneyIn, "900000")
	b.row(accMain, "2024-12-31", "withdrawal", moneyOut, "200000")
	b.worthOnDay(accMain, "2024-12-31", "1200000")
	b.worthOn(accMain, "1500000")
	want := []string{"Locked sum: 771429 HUF", "Lock yield today: 728571 HUF (up)",
		"# Tax",
		"Tax if broken today: 131143 HUF", "Its share of the account: ratio 0.14285714",
		"Its lock yield: 71429 HUF", "Fixed tax: 12857 HUF"}
	if got := panelOf(t, m, b, accMain); !inOrder(got, want...) {
		t.Errorf("the panel:\n%s\nwant, in order,\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestPanelAsPage: page=1 opens as a page: a PageHeader naming the account, its brokerage and TBSZ year, with the
// phase as its chip and a menu of Settings (in a sheet) and Remove (danger, confirmed with exact texts); no buttons
// follow its estimate lines.
func TestPanelAsPage(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2025", extensionAutomatic, extendedWhole, "no")
	b.row(accMain, "2025-02-03", "deposit", moneyIn, "1000000")
	b.worthOn(accMain, "1500000")
	tree := reader{t}.view(panel(m, b, sdk.ViewRequest{Params: map[string]string{
		"accountId": accMain, "collectionYear": "2025", "page": "1"}}))
	if len(tree.Nodes) == 0 || tree.Nodes[0].Type != "PageHeader" {
		t.Fatalf("the first node = %#v, want a PageHeader:\n%s", tree.Nodes, strings.Join(shown(tree), "\n"))
	}
	header := tree.Nodes[0]
	if got := wordsOf(header.Props["title"]); got != "Main" {
		t.Errorf("the header's title = %q, want Main", got)
	}
	if got := wordsOf(header.Props["line"]); got != "Erste · TBSZ 2025" {
		t.Errorf("the header's line = %q", got)
	}
	chip, ok := header.Props["chip"].(sdk.Node)
	if !ok || chip.Type != "Badge" || wordsOf(chip.Props["children"]) != "Three-year period" {
		t.Errorf("the header's chip = %#v", header.Props["chip"])
	}
	menu, ok := header.Props["menu"].([]map[string]any)
	if !ok || len(menu) != 2 {
		t.Fatalf("the header's menu = %#v, want two items", header.Props["menu"])
	}
	if got := wordsOf(menu[0]["label"]); got != "Settings" {
		t.Errorf("menu[0]'s label = %q", got)
	}
	settings, _ := menu[0]["onSelect"].(sdk.Target)
	if settings.View == nil || *settings.View != settingsView || settings.Sheet == nil || *settings.Sheet != "Settings of TBSZ 2025" {
		t.Errorf("Settings = %#v, want view %s in a sheet titled %q", settings, settingsView, "Settings of TBSZ 2025")
	}
	if got := wordsOf(menu[1]["label"]); got != "Remove" {
		t.Errorf("menu[1]'s label = %q", got)
	}
	if tone, _ := menu[1]["tone"].(string); tone != "danger" {
		t.Errorf("Remove's tone = %q, want danger", tone)
	}
	remove, _ := menu[1]["onSelect"].(sdk.Target)
	if remove.Action == nil || *remove.Action != removeAction {
		t.Errorf("Remove = %#v, want action %s", remove, removeAction)
	}
	if remove.Confirmation == nil {
		t.Fatal("Remove has no confirmation")
	}
	conf := remove.Confirmation
	if conf.Title != "Remove TBSZ 2025 of Main?" ||
		conf.Line != "The account stays as it is, with all its transactions; only its mark as a TBSZ is removed." ||
		conf.Label != "Remove" {
		t.Errorf("the confirmation = %#v", conf)
	}
	if last := tree.Nodes[len(tree.Nodes)-1]; last.Type != "Text" {
		t.Errorf("the last node = %s, want the estimate line (no buttons on a page)", last.Type)
	}
}

// TestPanelNotPage: without page, the panel starts with its heading and phase badge inline, and ends with its
// Settings and Remove buttons inline, opening the same sheet and confirmation as the page's menu.
func TestPanelNotPage(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2025", extensionAutomatic, extendedWhole, "no")
	tree := reader{t}.view(panel(m, b, sdk.ViewRequest{Params: map[string]string{
		"accountId": accMain, "collectionYear": "2025"}}))
	first := tree.Nodes[0]
	if first.Type != "Inline" {
		t.Fatalf("the first node = %s, want an Inline:\n%s", first.Type, strings.Join(shown(tree), "\n"))
	}
	parts := childrenOf(first)
	if len(parts) != 2 || parts[0].Type != "Heading" || wordsOf(parts[0].Props["children"]) != "TBSZ 2025" ||
		parts[1].Type != "Badge" || wordsOf(parts[1].Props["children"]) != "Three-year period" {
		t.Errorf("the first inline = %#v, want Heading TBSZ 2025 and its phase Badge", parts)
	}
	last := tree.Nodes[len(tree.Nodes)-1]
	if last.Type != "Inline" {
		t.Fatalf("the last node = %s, want the buttons Inline", last.Type)
	}
	buttons := childrenOf(last)
	if len(buttons) != 2 || buttons[0].Type != "Button" || buttons[1].Type != "Button" {
		t.Fatalf("the last inline = %#v, want two Buttons", buttons)
	}
	if got := wordsOf(buttons[0].Props["children"]); got != "Settings" {
		t.Errorf("button[0] = %q, want Settings", got)
	}
	settings := targetOf(buttons[0].Props["onPress"])
	if settings.View == nil || *settings.View != settingsView || settings.Sheet == nil || *settings.Sheet != "Settings of TBSZ 2025" {
		t.Errorf("Settings = %#v", settings)
	}
	if got := wordsOf(buttons[1].Props["children"]); got != "Remove" {
		t.Errorf("button[1] = %q, want Remove", got)
	}
	remove := targetOf(buttons[1].Props["onPress"])
	if remove.Action == nil || *remove.Action != removeAction || remove.Confirmation == nil ||
		remove.Confirmation.Title != "Remove TBSZ 2025 of Main?" {
		t.Errorf("Remove = %#v", remove)
	}
}

// linkItems are a tree's list items, at any depth, whose titles name a re-contract link.
func linkItems(nodes []sdk.Node) []map[string]any {
	var out []map[string]any
	for _, n := range nodes {
		if n.Type == "List" {
			for _, item := range itemsOf(n) {
				if strings.HasPrefix(wordsOf(item["title"]), "Re-contracted") {
					out = append(out, item)
				}
			}
		}
		out = append(out, linkItems(childrenOf(n))...)
	}
	return out
}

// TestPanelReContractLinkKeepsPage: a re-contract link keeps page as it came: a page's link opens the other TBSZ as
// a page, a panel's link opens it as a panel.
func TestPanelReContractLinkKeepsPage(t *testing.T) {
	for _, c := range []struct {
		name string
		page string
	}{
		{"as a page", "1"},
		{"as a panel", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			m, b := transferBooks(t)
			reContract(t, m, b, accSide, "2024", "acc-main/2019")
			params := map[string]string{"accountId": accSide, "collectionYear": "2024"}
			if c.page != "" {
				params["page"] = c.page
			}
			tree := reader{t}.view(panel(m, b, sdk.ViewRequest{Params: params}))
			links := linkItems(tree.Nodes)
			if len(links) != 1 {
				t.Fatalf("links = %d, want one:\n%s", len(links), strings.Join(shown(tree), "\n"))
			}
			tg, _ := links[0]["onPress"].(sdk.Target)
			if tg.View == nil || *tg.View != panelView || tg.Params[paramAccount] != accMain || tg.Params[paramYear] != "2019" {
				t.Errorf("the link = %#v", tg)
			}
			if got := tg.Params["page"]; got != c.page {
				t.Errorf("the link's page = %q, want %q", got, c.page)
			}
		})
	}
}
