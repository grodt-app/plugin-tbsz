package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/grodt-app/grodt/sdk"
)

// firstYear is the first collection year a TBSZ may have (rule 1).
const firstYear = 2010

// The options of each setting's select: the value kept, and the words shown.
var (
	extensionOptions = []sdk.Option{
		{Value: extensionAutomatic, Label: "Automatic"},
		{Value: extensionNewContract, Label: "Needs a new contract"},
	}
	extendedOptions = []sdk.Option{
		{Value: extendedWhole, Label: "Whole"},
		{Value: extendedPart, Label: "In part"},
		{Value: extendedNo, Label: "No"},
	}
	signedOptions = []sdk.Option{{Value: "yes", Label: "Yes"}, {Value: "no", Label: "No"}}
)

// yearPattern is a collection year as typed: four digits.
var yearPattern = regexp.MustCompile(`^[0-9]{4}$`)

// markAction marks the account accountId as a TBSZ of the collection year collectionYear, with the settings given,
// and closes the flow. A setting not given starts as rule 1 says, as when the user marks before the form has shown
// the settings. It checks the plugin's own marks, and, of the ledger, only whether the TBSZ it is re-contracted from
// broke; it refuses, naming the field: no account, a year that is not from 2010 to the owner's current year, a year
// the account already has a TBSZ of, a setting off its options, a TBSZ it cannot be re-contracted from
// (reading.reContractRefusal), and lock periods that overlap another TBSZ's of the account (overlapError). It writes
// the mark, one document, and nothing else.
func markAction(s store, l ledger, req sdk.ActionRequest) (sdk.ActionResult, error) {
	today, err := l.today()
	if err != nil {
		return nil, err
	}
	v := req.Values
	acc, yearText := v[paramAccount], strings.TrimSpace(v[paramYear])
	errs := map[string]string{}
	if acc == "" {
		errs[paramAccount] = "Choose an account."
	}
	year, ok := collectionYear(yearText, today)
	if !ok {
		errs[paramYear] = fmt.Sprintf("Enter a year from %d to %s.", firstYear, today[:4])
	}
	given, settingErrs := readSettings(v)
	for k, e := range settingErrs {
		errs[k] = e
	}
	if len(errs) > 0 {
		return sdk.FieldErrorsResult{Fields: errs}, nil
	}
	if found, err := s.get(colMarks, markKey(acc, yearText), &Mark{}); err != nil {
		return nil, err
	} else if found {
		return sdk.FieldErrorsResult{Fields: map[string]string{paramYear: "This account already has a TBSZ " + yearText + "."}}, nil
	}
	all, err := marks(s)
	if err != nil {
		return nil, err
	}
	reFrom, _, reErr, err := readReContract(newReading(l, today, all), v, markKey(acc, yearText), year, nil)
	if err != nil {
		return nil, err
	}
	if reErr != "" {
		return sdk.FieldErrorsResult{Fields: map[string]string{fieldReFrom: reErr}}, nil
	}
	var start settings
	if given.extension == "" || given.extended == "" || given.signed == "" {
		var found bool
		if start, found, err = startingSettings(s, l, acc, year, today); err != nil {
			return nil, err
		} else if !found {
			return sdk.FieldErrorsResult{Fields: map[string]string{paramAccount: "Choose an account."}}, nil
		}
	}
	mk := Mark{V: markVersion, AccountID: acc, CollectionYear: yearText, ReContractedFrom: reFrom, y: year}.
		with(given.over(start))
	if why := overlapError(all, mk); why != "" {
		return sdk.FieldErrorsResult{Fields: map[string]string{paramYear: why}}, nil
	}
	if err := s.put(colMarks, mk.key(), mk); err != nil {
		return nil, err
	}
	return sdk.CloseResult{}, nil
}

// overlapError says why the account of the mark mk cannot hold it beside the owner's other marks all, naming the
// other TBSZ, or "" when it can: an account holds at most one TBSZ on a day, and a second only as a re-contract of
// the first (rule 1). Two TBSZs of one account overlap when each starts, on 1 January of its collection year, before
// the other's last day (lockDates.lastDay); they may when one is re-contracted from the other (rule 9).
func overlapError(all []Mark, mk Mark) string {
	for _, m := range all {
		if m.AccountID != mk.AccountID || m.key() == mk.key() || reContractedFrom(mk, m) || reContractedFrom(m, mk) {
			continue
		}
		a, b := datesOf(mk.year()), datesOf(m.year())
		if a.collectionYearStart <= b.lastDay(m.ExtendedAtYear3) && b.collectionYearStart <= a.lastDay(mk.ExtendedAtYear3) {
			return "The lock periods overlap those of TBSZ " + m.CollectionYear + " of this account: an account holds a " +
				"second TBSZ only as a re-contract of the first."
		}
	}
	return ""
}

