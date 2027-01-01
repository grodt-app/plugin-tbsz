package main

import (
	"fmt"
	"testing"

	"github.com/shopspring/decimal"
)

// ft is an amount of forints, or any decimal, from its text.
func ft(s string) decimal.Decimal { return decimal.RequireFromString(s) }

// taxString is a tax as "szja + szocho = total", for messages and comparisons.
func taxString(t tax) string {
	return t.szja.String() + " + " + t.szocho.String() + " = " + t.total().String()
}

// TestFinding7TheLastDays: a 2025 TBSZ signed after 2024 with a lock yield of 1,000,000 Ft is taxed 280,000 Ft on 30
// December 2028, 180,000 Ft on 31 December 2028, the three-year period's last day, and nothing on 31 December 2030, the
// five-year period's (rules 2 and 8). The old rule's dates were the day after each, so it showed 280,000 Ft
// on 31 December 2028.
func TestFinding7TheLastDays(t *testing.T) {
	for day, want := range map[string]string{
		"2025-06-01": "150000 + 130000 = 280000",
		"2028-12-30": "150000 + 130000 = 280000",
		"2028-12-31": "100000 + 80000 = 180000",
		"2029-01-01": "100000 + 80000 = 180000",
		"2030-12-30": "100000 + 80000 = 180000",
		"2030-12-31": "0 + 0 = 0",
	} {
		if got := taxString(taxOf(ft("1000000"), ratesOn(2025, day, false))); got != want {
			t.Errorf("on %s: %s, want %s", day, got, want)
		}
	}
}

// TestNoSzochoWhenSignedBy2024: a contract signed, or re-signed, by 31 December 2024 pays no szocho, in either period
// (rule 8).
func TestNoSzochoWhenSignedBy2024(t *testing.T) {
	for day, want := range map[string]string{
		"2024-06-01": "150000 + 0 = 150000",
		"2027-12-31": "100000 + 0 = 100000",
		"2029-12-31": "0 + 0 = 0",
	} {
		if got := taxString(taxOf(ft("1000000"), ratesOn(2024, day, true))); got != want {
			t.Errorf("on %s: %s, want %s", day, got, want)
		}
	}
}

// TestEachTaxIsRoundedOnItsOwn: each of the two taxes is rounded to whole forints, half away from zero, on its own
// (rule 8): a yield of 333,333 Ft gives 49,999.95 → 50,000 and 43,333.29 → 43,333, so 93,333 Ft.
func TestEachTaxIsRoundedOnItsOwn(t *testing.T) {
	for yield, want := range map[string]string{
		"333333": "50000 + 43333 = 93333",
		"12":     "2 + 2 = 4", // 1.8 and 1.56; rounded once, 3.36 would be 3
		"30":     "5 + 4 = 9", // 4.5 goes up, away from zero, and 3.9; rounded once, 8.4 would be 8
	} {
		if got := taxString(taxOf(ft(yield), ratesOn(2025, "2026-11-23", false))); got != want {
			t.Errorf("a yield of %s: %s, want %s", yield, got, want)
		}
	}
}

// Test16PercentBefore2016: a day before 2016 takes 16 % Szja instead of 15 % (rule 8 and the open cases); the
// two-year period's 10 % stays.
func Test16PercentBefore2016(t *testing.T) {
	for day, want := range map[string]string{
		"2013-06-01": "160000 + 0 = 160000",
		"2015-12-30": "160000 + 0 = 160000",
		"2015-12-31": "100000 + 0 = 100000",
		"2016-12-31": "100000 + 0 = 100000",
	} {
		if got := taxString(taxOf(ft("1000000"), ratesOn(2012, day, true))); got != want {
			t.Errorf("a 2012 TBSZ on %s: %s, want %s", day, got, want)
		}
	}
	if got, want := taxString(taxOf(ft("1000000"), ratesOn(2014, "2015-06-01", true))), "160000 + 0 = 160000"; got != want {
		t.Errorf("a 2014 TBSZ in 2015: %s, want %s", got, want)
	}
	if got, want := taxString(taxOf(ft("1000000"), ratesOn(2014, "2016-01-01", true))), "150000 + 0 = 150000"; got != want {
		t.Errorf("a 2014 TBSZ in 2016: %s, want %s", got, want)
	}
}

