package main

import (
	"encoding/json"

	"github.com/grodt-app/grodt/sdk"
)

// Settings and Remove, from a TBSZ's panel, each called with the parameters accountId and collectionYear.

// notMarked is what Settings and Remove say of a TBSZ whose mark is gone, as when it was removed in another tab.
const notMarked = "This TBSZ is no longer marked."

// markOf is the mark that params name, and whether there is one whose year reads (readMark).
func markOf(s store, params map[string]string) (Mark, bool, error) {
	var doc json.RawMessage
	found, err := s.get(colMarks, markKey(params[paramAccount], params[paramYear]), &doc)
	if err != nil || !found {
		return Mark{}, false, err
	}
	return readMark(sdk.Document{JSON: doc})
}

// markParams are the parameters that name the mark.
func markParams(mk Mark) map[string]string {
	return map[string]string{paramAccount: mk.AccountID, paramYear: mk.CollectionYear}
}

// settingsOf is the view Settings: the TBSZ's settings as a form, saved by save-settings, with "Re-contracted from"
// when the owner has a TBSZ it can be re-contracted from, or it names one (rule 9).
func settingsOf(s store, l ledger, req sdk.ViewRequest) (sdk.View, error) {
	mk, found, err := markOf(s, req.Params)
	if err != nil || !found {
		return sdk.View{Nodes: []sdk.Element{sdk.Text{Children: sdk.W(notMarked)}}}, err
	}
	today, err := l.today()
	if err != nil {
		return sdk.View{}, err
	}
	all, err := marks(s)
	if err != nil {
		return sdk.View{}, err
	}
	opts, err := reContractOptions(newReading(l, today, all), mk.key(), mk.year(), mk.ReContractedFrom)
	if err != nil {
		return sdk.View{}, err
	}
	current := noReContract
	if mk.ReContractedFrom != nil {
		current = *mk.ReContractedFrom
	}
	fields := append([]sdk.Element{sdk.FieldGroup{Title: sdk.W("At year 3"), Children: settingFields(mk.settings())}},
		reContractField(opts, current)...)
	return sdk.View{Nodes: []sdk.Element{
		sdk.Form{OnSubmit: sdk.ActionTarget(saveAction, markParams(mk)),
			Children: append(fields, sdk.Submit{Children: sdk.W("Save")})},
	}}, nil
}

// saveSettings keeps the settings given on the TBSZ, each not given as it was, merged as marking merges them
// (givenSettings.over): extended at year 3, when not given, starts from an extension given. Then it refreshes; a
// setting off its options, a TBSZ it cannot be re-contracted from (reading.reContractRefusal), not extended at year 3
// while another TBSZ is re-contracted from it (only one that reaches the end of its five-year period can be), or
// settings with which its lock periods overlap another TBSZ's of its account (overlapError), is refused beside its
// field.
func saveSettings(s store, l ledger, req sdk.ActionRequest) (sdk.ActionResult, error) {
	mk, found, err := markOf(s, req.Params)
	if err != nil {
		return nil, err
	}
	if !found {
		return sdk.MessageResult{Text: notMarked}, nil
	}
	given, errs := readSettings(req.Values)
	today, err := l.today()
	if err != nil {
		return nil, err
	}
	all, err := marks(s)
	if err != nil {
		return nil, err
	}
	reFrom, reGiven, reErr, err := readReContract(newReading(l, today, all), req.Values, mk.key(), mk.year(),
		mk.ReContractedFrom)
	if err != nil {
		return nil, err
	}
	if reErr != "" {
		errs[fieldReFrom] = reErr
	}
	if len(errs) > 0 {
		return sdk.FieldErrorsResult{Fields: errs}, nil
	}
	was := mk
	if reGiven {
		mk.ReContractedFrom = reFrom
	}
	mk = mk.with(given.over(mk.settings()))
	if mk.ExtendedAtYear3 == extendedNo {
		for _, m := range all {
			if reContractedFrom(m, mk) {
				return sdk.FieldErrorsResult{Fields: map[string]string{fieldExtended: "TBSZ " + m.CollectionYear +
					" is re-contracted from this one: " + onlyFiveYears}}, nil
			}
		}
	}
	if why := overlapError(all, mk); why != "" {
		// Beside the setting whose change made the lock periods overlap: extended at year 3, else re-contracted from.
		field := fieldReFrom
		if mk.ExtendedAtYear3 != was.ExtendedAtYear3 {
			field = fieldExtended
		}
		return sdk.FieldErrorsResult{Fields: map[string]string{field: why}}, nil
	}
	mk.V = markVersion
	if err := s.put(colMarks, mk.key(), mk); err != nil {
		return nil, err
	}
	return sdk.RefreshResult{}, nil
}

// namedBy says why the TBSZ of the mark cannot be removed: another TBSZ names it as re-contracted from (rule 9); ""
// when none does.
func namedBy(s store, l ledger, mk Mark) (string, error) {
	all, err := marks(s)
	if err != nil {
		return "", err
	}
	for _, m := range all {
		if m.ReContractedFrom == nil || *m.ReContractedFrom != mk.key() {
			continue
		}
		today, err := l.today()
		if err != nil {
			return "", err
		}
		other := "TBSZ " + m.CollectionYear
		if a, found, err := account(l, m.AccountID, today); err != nil {
			return "", err
		} else if found {
			other += " of " + accountWords(a)
		}
		return "TBSZ " + mk.CollectionYear + " cannot be removed while " + other + " is re-contracted from it. " +
			"Remove that one first, or set its Re-contracted from to None in its Settings.", nil
	}
	return "", nil
}

// remove deletes the TBSZ's mark, and closes the flow: a panel shows its first view again, which has no blocks when
// the account holds no other TBSZ. A TBSZ another names as re-contracted from is kept, and it says why (namedBy).
func remove(s store, l ledger, req sdk.ActionRequest) (sdk.ActionResult, error) {
	if mk, found, err := markOf(s, req.Params); err != nil {
		return nil, err
	} else if found {
		if why, err := namedBy(s, l, mk); err != nil {
			return nil, err
		} else if why != "" {
			return sdk.MessageResult{Text: why}, nil
		}
	}
	if _, err := s.delete(colMarks, markKey(req.Params[paramAccount], req.Params[paramYear])); err != nil {
		return nil, err
	}
	return sdk.CloseResult{}, nil
}