// reContractedFrom says whether the TBSZ of the mark mk names the TBSZ of the mark old as re-contracted from.
func reContractedFrom(mk, old Mark) bool {
	return mk.ReContractedFrom != nil && *mk.ReContractedFrom == old.key()
}

// collectionYear reads a collection year as typed: four digits, from firstYear to the year of today.
func collectionYear(text, today string) (int, bool) {
	if !yearPattern.MatchString(text) {
		return 0, false
	}
	y, _ := strconv.Atoi(text)
	current, _ := strconv.Atoi(today[:4])
	return y, y >= firstYear && y <= current
}

// givenSettings are the settings a form sent, each "" when it sent none.
type givenSettings struct{ extension, extended, signed string }

// readSettings reads the settings among values, with an error by field for each that is off its options.
func readSettings(values map[string]string) (givenSettings, map[string]string) {
	errs := map[string]string{}
	read := func(field string, opts []sdk.Option) string {
		v, ok := values[field]
		if !ok || v == "" {
			return ""
		}
		for _, o := range opts {
			if o.Value == v {
				return v
			}
		}
		errs[field] = "Choose one of the options."
		return ""
	}
	return givenSettings{
		extension: read(fieldExtension, extensionOptions),
		extended:  read(fieldExtended, extendedOptions),
		signed:    read(fieldSigned, signedOptions),
	}, errs
}

// over are the settings given, each that was not taken from start; extended, when not given, starts from the
// extension given.
func (g givenSettings) over(start settings) settings {
	out := start
	if g.extension != "" {
		out.extension, out.extended = g.extension, extendedFor(g.extension)
	}
	if g.extended != "" {
		out.extended = g.extended
	}
	if g.signed != "" {
		out.signedBy2024 = g.signed == "yes"
	}
	return out
}

// startingSettings are the settings a new TBSZ of the year in the account starts with (rule 1), beside the owner's
// other TBSZs whose accounts the plugin can read. found is false when the owner has no such account.
func startingSettings(s store, l ledger, accountID string, year int, today string) (set settings, found bool, err error) {
	acc, found, err := account(l, accountID, today)
	if err != nil || !found {
		return settings{}, found, err
	}
	all, err := marks(s)
	if err != nil {
		return settings{}, false, err
	}
	brokerages := map[string]string{accountID: acc.BrokerageID}
	var others []sibling
	for _, m := range all {
		b, ok := brokerages[m.AccountID]
		if !ok {
			a, found, err := account(l, m.AccountID, today)
			if err != nil {
				return settings{}, false, err
			}
			if found {
				b = a.BrokerageID
			}
			brokerages[m.AccountID] = b
		}
		if b != "" {
			others = append(others, sibling{brokerage: b, year: m.year(), extension: m.ExtensionAtYear3})
		}
	}
	return defaults(year, acc.BrokerageID, others), true, nil
}

// noReContract is the value of "Re-contracted from" that names no TBSZ.
const noReContract = "none"

// readReContract reads "Re-contracted from" among values, for the TBSZ under the key self of the collection year, beside
// all the owner's marks as r reads them: the key of the old TBSZ, nil for none; given is false when the form sent none,
// and refused says why the old TBSZ cannot be named (reading.reContractRefusal), "" when it can. current, the key the
// TBSZ names now, nil for none, is kept as it is, unchecked: once named, a TBSZ that broke since is shown on the
// panels as not a valid re-contract, rather than refused on each save of the other settings.
func readReContract(r *reading, values map[string]string, self string, year int, current *string) (from *string,
	given bool, refused string, err error) {
	v := values[fieldReFrom]
	switch {
	case v == "":
		return nil, false, "", nil
	case v == noReContract:
		return nil, true, "", nil
	case current != nil && v == *current:
		return &v, true, "", nil
	}
	if refused, err = r.reContractRefusal(self, year, v); err != nil || refused != "" {
		return nil, true, refused, err
	}
	return &v, true, "", nil
}

