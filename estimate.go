package main

import (
	"slices"

	"github.com/shopspring/decimal"
)

// The money rules of a TBSZ (rules 4, 5, 6 and 8): its locked sum, its lock yield and the tax on
// it, its break, and the figures it keeps once it has ended or broken.
// Pure functions of plain values, with no call of the core and no SDK type, so that their tests need none. Amounts
// are forints, exact decimals, never floats.

// rates are the two taxes' rates on a day: Szja and szocho, each a fraction (0.15 is 15 %).
type rates struct{ szja, szocho decimal.Decimal }

// pct is n percent, as a fraction.
func pct(n int64) decimal.Decimal { return decimal.New(n, -2) }

// ratesOn are the rates of a TBSZ of the collection year on day, by rule 8: up to 30 December Y+3, 15 % (16 % for a
// day before 2016) and 13 % szocho; from 31 December Y+3, 10 % and 8 %; on and after 31 December Y+5, nothing. A
// contract signed, or re-signed, by 31 December 2024 pays no szocho.
func ratesOn(year int, day string, signedBy2024 bool) rates {
	d := datesOf(year)
	var r rates
	switch {
	case day >= d.fiveYearEnd:
		return rates{decimal.Zero, decimal.Zero}
	case day >= d.threeYearEnd:
		r = rates{pct(10), pct(8)}
	case day < "2016-01-01":
		r = rates{pct(16), pct(13)}
	default:
		r = rates{pct(15), pct(13)}
	}
	if signedBy2024 {
		r.szocho = decimal.Zero
	}
	return r
}

// tax is the tax on a lock yield: Szja and szocho, each in whole forints.
type tax struct{ szja, szocho decimal.Decimal }

// total is the two taxes together.
func (t tax) total() decimal.Decimal { return t.szja.Add(t.szocho) }

// taxOf is the tax on the lock yield at the rates: the yield, or zero when it is negative, times each rate, each
// rounded to whole forints, half away from zero, on its own (rule 8).
func taxOf(yield decimal.Decimal, r rates) tax {
	base := decimal.Max(yield, decimal.Zero)
	return tax{base.Mul(r.szja).Round(0), base.Mul(r.szocho).Round(0)}
}

// tbsz is what the money rules read of a mark: its collection year, extended at year 3, and whether it was signed by
// 31 December 2024.
type tbsz struct {
	year         int
	extended     string
	signedBy2024 bool
}

// moneyRow is a row of the account that the core counts as paid in or withdrawn (rule 3), as it lists it: its id, date,
// transaction type, txType ("deposit", "transferIn", …), and direction; its own amount and currency; huf, the same in
// forints at the core's rate of its day, nil without that rate, and unconverted then saying so; other and otherID, the
// other account of a transfer in words and its id, "" for none; and units, what a transfer of units moved, nil for any
// other row.
//
// What a re-contract brought from the old TBSZ (rule 9, carriedInAccount and carriedByTransfers) is a money row too,
// paid in on the old TBSZ's last day, whose title says what it is in words.
type moneyRow struct {
	id, date, txType string
	paidIn           bool
	amount           decimal.Decimal
	currency         string
	huf              *decimal.Decimal
	unconverted      string
	other, otherID   string
	units            *movedUnits
	title            string
}

// milestone is the next day a running TBSZ's rates fall: its date, its rates, and the tax then on the day's lock
// yield. date is "" when there is none.
type milestone struct {
	date  string
	rates rates
	tax   tax
}

// estimate are a TBSZ's figures on a day, in forints, today's while it runs (estimateOn) or those of the day it ended
// or broke (fixedOn): its locked sum and the rows it came from, its lock yield, the rates and tax if broken that day,
// the next milestone (none once ended or broken), and what the figures left out, each a sentence of the core's such
// as "no price for XYZ Corp".
type estimate struct {
	lockedSum  decimal.Decimal
	lockedFrom []moneyRow
	yield      decimal.Decimal
	rates      rates
	tax        tax
	next       milestone
	leftOut    []string
}

