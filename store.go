package main

import (
	"errors"
	"fmt"
	"log"
	"strconv"

	"github.com/grodt-app/grodt/sdk"
)

// The plugin keeps only its marks: one document per TBSZ, in the owner
// collection tbsz (manifest.json). Its locked sum, yield and state are computed from the ledger on each request.

// forints is the currency the plugin reads every figure in, and writes every amount in: the law's (rule 4).
const forints = "HUF"

// colMarks is the owner collection of the marks, as the manifest declares it.
const colMarks = "tbsz"

// markVersion is the version of the marks' shape, kept in each as "v".
const markVersion = 1

// Mark is a document of the collection tbsz, under its key "<accountId>/<collectionYear>": the mark that makes the
// account a TBSZ of the collection year, with its settings (rule 1). AccountID and CollectionYear are indexed, as
// strings.
type Mark struct {
	V              int    `json:"v"`
	AccountID      string `json:"accountId"`
	CollectionYear string `json:"collectionYear"` // "2022"
	// ExtensionAtYear3 is extensionAutomatic or extensionNewContract.
	ExtensionAtYear3 string `json:"extensionAtYear3"`
	// ExtendedAtYear3 is extendedWhole, extendedPart or extendedNo.
	ExtendedAtYear3 string `json:"extendedAtYear3"`
	// SignedBy2024 says whether the contract was signed, or re-signed, by 31 December 2024 (rule 8).
	SignedBy2024 bool `json:"signedBy2024"`
	// ReContractedFrom is the key of the TBSZ this one is a re-contract of (rule 9), nil for none.
	ReContractedFrom *string `json:"reContractedFrom"`

	y int // CollectionYear as a number (read), not kept
}

// markKey is the key of the mark of the account and collection year.
func markKey(account, year string) string { return account + "/" + year }

func (m Mark) key() string { return markKey(m.AccountID, m.CollectionYear) }

// year is the mark's collection year, as a number: read sets it.
func (m Mark) year() int { return m.y }

// read sets the mark's collection year as a number, from its four digits, or says why it cannot. The plugin writes
// only marks whose year reads (markAction); one that does not is skipped wherever it is read (readMark), and logged.
func (m *Mark) read() error {
	if !yearPattern.MatchString(m.CollectionYear) {
		return fmt.Errorf("the mark %s is skipped: its collection year %q is not a year", m.key(), m.CollectionYear)
	}
	m.y, _ = strconv.Atoi(m.CollectionYear) // four digits: always a number
	return nil
}

// readMark decodes the mark of a document; ok is false, and the mark is logged, when its collection year does not
// read.
func readMark(d sdk.Document) (m Mark, ok bool, err error) {
	if err := d.Decode(&m); err != nil {
		return Mark{}, false, err
	}
	if err := m.read(); err != nil {
		log.Print(err)
		return Mark{}, false, nil
	}
	return m, true, nil
}

// settings are the mark's three settings that start by rule 1.
func (m Mark) settings() settings {
	return settings{extension: m.ExtensionAtYear3, extended: m.ExtendedAtYear3, signedBy2024: m.SignedBy2024}
}

// with is the mark with the settings.
func (m Mark) with(set settings) Mark {
	m.ExtensionAtYear3, m.ExtendedAtYear3, m.SignedBy2024 = set.extension, set.extended, set.signedBy2024
	return m
}

// state is the mark's state on day by its dates and settings alone (stateOn): a break needs its rows (standingOf).
func (m Mark) state(day string) state { return stateOn(m.year(), m.ExtendedAtYear3, day) }

// store is the plugin's storage: sdk.Documents of a call, or a fake in tests.
type store interface {
	put(collection, key string, doc any) error
	get(collection, key string, doc any) (bool, error)
	delete(collection, key string) (bool, error)
	query(collection string, q query) (sdk.Page, error)
}

// query is an sdk.Query whose filters a fake store can read: sdk.Filter keeps its own unexported.
type query struct {
	where  []cond
	limit  int
	cursor string
}

// cond is a filter: field op value, op one of eq, lt, lte, gt, gte.
type cond struct{ field, op, value string }

// callStore is the store of a call of the core.
type callStore struct{ c *sdk.Call }

func (s callStore) put(col, key string, doc any) error { return s.c.Collection(col).Put(key, doc) }

func (s callStore) get(col, key string, doc any) (bool, error) {
	return s.c.Collection(col).Get(key, doc)
}

func (s callStore) delete(col, key string) (bool, error) { return s.c.Collection(col).Delete(key) }

func (s callStore) query(col string, q query) (sdk.Page, error) {
	ops := map[string]func(string, any) sdk.Filter{"eq": sdk.Eq, "lt": sdk.Lt, "lte": sdk.Lte, "gt": sdk.Gt, "gte": sdk.Gte}
	var where []sdk.Filter
	for _, w := range q.where {
		where = append(where, ops[w.op](w.field, w.value))
	}
	return s.c.Collection(col).Query(sdk.Query{Where: where, Limit: q.limit, Cursor: q.cursor})
}

// marks are the owner's marks that every condition finds, in the order of their keys, each whose year reads
// (readMark).
func marks(s store, where ...cond) ([]Mark, error) {
	q := query{where: where, limit: 1000}
	var out []Mark
	for {
		page, err := s.query(colMarks, q)
		if err != nil {
			return nil, err
		}
		for _, d := range page.Documents {
			m, ok, err := readMark(d)
			if err != nil {
				return nil, err
			}
			if ok {
				out = append(out, m)
			}
		}
		if page.Next == "" {
			return out, nil
		}
		q.cursor = page.Next
	}
}