// TestANegativeYieldTaxesNothing: the tax base is the lock yield, or zero when it is negative (rule 5).
func TestANegativeYieldTaxesNothing(t *testing.T) {
	if got, want := taxString(taxOf(ft("-250000"), ratesOn(2025, "2026-11-23", false))), "0 + 0 = 0"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
}

// in is a row paid in, in forints, as the core lists it.
func in(id, date, txType, huf string) moneyRow {
	v := ft(huf)
	return moneyRow{id: id, date: date, txType: txType, paidIn: true, amount: v, currency: "HUF", huf: &v}
}

// out is a row withdrawn, in forints, as the core lists it.
func out(id, date, txType, huf string) moneyRow {
	f := in(id, date, txType, huf)
	f.paidIn = false
	return f
}

// ids are the ids of the rows.
func ids(rows []moneyRow) []string {
	var out []string
	for _, r := range rows {
		out = append(out, r.id)
	}
	return out
}

// estimateString is the figures of an estimate, for comparisons: the locked sum with the ids of its rows, the yield,
// the tax, and the next milestone's date, rates and tax.
func estimateString(e estimate) string {
	s := fmt.Sprintf("locked %s from %v; yield %s; tax %s", e.lockedSum, ids(e.lockedFrom), e.yield, taxString(e.tax))
	if e.next.date != "" {
		s += fmt.Sprintf("; on %s at %s + %s: %s", e.next.date, e.next.rates.szja, e.next.rates.szocho, taxString(e.next.tax))
	}
	return s
}

// TestFinding1CashIsInTheValue: deposit 1,000,000 Ft in 2021, buy, sell for 1,500,000 Ft in 2022 and keep the cash; on
// 2023-06-01 the account holds no units and 1,500,000 Ft of cash, which the core's value includes, so the lock yield
// is 500,000 Ft and the tax if broken 75,000 Ft (signed by 2024: no szocho). The old rule valued only the holdings: a
// yield of −1,000,000 Ft and no tax.
func TestFinding1CashIsInTheValue(t *testing.T) {
	rows := []moneyRow{in("dep", "2021-03-01", "deposit", "1000000")} // the buy and the sale move no money in or out
	e := estimateOn(tbsz{2021, extendedWhole, true}, "2023-06-01", ft("1500000"), nil, rows, nil)
	if got, want := estimateString(e), "locked 1000000 from [dep]; yield 500000; tax 75000 + 0 = 75000; "+
		"on 2024-12-31 at 0.1 + 0: 50000 + 0 = 50000"; got != want {
		t.Errorf("%s\nwant %s", got, want)
	}
}

// TestFinding2DepositsNotBuys: deposit 1,000,000 Ft in 2021, buy A for all of it, sell A for 1,100,000 Ft, buy B for
// 1,100,000 Ft, B worth 1,500,000 Ft on 2023-06-01. The buys are paid from the account's cash, so the core lists only
// the deposit as paid in: the locked sum is 1,000,000 Ft and the tax 75,000 Ft. The old rule summed the collection
// year's buys, 2,100,000 Ft, so the yield was negative and the tax 0.
func TestFinding2DepositsNotBuys(t *testing.T) {
	rows := []moneyRow{in("dep", "2021-02-01", "deposit", "1000000")}
	e := estimateOn(tbsz{2021, extendedWhole, true}, "2023-06-01", ft("1500000"), nil, rows, nil)
	if got, want := e.lockedSum.String()+" "+taxString(e.tax), "1000000 75000 + 0 = 75000"; got != want {
		t.Errorf("%s, want %s", got, want)
	}
	// A buy paid from outside is money paid in, as the core counts it, and so are transfers in from another account.
	rows = append(rows, in("ext", "2021-05-01", "buy", "200000"), in("tin", "2021-12-31", "transferIn", "300000"))
	e = estimateOn(tbsz{2021, extendedWhole, true}, "2023-06-01", ft("1500000"), nil, rows, nil)
	if got, want := estimateString(e), "locked 1500000 from [dep ext tin]; yield 0; tax 0 + 0 = 0; "+
		"on 2024-12-31 at 0.1 + 0: 0 + 0 = 0"; got != want {
		t.Errorf("%s\nwant %s", got, want)
	}
}