// reContractOptions are the options of "Re-contracted from" for the TBSZ under the key self of the collection year,
// beside the owner's marks as r reads them: None, then each TBSZ of the owner it can be re-contracted from
// (reading.reContractRefusal), whose account the plugin can read, named with its account, in the order of their keys;
// and current, the key it names now, nil for none, whether it could be named now or not, named without its account
// when that is gone.
func reContractOptions(r *reading, self string, year int, current *string) ([]sdk.Option, error) {
	opts := []sdk.Option{{Value: noReContract, Label: "None"}}
	for _, m := range r.all {
		isCurrent := current != nil && *current == m.key()
		if !isCurrent {
			if why, err := r.reContractRefusal(self, year, m.key()); err != nil {
				return nil, err
			} else if why != "" {
				continue
			}
		}
		f, found, err := r.figures(m.AccountID)
		if err != nil {
			return nil, err
		}
		if found {
			opts = append(opts, sdk.Option{Value: m.key(), Label: "TBSZ " + m.CollectionYear + " · " + accountWords(f.Account)})
		} else if isCurrent {
			opts = append(opts, sdk.Option{Value: m.key(), Label: "TBSZ " + m.CollectionYear})
		}
	}
	return opts, nil
}

// reContractField is the select "Re-contracted from" with the options, starting on value when it is one of them, else
// on None; none when the options offer no TBSZ and value names none.
func reContractField(opts []sdk.Option, value string) []sdk.Element {
	start := noReContract
	for _, o := range opts {
		if o.Value == value {
			start = value
		}
	}
	if len(opts) < 2 {
		return nil
	}
	return []sdk.Element{sdk.SelectField{Name: fieldReFrom, Label: sdk.W("Re-contracted from"), Options: opts, DefaultValue: start}}
}

// markView is the form "Mark an account as TBSZ": the account and the collection year, and, once both are given, the
// three settings as they start for them (rule 1), and "Re-contracted from" when the owner has a TBSZ it can be
// re-contracted from (rule 9). It is live: the web app calls it again as the user types, and a
// setting the user has not changed shows what it answers then, so that the settings follow the account and the year.
// Extension at year 3 starts by the account's brokerage; extended at year 3 by the extension the form shows.
func markView(s store, l ledger, req sdk.ViewRequest) (sdk.View, error) {
	today, err := l.today()
	if err != nil {
		return sdk.View{}, err
	}
	fields := []sdk.Element{
		sdk.AccountField{Name: paramAccount, Label: sdk.W("Account")},
		sdk.TextField{Name: paramYear, Label: sdk.W("Collection year"), Required: true},
	}
	v := req.Values
	var set settings
	known := false // whether the account and the year are given, so that the settings can start for them
	yearText := strings.TrimSpace(v[paramYear])
	year, ok := collectionYear(yearText, today)
	if ok && v[paramAccount] != "" {
		if set, known, err = startingSettings(s, l, v[paramAccount], year, today); err != nil {
			return sdk.View{}, err
		}
	}
	if !known {
		form := sdk.Form{OnSubmit: sdk.ActionTarget(markActionName, nil), OnChange: true,
			Children: append(fields,
				sdk.Text{Children: sdk.W("Its settings show once its collection year is given.")},
				sdk.Submit{Children: sdk.W("Mark")})}
		return sdk.View{Nodes: []sdk.Element{form}}, nil
	}
	if given, _ := readSettings(v); given.extension != "" {
		set.extended = extendedFor(given.extension)
	}
	all, err := marks(s)
	if err != nil {
		return sdk.View{}, err
	}
	opts, err := reContractOptions(newReading(l, today, all), markKey(v[paramAccount], yearText), year, nil)
	if err != nil {
		return sdk.View{}, err
	}
	children := append(fields, sdk.FieldGroup{Title: sdk.W("At year 3"), Children: settingFields(set)})
	children = append(children, reContractField(opts, v[fieldReFrom])...)
	form := sdk.Form{OnSubmit: sdk.ActionTarget(markActionName, nil), OnChange: true,
		Children: append(children, sdk.Submit{Children: sdk.W("Mark")})}
	return sdk.View{Nodes: []sdk.Element{form}}, nil
}

// settingFields are the three settings as selects, starting on set.
func settingFields(set settings) []sdk.Element {
	signed := "no"
	if set.signedBy2024 {
		signed = "yes"
	}
	return []sdk.Element{
		sdk.SelectField{Name: fieldExtension, Label: sdk.W("Extension at year 3"), Options: extensionOptions, DefaultValue: set.extension},
		sdk.SelectField{Name: fieldExtended, Label: sdk.W("Extended at year 3"), Options: extendedOptions, DefaultValue: set.extended},
		sdk.SelectField{Name: fieldSigned, Label: sdk.W("Signed by 31 Dec 2024"), Options: signedOptions, DefaultValue: signed},
	}
}
