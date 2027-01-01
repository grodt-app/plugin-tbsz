package main

import (
	"errors"
	"slices"

	"github.com/grodt-app/grodt/sdk"
	"github.com/shopspring/decimal"
)

// A TBSZ's standing on today (rules 6, 7 and 9): its state, figures and year-3 partial exit, and
// the re-contract between it and the owner's other TBSZs, from what one reading reads of the ledger. The rules
// themselves are pure functions (rules.go, estimate.go, recontract.go); this joins them to the reads.

// standing is a TBSZ on today: its account, its value at the end of today in forints (value, zero when it has no
// figures), its state (stateOf), its year-3 partial exit (exitOn), nil for none, and
// its figures: while it runs, the estimate on today (estimateOn); once it has ended or broken, those it keeps
// (fixedOn), both after its partial exit.
//
// from is the TBSZ it is a re-contract of, and into the one that is a re-contract of it, each nil for none (rule 9).
// A re-contract's locked sum is known only from the old TBSZ's last day, knownFrom while that is after today: until
// then it has no figures. inAccount says that it is in the old TBSZ's own account, whose money paid in during its
// collection year is in what it brought, and not added again. A re-contract whose old TBSZ broke, or ended at year 3,
// is not valid (link.notValid): it takes nothing from the old one, and is a TBSZ as any other.
type standing struct {
	account   sdk.AccountSummary
	value     decimal.Decimal
	state     state
	exit      *partialExit
	figures   estimate
	from      *link
	into      *link
	knownFrom string
	inAccount bool
}

// link is another TBSZ of the owner, as a panel names it and opens it: its mark, its account, and the day the
// re-contract between them is on, the old one's last day; and notValid, the old TBSZ's state when it broke, or ended at
// year 3, before that day, which makes the re-contract not valid (67/B. § (10) b)), nil when it is valid as far as the
// ledger tells today.
type link struct {
	mark     Mark
	account  sdk.AccountSummary
	day      string
	notValid *state
}

// standingOf is the TBSZ of the mark on today, from its account's rows paid in and withdrawn from the first day of its
// collection year to today, or to its end by its dates when that is earlier, and its account's value at the end of
// today, or of the day it ended or broke, and, when it had a year-3 partial exit by then (exitDayOf), of that exit's
// day; found is false when the owner has no such account.
//
// A re-contract (rule 9) takes what came from the old TBSZ P on P's last day as rows paid in on that day (carried). P,
// once another names it, is re-contracted on its last day rather than ended. When P broke, or ended at year 3, the
// re-contract is not valid, and takes nothing from P: its rows are its own, as any TBSZ's.
//
// Each TBSZ's standing is read once per reading, as a re-contract reads its old TBSZ's.
func (r *reading) standingOf(mk Mark) (s standing, found bool, err error) {
	if got, ok := r.standings[mk.key()]; ok {
		if got == nil {
			return standing{}, false, nil
		}
		return *got, true, nil
	}
	s, found, err = r.standingNow(mk)
	if err != nil {
		return standing{}, false, err
	}
	r.standings[mk.key()] = nil
	if found {
		r.standings[mk.key()] = &s
	}
	return s, found, nil
}

// standingNow is standingOf, read from the ledger.
func (r *reading) standingNow(mk Mark) (s standing, found bool, err error) {
	t := tbsz{year: mk.year(), extended: mk.ExtendedAtYear3, signedBy2024: mk.SignedBy2024}
	from, to := datesOf(t.year).collectionYearStart, r.today
	if st := mk.state(r.today); !st.running() {
		to = st.on // no withdrawal after its end can break it
	}
	var rows []moneyRow
	if from <= to {
		p, err := r.l.paidInAndWithdrawn(mk.AccountID, forints, from, to)
		if errors.Is(err, sdk.ErrNotFound) {
			return standing{}, false, nil
		}
		if err != nil {
			return standing{}, false, err
		}
		rows = moneyRowsOf(p.Rows)
	}
	var carriedLeftOut []string
	if old, ok := r.markNamed(mk.ReContractedFrom); ok {
		day := datesOf(old.year()).fiveYearEnd
		if s.from, err = r.linkTo(old, day); err != nil {
			return standing{}, false, err
		}
		void, err := r.voidOf(old)
		if err != nil {
			return standing{}, false, err
		}
		if s.from != nil {
			s.from.notValid = void
		}
		if void == nil { // valid as far as the ledger tells: it takes what came from the old TBSZ
			if rows, carriedLeftOut, found, err = r.carried(mk, old, rows); err != nil || !found {
				return standing{}, found, err
			}
			s.inAccount = old.AccountID == mk.AccountID
			if r.today < day {
				s.knownFrom = day
			}
		}
	}
	for _, m := range r.all {
		if reContractedFrom(m, mk) {
			if s.into, err = r.linkTo(m, datesOf(t.year).fiveYearEnd); err != nil {
				return standing{}, false, err
			}
		}
	}
	s.state = stateOf(t, r.today, rows)
	if s.into != nil {
		switch s.state.phase {
		case ended:
			s.state.phase = reContracted
		case broken, endedAtYear3:
			void := s.state
			s.into.notValid = &void
		}
	}
	if s.knownFrom != "" && s.state.running() {
		f, found, err := r.figures(mk.AccountID)
		s.account = f.Account
		return s, found, err
	}
	day := r.today
	if !s.state.running() {
		day = s.state.on
	}
	if exit, ok := exitDayOf(t, day, rows); ok {
		f, found, err := r.figuresOn(mk.AccountID, exit)
		if err != nil || !found {
			return standing{}, found, err
		}
		v := valueOf(f)
		x := exitOn(t, v.Value, append(slices.Clone(v.LeftOut), carriedLeftOut...), rows)
		s.exit = &x
	}
	f, found, err := r.figuresOn(mk.AccountID, day)
	if err != nil || !found {
		return standing{}, found, err
	}
	value := valueOf(f)
	s.value = value.Value
	s.account = f.Account
	leftOut := append(slices.Clone(value.LeftOut), carriedLeftOut...)
	if s.state.running() {
		s.figures = estimateOn(t, r.today, value.Value, leftOut, rows, s.exit)
	} else {
		s.figures = fixedOn(t, s.state, value.Value, leftOut, rows, s.exit)
	}
	return s, true, nil
}