// TestLockedSumIsTheCollectionYearsMoneyPaidIn: the locked sum is the money paid in dated in the collection year
// (rule 4); a deposit after it is in the value but not in the locked sum (rule 11), and money withdrawn is not taken
// off it. Money withdrawn on the day is added to the lock yield (rule 5); withdrawn on another day, it is not.
func TestLockedSumIsTheCollectionYearsMoneyPaidIn(t *testing.T) {
	rows := []moneyRow{
		in("jan", "2025-01-01", "deposit", "600000"),
		in("dec", "2025-12-31", "deposit", "400000"),
		in("late", "2026-01-01", "deposit", "300000"),
		out("before", "2026-11-22", "sell", "50000"),
		out("today", "2026-11-23", "withdrawal", "200000"),
		in("today-in", "2026-11-23", "deposit", "10000"),
	}
	e := estimateOn(tbsz{2025, extendedWhole, false}, "2026-11-23", ft("1100000"), nil, rows, nil)
	if got, want := estimateString(e), "locked 1000000 from [jan dec]; yield 300000; tax 45000 + 39000 = 84000; "+
		"on 2028-12-31 at 0.1 + 0.08: 30000 + 24000 = 54000"; got != want {
		t.Errorf("%s\nwant %s", got, want)
	}
}

// TestNextMilestone: the next day the rates fall, with the tax then on today's yield: the three-year period's last
// day, then the five-year period's, at nothing; a TBSZ not extended at year 3 ends on the first, at 10 % (+8 %).
func TestNextMilestone(t *testing.T) {
	rows := []moneyRow{in("dep", "2025-03-01", "deposit", "1000000")}
	for _, c := range []struct {
		extended, day, want string
	}{
		{extendedWhole, "2025-06-01", "2028-12-31 at 0.1 + 0.08: 100000 + 80000 = 180000"},
		{extendedWhole, "2028-12-30", "2028-12-31 at 0.1 + 0.08: 100000 + 80000 = 180000"},
		{extendedNo, "2028-12-30", "2028-12-31 at 0.1 + 0.08: 100000 + 80000 = 180000"},
		{extendedPart, "2028-12-31", "2030-12-31 at 0 + 0: 0 + 0 = 0"},
		{extendedWhole, "2030-12-30", "2030-12-31 at 0 + 0: 0 + 0 = 0"},
	} {
		e := estimateOn(tbsz{2025, c.extended, false}, c.day, ft("2000000"), nil, rows, nil)
		if got := fmt.Sprintf("%s at %s + %s: %s", e.next.date, e.next.rates.szja, e.next.rates.szocho,
			taxString(e.next.tax)); got != c.want {
			t.Errorf("extended %s, on %s: %s, want %s", c.extended, c.day, got, c.want)
		}
	}
}

// TestFinding8TheCoresRates: a row in another currency counts at its forint value at the core's rate of its day,
// whatever it would be at the MNB's (rule 10); a row the core has no rate for is left out of the locked sum, and the
// estimate says what it left out, as it does what the account's value left out.
func TestFinding8TheCoresRates(t *testing.T) {
	eur := in("eur", "2025-04-01", "deposit", "1000000") // at the core's 400 Ft to the euro
	eur.amount, eur.currency = ft("2500"), "EUR"
	usd := moneyRow{id: "usd", date: "2025-05-01", txType: "deposit", paidIn: true, amount: ft("100"), currency: "USD",
		unconverted: "no USD/HUF rate on 2025-05-01"}
	e := estimateOn(tbsz{2025, extendedWhole, false}, "2026-11-23", ft("1200000"), []string{"no price for XYZ Corp"},
		[]moneyRow{eur, usd}, nil)
	if got, want := estimateString(e), "locked 1000000 from [eur usd]; yield 200000; tax 30000 + 26000 = 56000; "+
		"on 2028-12-31 at 0.1 + 0.08: 20000 + 16000 = 36000"; got != want {
		t.Errorf("%s\nwant %s", got, want)
	}
	if got, want := fmt.Sprint(e.leftOut), "[no price for XYZ Corp no USD/HUF rate on 2025-05-01]"; got != want {
		t.Errorf("left out %s, want %s", got, want)
	}
}