// stateOf is the state on today of the TBSZ t, from the account's rows paid in and withdrawn as the core lists them
// (rule 6): broken on the first day, from the first day of its collection year, on which money is withdrawn, when that
// day is before its end by stateOn, which is a break only before it; else its state by stateOn. Rows dated after
// today, or before the collection year, break nothing.
//
// Money withdrawn on 31 December Y+3 from a TBSZ extended in part is the year-3 partial exit (rule 7, exitOn), not a
// break: it runs on, with a reduced locked sum. Extended whole, money withdrawn that
// day breaks it, at that day's rates, 10 % (+8 %); extended "no", that day is its end at year 3, and the money is in
// the yield it keeps.
func stateOf(t tbsz, today string, rows []moneyRow) state {
	d := datesOf(t.year)
	st := stateOn(t.year, t.extended, today)
	for _, r := range rows {
		// Once ended or broken, only a withdrawal before that day can break it earlier.
		if r.paidIn || r.date < d.collectionYearStart || r.date > today || !st.running() && r.date >= st.on {
			continue
		}
		if r.date == d.threeYearEnd && t.extended == extendedPart {
			continue
		}
		st = state{phase: broken, on: r.date}
	}
	return st
}

// fixedOn are the figures a TBSZ t that has ended or broken keeps, in state st (stateOf): its locked sum, lock yield
// and tax on the day it ended or broke, from the account's value at the end of that day and what that value left out,
// and its rows paid in and withdrawn, as estimateOn has them on that day, with its year-3 partial exit x before it,
// nil for none, at that day's rates (rules 6 and 8): those of the break, 10 % (+8 %) at an end at year 3, nothing at
// an end at five years. Rows dated after that day change nothing. It has no next milestone.
func fixedOn(t tbsz, st state, value decimal.Decimal, valueLeftOut []string, rows []moneyRow, x *partialExit) estimate {
	e := estimateOn(t, st.on, value, valueLeftOut, rows, x)
	e.next = milestone{}
	return e
}

// estimateOn is the estimate on day of the TBSZ t, from the account's value at the end of day in forints, as the core
// values it, cash included, and what that value left out; and the account's rows paid in and withdrawn, as the core
// lists them, from the collection year's first day to day at least. The locked sum is the money paid in dated in the
// collection year (rule 4), up to day; a row without a forint value is listed but not summed, and named in leftOut. The lock
// yield is the value, plus the money withdrawn dated day, minus the locked sum (rule 5). The tax is taxOf at the
// rates of day (rule 8).
//
// x is the TBSZ's year-3 partial exit (exitOn), nil for none. From its day on, the locked sum is the one it runs on
// with, (1 − s) × the locked sum, and the part taken is not added to the lock yield of its day: s × that day's yield is
// the exit's, and the rest, its value less the reduced locked sum, is the TBSZ's (rule 7). What the exit's value left
// out is in leftOut too.
func estimateOn(t tbsz, day string, value decimal.Decimal, valueLeftOut []string, rows []moneyRow, x *partialExit) estimate {
	d := datesOf(t.year)
	e := estimate{lockedSum: decimal.Zero, leftOut: slices.Clone(valueLeftOut)}
	withdrawn := decimal.Zero
	for _, r := range rows {
		if r.date > day {
			continue
		}
		locked := r.paidIn && r.date >= d.collectionYearStart && r.date <= d.collectionYearEnd
		taken := !r.paidIn && r.date == day && (x == nil || r.date != x.date)
		if locked {
			e.lockedFrom = append(e.lockedFrom, r)
		}
		if !locked && !taken {
			continue
		}
		if r.huf == nil {
			e.leftOut = addLeftOut(e.leftOut, r.unconverted)
			continue
		}
		if locked {
			e.lockedSum = e.lockedSum.Add(*r.huf)
		} else {
			withdrawn = withdrawn.Add(*r.huf)
		}
	}
	if x != nil && day >= x.date {
		e.lockedSum = x.lockedSum
		e.leftOut = addLeftOut(e.leftOut, x.leftOut...)
	}
	e.yield = value.Add(withdrawn).Sub(e.lockedSum)
	e.rates = ratesOn(t.year, day, t.signedBy2024)
	e.tax = taxOf(e.yield, e.rates)
	for _, next := range []string{d.threeYearEnd, d.fiveYearEnd} {
		if day < next {
			r := ratesOn(t.year, next, t.signedBy2024)
			e.next = milestone{next, r, taxOf(e.yield, r)}
			break
		}
	}
	return e
}