// carried are the rows of the re-contract of the mark mk from the old TBSZ, given the account's rows from the first
// day of its collection year (rule 9): what came from the old one on its last day, as rows paid in on that day, the
// first listed, and the rest; and what that left out. In the old TBSZ's own account, what came is the account at the
// end of that day (carriedInAccount), known only from that day, in place of every row up to it, which are the old
// one's; in another account, the transfers in from the old one's account that day (carriedByTransfers). found is false
// when the owner has no such account.
func (r *reading) carried(mk, old Mark, rows []moneyRow) (out []moneyRow, leftOut []string, found bool, err error) {
	day := datesOf(old.year()).fiveYearEnd
	if old.AccountID != mk.AccountID {
		carried, rest, leftOut := carriedByTransfers(day, old.AccountID, rows)
		return append(carried, rest...), leftOut, true, nil
	}
	for _, f := range rows {
		if f.date > day {
			out = append(out, f)
		}
	}
	if r.today < day {
		return out, nil, true, nil
	}
	f, found, err := r.figuresOn(mk.AccountID, day)
	if err != nil || !found {
		return nil, nil, found, err
	}
	carried, leftOut := carriedInAccount(day, "TBSZ "+old.CollectionYear, cashOf(valueOf(f)), holdingsOf(valueOf(f)))
	return append(carried, out...), leftOut, true, nil
}

// voidOf is the state of the TBSZ of the mark old on today when it makes a re-contract from it not valid: broken, or
// ended at year 3 (67/B. § (10) b): only a TBSZ that reaches the last day of its five-year period can be
// re-contracted); nil when it does not, or when the owner has its account no longer, so that the plugin cannot tell.
func (r *reading) voidOf(old Mark) (*state, error) {
	s, found, err := r.standingOf(old)
	if err != nil || !found {
		return nil, err
	}
	if s.state.phase == broken || s.state.phase == endedAtYear3 {
		return &s.state, nil
	}
	return nil, nil
}

// markNamed is the mark of the owner under the key, when key is one.
func (r *reading) markNamed(key *string) (Mark, bool) {
	for _, m := range r.all {
		if key != nil && m.key() == *key {
			return m, true
		}
	}
	return Mark{}, false
}

// linkTo is the link to the TBSZ of the mark, the re-contract between them on day, with its account as the owner has
// it today; nil when the owner has that account no longer.
func (r *reading) linkTo(mk Mark, day string) (*link, error) {
	f, found, err := r.figures(mk.AccountID)
	if err != nil || !found {
		return nil, err
	}
	return &link{mark: mk, account: f.Account, day: day}, nil
}

// reContractRefusal says why the TBSZ under the key self, of the collection year year, cannot be marked re-contracted
// from the TBSZ under the key from, or "" when it can: reContractError, and then, as far as the ledger tells on today,
// that the old TBSZ is not broken (67/B. § (10) b): only one that reaches the last day of its five-year period). A
// break after today, or one back-dated later, the panels show (standingOf).
func (r *reading) reContractRefusal(self string, year int, from string) (string, error) {
	if why := reContractError(r.all, self, year, from); why != "" {
		return why, nil
	}
	old, _ := r.markNamed(&from)
	void, err := r.voidOf(old)
	if err != nil || void == nil {
		return "", err
	}
	return "TBSZ " + old.CollectionYear + " is broken: " + onlyFiveYears, nil
}