// fixedString is the state of a TBSZ that has ended or broken and its fixed figures, for comparisons: the state, the
// locked sum with the ids of its rows, the yield, and the tax with its rates; and its next milestone, which it should
// not have.
func fixedString(st state, e estimate) string {
	if e.next.date != "" {
		return "a next milestone on " + e.next.date
	}
	return fmt.Sprintf("%s on %s; locked %s from %v; yield %s; at %s + %s: %s", phaseWords[st.phase], st.on,
		e.lockedSum, ids(e.lockedFrom), e.yield, e.rates.szja, e.rates.szocho, taxString(e.tax))
}

// TestFinding12AWithdrawalInYear2Breaks: a TBSZ 2025 signed after 2024 with 1,000,000 Ft locked; 100,000 Ft withdrawn
// on 2027-04-10, in year 2, breaks it on that day (rule 6), at 15 % (+13 %): its value at the end of that day,
// 1,200,000 Ft, plus the 100,000 Ft withdrawn, less the locked sum, is a yield of 300,000 Ft, taxed 45,000 + 39,000 Ft.
// The old rule had no break, and kept an estimate on today's value.
func TestFinding12AWithdrawalInYear2Breaks(t *testing.T) {
	tb := tbsz{2025, extendedWhole, false}
	rows := []moneyRow{in("dep", "2025-02-01", "deposit", "1000000"), out("wd", "2027-04-10", "withdrawal", "100000")}
	st := stateOf(tb, "2028-06-01", rows)
	if got, want := fixedString(st, fixedOn(tb, st, ft("1200000"), nil, rows, nil)), "Broken on 2027-04-10; locked 1000000 "+
		"from [dep]; yield 300000; at 0.15 + 0.13: 45000 + 39000 = 84000"; got != want {
		t.Errorf("%s\nwant %s", got, want)
	}
}

// TestFinding4AnEndOrABreakKeepsTheFiguresOfItsDay: a TBSZ 2019 signed by 2024 and not re-contracted is ended on 31
// December 2024, its yield fixed that day at 0 % (rule 6): 9,000,000 Ft then, less the 5,000,000 Ft locked. Rows
// dated after it, a withdrawal and a deposit, change nothing, and so would any later value. A TBSZ broken by a
// withdrawal keeps the figures of its break day: a later withdrawal, deposit or rise changes nothing. The old rule had
// no end and no break: it kept an estimate on today's value for ever.
func TestFinding4AnEndOrABreakKeepsTheFiguresOfItsDay(t *testing.T) {
	old := tbsz{2019, extendedWhole, true}
	rows := []moneyRow{in("dep", "2019-02-01", "deposit", "5000000")}
	later := append(rows, out("wd", "2025-03-01", "withdrawal", "2000000"), in("late", "2025-04-01", "deposit", "300000"))
	for _, rows := range [][]moneyRow{rows, later} {
		st := stateOf(old, "2026-11-23", rows)
		if got, want := fixedString(st, fixedOn(old, st, ft("9000000"), nil, rows, nil)), "Ended on 2024-12-31; locked "+
			"5000000 from [dep]; yield 4000000; at 0 + 0: 0 + 0 = 0"; got != want {
			t.Errorf("%s\nwant %s", got, want)
		}
	}

	tb := tbsz{2025, extendedWhole, false}
	rows = []moneyRow{in("dep", "2025-02-03", "deposit", "1000000"), out("wd", "2026-03-12", "withdrawal", "200000")}
	later = append(rows, in("again", "2026-05-01", "deposit", "800000"), out("wd2", "2026-06-01", "withdrawal", "50000"))
	for _, rows := range [][]moneyRow{rows, later} {
		st := stateOf(tb, "2026-11-23", rows)
		if got, want := fixedString(st, fixedOn(tb, st, ft("1300000"), nil, rows, nil)), "Broken on 2026-03-12; locked "+
			"1000000 from [dep]; yield 500000; at 0.15 + 0.13: 75000 + 65000 = 140000"; got != want {
			t.Errorf("%s\nwant %s", got, want)
		}
	}
}

