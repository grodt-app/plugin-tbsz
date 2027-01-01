package main

import "testing"

// TestLockDates: the first day of the collection year, 1 January Y, and the law's last days of the collection year
// and of the two lock periods, 31 December Y, Y+3 and Y+5 (rule 2), not the day after each.
func TestLockDates(t *testing.T) {
	for year, want := range map[int]lockDates{
		2022: {"2022-01-01", "2022-12-31", "2025-12-31", "2027-12-31"},
		2010: {"2010-01-01", "2010-12-31", "2013-12-31", "2015-12-31"},
		2026: {"2026-01-01", "2026-12-31", "2029-12-31", "2031-12-31"},
	} {
		if got := datesOf(year); got != want {
			t.Errorf("%d: %+v, want %+v", year, got, want)
		}
	}
}

// TestStateOnAndAroundEachLastDay: a TBSZ runs in its collection year, its three-year period and its two-year period,
// each up to and including its last day; it ends on 31 December Y+5, or on 31 December Y+3 when not extended at year 3
// (rule 6). A day before the collection year counts as in it.
func TestStateOnAndAroundEachLastDay(t *testing.T) {
	type c struct {
		extended, day string
		want          state
	}
	running := func(p phase) state { return state{phase: p} }
	for _, c := range []c{
		{extendedWhole, "2021-06-30", running(inCollectionYear)},
		{extendedWhole, "2022-01-01", running(inCollectionYear)},
		{extendedWhole, "2022-12-30", running(inCollectionYear)},
		{extendedWhole, "2022-12-31", running(inCollectionYear)},
		{extendedWhole, "2023-01-01", running(inThreeYearPeriod)},
		{extendedWhole, "2025-12-30", running(inThreeYearPeriod)},
		{extendedWhole, "2025-12-31", running(inThreeYearPeriod)},
		{extendedWhole, "2026-01-01", running(inTwoYearPeriod)},
		{extendedWhole, "2026-11-23", running(inTwoYearPeriod)},
		{extendedWhole, "2027-12-30", running(inTwoYearPeriod)},
		{extendedWhole, "2027-12-31", state{phase: ended, on: "2027-12-31"}},
		{extendedWhole, "2028-01-01", state{phase: ended, on: "2027-12-31"}},
		{extendedWhole, "2040-05-05", state{phase: ended, on: "2027-12-31"}},
		{extendedPart, "2025-12-31", running(inThreeYearPeriod)},
		{extendedPart, "2026-01-01", running(inTwoYearPeriod)},
		{extendedPart, "2027-12-31", state{phase: ended, on: "2027-12-31"}},
		{extendedNo, "2022-12-31", running(inCollectionYear)},
		{extendedNo, "2025-12-30", running(inThreeYearPeriod)},
		{extendedNo, "2025-12-31", state{phase: endedAtYear3, on: "2025-12-31"}},
		{extendedNo, "2026-01-01", state{phase: endedAtYear3, on: "2025-12-31"}},
		{extendedNo, "2028-01-01", state{phase: endedAtYear3, on: "2025-12-31"}},
	} {
		if got := stateOn(2022, c.extended, c.day); got != c.want {
			t.Errorf("extended %s, on %s: %+v, want %+v", c.extended, c.day, got, c.want)
		}
	}
}

// TestDefaults: extension at year 3 starts as the owner's latest TBSZ at the same brokerage has it, else automatic;
// extended at year 3 starts as whole for automatic and no for a new contract; signed by 31 Dec 2024 starts as yes for
// a collection year up to 2024 (rule 1).
func TestDefaults(t *testing.T) {
	kincstar, erste := "brk-kincstar", "brk-erste"
	for name, c := range map[string]struct {
		year      int
		brokerage string
		others    []sibling
		want      settings
	}{
		"the first TBSZ":         {2022, erste, nil, settings{extensionAutomatic, extendedWhole, true}},
		"the first TBSZ of 2025": {2025, erste, nil, settings{extensionAutomatic, extendedWhole, false}},
		"the first TBSZ of 2024": {2024, erste, nil, settings{extensionAutomatic, extendedWhole, true}},
		"the first TBSZ of 2010": {2010, erste, nil, settings{extensionAutomatic, extendedWhole, true}},
		"one at the same brokerage, needing a new contract": {2026, kincstar,
			[]sibling{{kincstar, 2023, extensionNewContract}}, settings{extensionNewContract, extendedNo, false}},
		"only at another brokerage": {2026, erste,
			[]sibling{{kincstar, 2023, extensionNewContract}}, settings{extensionAutomatic, extendedWhole, false}},
		"the latest at the same brokerage, wherever it is listed": {2020, kincstar, []sibling{
			{kincstar, 2023, extensionAutomatic},
			{kincstar, 2018, extensionNewContract},
			{erste, 2025, extensionNewContract},
		}, settings{extensionAutomatic, extendedWhole, true}},
		"a later one changed to a new contract": {2020, kincstar, []sibling{
			{kincstar, 2018, extensionAutomatic},
			{kincstar, 2021, extensionNewContract},
			{erste, 2025, extensionAutomatic},
		}, settings{extensionNewContract, extendedNo, true}},
	} {
		if got := defaults(c.year, c.brokerage, c.others); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}

func TestExtendedStartsFromTheExtension(t *testing.T) {
	if got := extendedFor(extensionAutomatic); got != extendedWhole {
		t.Errorf("automatic: %s", got)
	}
	if got := extendedFor(extensionNewContract); got != extendedNo {
		t.Errorf("a new contract: %s", got)
	}
}
