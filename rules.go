package main

import "fmt"

// The rules of a TBSZ that need no ledger: its dates, its state on a day, and how its settings
// start. Pure functions of their arguments, with no call of the core, so that their tests need none. Days are
// YYYY-MM-DD, which compare as text in date order.

// lockDates are the first day of a TBSZ's collection year, 1 January Y, and the law's last days of its collection
// year, its three-year period and its five-year period (rule 2): 31 December Y, Y+3 and Y+5. The plugin shows these,
// not the day after each.
type lockDates struct {
	collectionYearStart string
	collectionYearEnd   string
	threeYearEnd        string
	fiveYearEnd         string
}

// datesOf are the lock dates of a TBSZ of the collection year.
func datesOf(year int) lockDates {
	end := func(y int) string { return fmt.Sprintf("%04d-12-31", y) }
	return lockDates{fmt.Sprintf("%04d-01-01", year), end(year), end(year + 3), end(year + 5)}
}

// lastDay is the last day of a TBSZ's lock periods, extended at year 3 as extended (rule 6): 31 December Y+3 when not
// extended, else 31 December Y+5.
func (d lockDates) lastDay(extended string) string {
	if extended == extendedNo {
		return d.threeYearEnd
	}
	return d.fiveYearEnd
}

// The settings of a TBSZ (rule 1), as the marks keep them.
const (
	// Extension at year 3: the provider extends a TBSZ by itself, or needs a new contract.
	extensionAutomatic   = "automatic"
	extensionNewContract = "new-contract"
	// Extended at year 3: whole, in part (the year-3 partial exit, rule 7), or not at all.
	extendedWhole = "whole"
	extendedPart  = "part"
	extendedNo    = "no"
)

// phase is where a TBSZ is on a day (rule 6): by its dates and settings alone (stateOn), or broken, which needs the
// ledger (stateOf). A re-contract needs the other marks, and comes with them (standingOf).
type phase int

const (
	inCollectionYear  phase = iota // up to 31 December Y
	inThreeYearPeriod              // 1 January Y+1 to 31 December Y+3
	inTwoYearPeriod                // 1 January Y+4 to 30 December Y+5
	endedAtYear3                   // on and after 31 December Y+3, when not extended at year 3
	ended                          // on and after 31 December Y+5
	broken                         // on and after the day of its break (stateOf)
	reContracted                   // on and after 31 December Y+5, once another TBSZ names it (rule 9)
)

// state is a TBSZ's state on a day: its phase and, once it has ended or broken, on, the day it ended or broke, whose
// figures it keeps.
type state struct {
	phase phase
	on    string
}

// running says whether the TBSZ still runs.
func (s state) running() bool { return s.on == "" }

// stateOn is the state on day of a TBSZ of the collection year, extended at year 3 as extended. Each period holds its
// own last day, the law's, except the TBSZ's last: it ends on that day, at the rate of its end (rules 6 and 8), on 31
// December Y+3 when extended is extendedNo, else on 31 December Y+5.
func stateOn(year int, extended, day string) state {
	d := datesOf(year)
	switch {
	case extended == extendedNo && day >= d.lastDay(extended):
		return state{phase: endedAtYear3, on: d.lastDay(extended)}
	case day >= d.fiveYearEnd:
		return state{phase: ended, on: d.fiveYearEnd}
	case day <= d.collectionYearEnd:
		return state{phase: inCollectionYear}
	case day <= d.threeYearEnd:
		return state{phase: inThreeYearPeriod}
	}
	return state{phase: inTwoYearPeriod}
}

// settings are the three settings of a TBSZ that start by rule 1 (re-contracted from starts as none).
type settings struct {
	extension    string // extensionAutomatic or extensionNewContract
	extended     string // extendedWhole, extendedPart or extendedNo
	signedBy2024 bool   // signed, or re-signed, by 31 December 2024: no szocho (rule 8)
}

// sibling is another TBSZ of the owner, as the defaults read it: its account's brokerage, its collection year and its
// extension at year 3.
type sibling struct {
	brokerage string
	year      int
	extension string
}

// lastYearSignedBy2024 is the last collection year whose contract was signed by 31 December 2024.
const lastYearSignedBy2024 = 2024

// defaults are the settings a new TBSZ of the collection year, in an account at the brokerage, starts with, beside
// the owner's other TBSZs (rule 1): the extension of the latest of them at the same brokerage, by collection year (the
// first listed of the latest), else automatic; extended as that extension starts it; and signed by 31 December 2024
// for a collection year up to 2024.
func defaults(year int, brokerage string, others []sibling) settings {
	ext, latest := extensionAutomatic, 0
	for _, o := range others {
		if o.brokerage == brokerage && o.year > latest {
			ext, latest = o.extension, o.year
		}
	}
	return settings{extension: ext, extended: extendedFor(ext), signedBy2024: year <= lastYearSignedBy2024}
}

// extendedFor is how extended at year 3 starts for the extension: whole when automatic, no when it needs a new
// contract.
func extendedFor(extension string) string {
	if extension == extensionNewContract {
		return extendedNo
	}
	return extendedWhole
}