// TestFinding11NotExtendedEndsAtYear3: a TBSZ 2025 whose provider needs a new contract, not extended at year 3, ends
// on 31 December 2028 at 10 % (+8 %) (rule 6). Money withdrawn that day is part of the end, not a break, and in the
// yield it keeps: 1,700,000 + 300,000 − 1,000,000 Ft. The old rule assumed every TBSZ was extended, and kept running.
func TestFinding11NotExtendedEndsAtYear3(t *testing.T) {
	tb := tbsz{2025, extendedNo, false}
	rows := []moneyRow{in("dep", "2025-02-03", "deposit", "1000000"), out("wd", "2028-12-31", "withdrawal", "300000"),
		out("after", "2029-02-01", "withdrawal", "100000")}
	st := stateOf(tb, "2029-06-01", rows)
	if got, want := fixedString(st, fixedOn(tb, st, ft("1700000"), nil, rows, nil)), "Ended at year 3 on 2028-12-31; "+
		"locked 1000000 from [dep]; yield 1000000; at 0.1 + 0.08: 100000 + 80000 = 180000"; got != want {
		t.Errorf("%s\nwant %s", got, want)
	}
}

// TestAWithdrawalInTheCollectionYearBreaks: money withdrawn in the collection year breaks a TBSZ at 15 % (+13 %)
// where the law is open; a deposit after the break is not in its locked sum, and a withdrawal before the
// collection year breaks nothing.
func TestAWithdrawalInTheCollectionYearBreaks(t *testing.T) {
	tb := tbsz{2025, extendedWhole, false}
	rows := []moneyRow{
		out("before", "2024-12-15", "withdrawal", "10000"),
		in("dep", "2025-02-01", "deposit", "1000000"),
		out("wd", "2025-06-01", "withdrawal", "50000"),
		in("after", "2025-09-01", "deposit", "500000"),
	}
	st := stateOf(tb, "2025-11-01", rows)
	if got, want := fixedString(st, fixedOn(tb, st, ft("1100000"), nil, rows, nil)), "Broken on 2025-06-01; locked 1000000 "+
		"from [dep]; yield 150000; at 0.15 + 0.13: 22500 + 19500 = 42000"; got != want {
		t.Errorf("%s\nwant %s", got, want)
	}
}

// TestTheBreakDayYieldIncludesThatDaysWithdrawals: the lock yield of the break day is the account's value at the end of
// that day plus all the money withdrawn dated that day, less the locked sum (rule 5): 500,000 +
// 300,000 + 400,000 − 1,000,000 Ft. Money withdrawn on another day is not added.
func TestTheBreakDayYieldIncludesThatDaysWithdrawals(t *testing.T) {
	tb := tbsz{2024, extendedWhole, true}
	rows := []moneyRow{
		in("dep", "2024-02-01", "deposit", "1000000"),
		out("cash", "2026-05-04", "withdrawal", "300000"),
		out("units", "2026-05-04", "transferOut", "400000"),
		out("next", "2026-05-05", "withdrawal", "100000"),
	}
	st := stateOf(tb, "2026-11-23", rows)
	if got, want := fixedString(st, fixedOn(tb, st, ft("500000"), nil, rows, nil)), "Broken on 2026-05-04; locked 1000000 "+
		"from [dep]; yield 200000; at 0.15 + 0: 30000 + 0 = 30000"; got != want {
		t.Errorf("%s\nwant %s", got, want)
	}
}

// TestAWithdrawalOnTheLastDayOfYear3: extended whole, money withdrawn on 31 December Y+3 breaks the TBSZ at that day's
// rates, 10 % (+8 %). Extended in part, it is the year-3 partial exit (rule 7), and the TBSZ runs
// on (TestFinding12TheYear3PartialExit).
func TestAWithdrawalOnTheLastDayOfYear3(t *testing.T) {
	rows := []moneyRow{in("dep", "2025-02-03", "deposit", "1000000"), out("wd", "2028-12-31", "withdrawal", "500000")}
	tb := tbsz{2025, extendedWhole, false}
	st := stateOf(tb, "2029-06-01", rows)
	if got, want := fixedString(st, fixedOn(tb, st, ft("1500000"), nil, rows, nil)), "Broken on 2028-12-31; locked 1000000 "+
		"from [dep]; yield 1000000; at 0.1 + 0.08: 100000 + 80000 = 180000"; got != want {
		t.Errorf("whole: %s\nwant %s", got, want)
	}
	if got := stateOf(tbsz{2025, extendedPart, false}, "2029-06-01", rows); !got.running() {
		t.Errorf("in part: %+v, want it running", got)
	}
}