// addLeftOut is leftOut with each of more it does not hold already added, in order.
func addLeftOut(leftOut []string, more ...string) []string {
	for _, lo := range more {
		if !slices.Contains(leftOut, lo) {
			leftOut = append(leftOut, lo)
		}
	}
	return leftOut
}

// partialExit is a TBSZ's year-3 partial exit (rule 7), fixed on its day, 31 December Y+3: the part taken, the money
// withdrawn that day in forints; its share s of the account, the part taken ÷ (the account's value at the end of that
// day + the part taken); its yield, s × that day's lock yield; that day's rates, 10 % (+8 %), and the tax on its
// yield; the locked sum before it, and the one the TBSZ runs on with, (1 − s) × that; and what that day's figures
// left out.
//
// s is kept to 8 decimals, the most the core's strict reader takes for any decimal of a view, amounts included. An
// amount from it does not go through that rounded s: it is multiplied by the part taken first and divided by (value +
// the part taken) last, rounded once to 8 decimals, so that a share such as 1/3 gives whole forints exactly (1/3 of
// 900,000 Ft is 300,000 Ft, where 0.33333333 × 900,000 would be 299,999.997). The taxes are then rounded to whole
// forints by taxOf.
type partialExit struct {
	date      string
	taken     decimal.Decimal
	share     decimal.Decimal
	yield     decimal.Decimal
	rates     rates
	tax       tax
	before    decimal.Decimal // the locked sum before it
	lockedSum decimal.Decimal
	leftOut   []string
}

// shareDecimals are the decimals a partial exit's share, and every amount from it, keeps (partialExit).
const shareDecimals = 8

// exitDayOf is the day of the year-3 partial exit of the TBSZ t, by day, from the account's rows paid in and
// withdrawn: 31 December Y+3, when t is extended in part, day is that day or later, and money was withdrawn dated that
// day (rule 7). ok is false when it has none: extended in part with no money withdrawn that day, it runs on whole.
func exitDayOf(t tbsz, day string, rows []moneyRow) (exit string, ok bool) {
	d := datesOf(t.year)
	if t.extended != extendedPart || day < d.threeYearEnd {
		return "", false
	}
	for _, r := range rows {
		if !r.paidIn && r.date == d.threeYearEnd {
			return d.threeYearEnd, true
		}
	}
	return "", false
}

// exitOn is the year-3 partial exit of the TBSZ t (exitDayOf says whether it has one), from the account's value at the
// end of its day, 31 December Y+3, in forints, and what that value left out, and the account's rows paid in and
// withdrawn: that day's estimate (estimateOn), whose lock yield includes the part taken (rule 5), shared by s. A row
// taken without a forint value is not in the part taken, and is named in leftOut. When value + the part taken is not
// above it, as with nothing left in the account, s is 1: all of it was taken.
func exitOn(t tbsz, value decimal.Decimal, valueLeftOut []string, rows []moneyRow) partialExit {
	day := datesOf(t.year).threeYearEnd
	e := estimateOn(t, day, value, valueLeftOut, rows, nil)
	taken := decimal.Zero
	for _, r := range rows {
		if !r.paidIn && r.date == day && r.huf != nil {
			taken = taken.Add(*r.huf)
		}
	}
	// s = part ÷ whole, to 8 decimals (partialExit).
	part, whole := taken, value.Add(taken)
	if whole.Cmp(part) <= 0 {
		part, whole = decimal.NewFromInt(1), decimal.NewFromInt(1)
	}
	of := func(x decimal.Decimal) decimal.Decimal { return x.Mul(part).DivRound(whole, shareDecimals) }
	x := partialExit{date: day, taken: taken, share: of(decimal.NewFromInt(1)), yield: of(e.yield), rates: e.rates,
		before: e.lockedSum, lockedSum: e.lockedSum.Sub(of(e.lockedSum)), leftOut: e.leftOut}
	x.tax = taxOf(x.yield, x.rates)
	return x
}