// ledger is the owner's ledger, as the plugin reads it: the core's, or a fake in tests.
type ledger interface {
	// today is the owner's today, YYYY-MM-DD.
	today() (string, error)
	// figures are the account's figures in currency at the end of each of dates, as sdk.Call.AccountFigures: an
	// error wrapping sdk.ErrNotFound when the owner has no such account.
	figures(accountID, currency string, dates ...string) (sdk.AccountFigures, error)
	// paidInAndWithdrawn are the account's rows paid in and withdrawn dated from from to to, both included, in
	// currency, as sdk.Call.PaidInAndWithdrawn: an error wrapping sdk.ErrNotFound when the owner has no such account.
	paidInAndWithdrawn(accountID, currency, from, to string) (sdk.PaidInAndWithdrawn, error)
}

// callLedger is the ledger of a call of the core.
type callLedger struct{ c *sdk.Call }

func (l callLedger) today() (string, error) { return l.c.Today() }

func (l callLedger) figures(accountID, currency string, dates ...string) (sdk.AccountFigures, error) {
	return l.c.AccountFigures(accountID, currency, dates...)
}

func (l callLedger) paidInAndWithdrawn(accountID, currency, from, to string) (sdk.PaidInAndWithdrawn, error) {
	return l.c.PaidInAndWithdrawn(accountID, currency, from, to)
}

// account is the owner's account, its name and brokerage, read with its figures on day; found is false when the
// owner has no such account, as when it was deleted.
func account(l ledger, id, day string) (a sdk.AccountSummary, found bool, err error) {
	f, found, err := newReading(l, day, nil).figures(id)
	return f.Account, found, err
}

// reading is what one request reads of the owner's ledger on today, each account's figures on a day once, and each
// TBSZ's standing once, beside all the owner's marks, which a re-contract reads (rule 9).
type reading struct {
	l         ledger
	today     string
	all       []Mark
	read      map[[2]string]*sdk.AccountFigures // by account and day; nil for an account the owner has no longer
	standings map[string]*standing              // by mark key, as standingOf found them; nil for an account gone
}

func newReading(l ledger, today string, all []Mark) *reading {
	return &reading{l: l, today: today, all: all, read: map[[2]string]*sdk.AccountFigures{},
		standings: map[string]*standing{}}
}

// figures are the account's figures in forints at the end of today; found is false when the owner has no such
// account, as when it was deleted.
func (r *reading) figures(accountID string) (f sdk.AccountFigures, found bool, err error) {
	return r.figuresOn(accountID, r.today)
}

// figuresOn are the account's figures in forints at the end of day; found is false when the owner has no such account.
func (r *reading) figuresOn(accountID, day string) (f sdk.AccountFigures, found bool, err error) {
	k := [2]string{accountID, day}
	if got, ok := r.read[k]; ok {
		if got == nil {
			return sdk.AccountFigures{}, false, nil
		}
		return *got, true, nil
	}
	f, err = r.l.figures(accountID, forints, day)
	switch {
	case errors.Is(err, sdk.ErrNotFound):
		r.read[k] = nil
		return sdk.AccountFigures{}, false, nil
	case err != nil:
		return sdk.AccountFigures{}, false, err
	}
	r.read[k] = &f
	return f, true, nil
}

// cashOf is an account's cash at the end of a day, by currency, as rule 9 reads it.
func cashOf(f sdk.DateFigures) []cashIn {
	var out []cashIn
	for _, c := range f.CashByCurrency {
		out = append(out, cashIn{currency: c.Currency, huf: c.Value})
	}
	return out
}

// holdingsOf are an account's holdings at the end of a day, as rule 9 reads them.
func holdingsOf(f sdk.DateFigures) []holdingOnDay {
	var out []holdingOnDay
	for _, h := range f.Holdings {
		out = append(out, holdingOnDay{id: h.InstrumentID, name: h.Name, value: h.Value, cost: h.Cost})
	}
	return out
}

// valueOf are the figures of the one date asked for, or none.
func valueOf(f sdk.AccountFigures) sdk.DateFigures {
	if len(f.Dates) > 0 {
		return f.Dates[0]
	}
	return sdk.DateFigures{}
}

// moneyRowsOf are the core's rows as the money rules read them.
func moneyRowsOf(rows []sdk.MoneyRow) []moneyRow {
	out := make([]moneyRow, 0, len(rows))
	for _, r := range rows {
		f := moneyRow{id: r.ID, date: r.Date, txType: r.Type, paidIn: r.PaidIn,
			amount: r.Amount.Amount, currency: r.Amount.Currency, huf: r.Value, unconverted: r.Unconverted}
		if r.OtherAccount != nil {
			f.other, f.otherID = accountWords(*r.OtherAccount), r.OtherAccount.ID
		}
		if u := r.Units; u != nil {
			f.units = &movedUnits{instrumentID: u.InstrumentID, name: u.Name, costHUF: u.CostValue, unconverted: u.Unconverted}
		}
		out = append(out, f)
	}
	return out
}

// accountWords name an account as the core does: "Main · Erste".
func accountWords(a sdk.AccountSummary) string { return a.Name + " · " + a.Brokerage }