// TestStateOfReadsTheBreak: a TBSZ breaks on the first day money is withdrawn, from the first day of its collection
// year, before its end (rule 6); a withdrawal on its last day, or dated after today, is not a break.
func TestStateOfReadsTheBreak(t *testing.T) {
	dep := in("dep", "2022-02-01", "deposit", "1000000")
	for _, c := range []struct {
		extended, today string
		rows            []moneyRow
		want            state
	}{
		{extendedWhole, "2026-11-23", []moneyRow{dep}, state{phase: inTwoYearPeriod}},
		{extendedWhole, "2026-11-23", []moneyRow{dep, out("a", "2026-03-01", "sell", "1"), out("b", "2023-03-01", "income", "1")},
			state{phase: broken, on: "2023-03-01"}},
		{extendedWhole, "2026-11-23", []moneyRow{dep, out("future", "2026-11-24", "withdrawal", "1")}, state{phase: inTwoYearPeriod}},
		{extendedWhole, "2028-01-01", []moneyRow{dep, out("last", "2027-12-31", "withdrawal", "1")},
			state{phase: ended, on: "2027-12-31"}},
		{extendedWhole, "2028-01-01", []moneyRow{dep, out("eve", "2027-12-30", "withdrawal", "1")},
			state{phase: broken, on: "2027-12-30"}},
		{extendedNo, "2026-11-23", []moneyRow{dep, out("later", "2026-03-01", "withdrawal", "1")},
			state{phase: endedAtYear3, on: "2025-12-31"}},
		{extendedNo, "2026-11-23", []moneyRow{dep, out("year2", "2024-03-01", "withdrawal", "1")},
			state{phase: broken, on: "2024-03-01"}},
		{extendedPart, "2026-11-23", []moneyRow{dep, out("exit", "2025-12-31", "withdrawal", "1")}, state{phase: inTwoYearPeriod}},
	} {
		if got := stateOf(tbsz{2022, c.extended, true}, c.today, c.rows); got != c.want {
			t.Errorf("extended %s, on %s, rows %v: %+v, want %+v", c.extended, c.today, ids(c.rows), got, c.want)
		}
	}
}

// exitString is a year-3 partial exit, for comparisons: its day, the part taken, its share, its yield, its rates and
// tax, and the locked sum the TBSZ runs on with.
func exitString(x partialExit) string {
	return fmt.Sprintf("on %s took %s, share %s, yield %s, at %s + %s: %s; runs on with %s", x.date, x.taken,
		x.share, x.yield, x.rates.szja, x.rates.szocho, taxString(x.tax), x.lockedSum)
}

// exitRows are the rows of finding 12's TBSZ 2021 extended in part: 900,000 Ft paid in during 2021, and 600,000 Ft
// taken on 31 December 2024, the last day of year 3.
func exitRows() []moneyRow {
	return []moneyRow{in("dep", "2021-02-03", "deposit", "900000"), out("exit", "2024-12-31", "withdrawal", "600000")}
}

// TestFinding12TheYear3PartialExit: a TBSZ 2021 extended in part, 900,000 Ft locked, worth 1,200,000 Ft at the end of
// 31 December 2024 after 600,000 Ft was taken that day (rule 7). The part taken's share is 600,000 ÷ (1,200,000 +
// 600,000) = 1/3. That day's lock yield is 1,200,000 + 600,000 − 900,000 = 900,000 Ft, so the part taken's is 300,000
// Ft, taxed at 10 % (+8 %): 30,000 + 24,000 = 54,000 Ft signed after 2024, 30,000 + 0 signed by 2024. The TBSZ runs on
// with a locked sum of (1 − 1/3) × 900,000 = 600,000 Ft. Through the share kept to 8 decimals, 0.33333333, they would
// be 299,999.997 and 600,000.003 Ft: the amounts multiply by the part taken first and divide last, so they are exact.
// The old rule had no partial exit: the withdrawal changed nothing, and the whole 900,000 Ft stayed locked.
func TestFinding12TheYear3PartialExit(t *testing.T) {
	for signed, want := range map[bool]string{
		false: "on 2024-12-31 took 600000, share 0.33333333, yield 300000, at 0.1 + 0.08: " +
			"30000 + 24000 = 54000; runs on with 600000",
		true: "on 2024-12-31 took 600000, share 0.33333333, yield 300000, at 0.1 + 0: " +
			"30000 + 0 = 30000; runs on with 600000",
	} {
		tb := tbsz{2021, extendedPart, signed}
		day, ok := exitDayOf(tb, "2025-06-01", exitRows())
		if !ok || day != "2024-12-31" {
			t.Fatalf("signed by 2024 %v: exit day %q %v, want 2024-12-31", signed, day, ok)
		}
		if got := exitString(exitOn(tb, ft("1200000"), nil, exitRows())); got != want {
			t.Errorf("signed by 2024 %v: %s\nwant %s", signed, got, want)
		}
	}
}

// TestAfterThePartialExitTheTBSZRunsOnReduced: after finding 12's partial exit the TBSZ runs on with 600,000 Ft
// locked. On the exit day itself, worth 1,200,000 Ft, its lock yield is 600,000 Ft: the part taken is in the exit,
// not added again. On 1 June 2025, worth 1,500,000 Ft, it is 900,000 Ft, taxed at 10 % (+8 %) if broken, and nothing
// on 31 December 2026.
func TestAfterThePartialExitTheTBSZRunsOnReduced(t *testing.T) {
	tb := tbsz{2021, extendedPart, false}
	x := exitOn(tb, ft("1200000"), nil, exitRows())
	for _, c := range []struct{ day, value, want string }{
		{"2024-12-31", "1200000", "locked 600000 from [dep]; yield 600000; tax 60000 + 48000 = 108000; " +
			"on 2026-12-31 at 0 + 0: 0 + 0 = 0"},
		{"2025-06-01", "1500000", "locked 600000 from [dep]; yield 900000; tax 90000 + 72000 = 162000; " +
			"on 2026-12-31 at 0 + 0: 0 + 0 = 0"},
	} {
		if st := stateOf(tb, c.day, exitRows()); !st.running() {
			t.Errorf("on %s: %+v, want it running", c.day, st)
		}
		if got := estimateString(estimateOn(tb, c.day, ft(c.value), nil, exitRows(), &x)); got != c.want {
			t.Errorf("on %s: %s\nwant %s", c.day, got, c.want)
		}
	}
}

// TestALaterBreakIsTaxedOnTheReducedLockedSum: after finding 12's partial exit, money withdrawn in year 4 or year 5
// breaks the TBSZ at 10 % (+8 %), on a yield over the 600,000 Ft it runs on with: in year 4, 1,300,000 + 100,000 −
// 600,000 = 800,000 Ft; in year 5, 1,250,000 + 50,000 − 600,000 = 700,000 Ft. Its end on 31 December 2026 is at 0, on
// 1,600,000 − 600,000 = 1,000,000 Ft.
func TestALaterBreakIsTaxedOnTheReducedLockedSum(t *testing.T) {
	tb := tbsz{2021, extendedPart, false}
	x := exitOn(tb, ft("1200000"), nil, exitRows())
	for _, c := range []struct {
		later       []moneyRow
		today, want string
		value       string
	}{
		{[]moneyRow{out("y4", "2025-09-01", "withdrawal", "100000")}, "2026-11-23", "Broken on 2025-09-01; locked 600000 " +
			"from [dep]; yield 800000; at 0.1 + 0.08: 80000 + 64000 = 144000", "1300000"},
		{[]moneyRow{out("y5", "2026-03-01", "withdrawal", "50000")}, "2026-11-23", "Broken on 2026-03-01; locked 600000 " +
			"from [dep]; yield 700000; at 0.1 + 0.08: 70000 + 56000 = 126000", "1250000"},
		{nil, "2027-02-01", "Ended on 2026-12-31; locked 600000 from [dep]; yield 1000000; at 0 + 0: 0 + 0 = 0", "1600000"},
	} {
		rows := append(exitRows(), c.later...)
		st := stateOf(tb, c.today, rows)
		if got := fixedString(st, fixedOn(tb, st, ft(c.value), nil, rows, &x)); got != c.want {
			t.Errorf("%s\nwant %s", got, c.want)
		}
	}
}

// TestExtendedInPartWithNoWithdrawalThatDayRunsOnWhole: a TBSZ extended in part with no money withdrawn on 31 December
// Y+3 has no partial exit, and runs on with its whole locked sum; money withdrawn on another day is a break, not an
// exit. Extended whole or not at all, a withdrawal on that day is no partial exit either (rules 6 and 7).
func TestExtendedInPartWithNoWithdrawalThatDayRunsOnWhole(t *testing.T) {
	dep := in("dep", "2021-02-03", "deposit", "900000")
	for _, c := range []struct {
		extended, today string
		rows            []moneyRow
	}{
		{extendedPart, "2025-06-01", []moneyRow{dep}},
		{extendedPart, "2025-06-01", []moneyRow{dep, in("in", "2024-12-31", "deposit", "100000")}},
		{extendedPart, "2025-06-01", []moneyRow{dep, out("eve", "2024-12-30", "withdrawal", "100000")}},
		{extendedPart, "2024-12-30", exitRows()}, // not yet
		{extendedWhole, "2025-06-01", exitRows()},
		{extendedNo, "2025-06-01", exitRows()},
	} {
		if day, ok := exitDayOf(tbsz{2021, c.extended, true}, c.today, c.rows); ok {
			t.Errorf("extended %s on %s, rows %v: a partial exit on %s", c.extended, c.today, ids(c.rows), day)
		}
	}
	e := estimateOn(tbsz{2021, extendedPart, true}, "2025-06-01", ft("1500000"), nil, []moneyRow{dep}, nil)
	if got, want := estimateString(e), "locked 900000 from [dep]; yield 600000; tax 60000 + 0 = 60000; "+
		"on 2026-12-31 at 0 + 0: 0 + 0 = 0"; got != want {
		t.Errorf("%s\nwant %s", got, want)
	}
}

// TestAShareThatDoesNotEnd: with 200,000 Ft taken from 1,400,000 Ft, the share is 1/7, which has no end: it is kept,
// and so are the amounts from it, to 8 decimals, the most the core reads. That day's lock yield is 1,200,000 + 200,000
// − 900,000 = 500,000 Ft, so the part taken's is 71,428.57142857 Ft, taxed 7,143 + 5,714 Ft; the TBSZ runs on with
// 900,000 − 128,571.42857143 Ft locked.
func TestAShareThatDoesNotEnd(t *testing.T) {
	tb := tbsz{2021, extendedPart, false}
	rows := []moneyRow{in("dep", "2021-02-03", "deposit", "900000"), out("exit", "2024-12-31", "withdrawal", "200000")}
	x := exitOn(tb, ft("1200000"), nil, rows)
	if got, want := exitString(x), "on 2024-12-31 took 200000, share 0.14285714, yield 71428.57142857, at 0.1 + 0.08: "+
		"7143 + 5714 = 12857; runs on with 771428.57142857"; got != want {
		t.Errorf("%s\nwant %s", got, want)
	}
}

// TestNothingLeftAfterThePartialExit: with nothing left in the account after the part taken, its share is all of it:
// the whole yield is the exit's, and the TBSZ runs on with nothing locked.
func TestNothingLeftAfterThePartialExit(t *testing.T) {
	tb := tbsz{2021, extendedPart, true}
	if got, want := exitString(exitOn(tb, ft("0"), nil, exitRows())), "on 2024-12-31 took 600000, share 1, yield "+
		"-300000, at 0.1 + 0: 0 + 0 = 0; runs on with 0"; got != want {
		t.Errorf("%s\nwant %s", got, want)
	}
}
