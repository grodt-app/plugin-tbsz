package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/sdk"
)

var main2022 = map[string]string{"accountId": accMain, "collectionYear": "2022"}

func TestSettingsShowTheMarksSettings(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2022", extensionNewContract, extendedPart, "no")
	got := strings.Join(shown(reader{t}.view(settingsOf(m, b, sdk.ViewRequest{Params: main2022}))), "\n")
	want := strings.Join([]string{
		"form [Save] → action save-settings accountId=acc-main collectionYear=2022",
		"  group: At year 3",
		"  extensionAtYear3 (select automatic:Automatic,new-contract:Needs a new contract) Extension at year 3 = new-contract",
		"  extendedAtYear3 (select whole:Whole,part:In part,no:No) Extended at year 3 = part",
		"  signedBy2024 (select yes:Yes,no:No) Signed by 31 Dec 2024 = no",
	}, "\n")
	if got != want {
		t.Errorf("the settings:\n%s\nwant\n%s", got, want)
	}
	got = strings.Join(shown(reader{t}.view(settingsOf(m, b, sdk.ViewRequest{Params: map[string]string{
		"accountId": accSide, "collectionYear": "2022"}}))), "\n")
	if got != "This TBSZ is no longer marked." {
		t.Errorf("a TBSZ not marked:\n%s", got)
	}
}

func TestSaveSettingsKeepsThemAndRefreshes(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2022", extensionAutomatic, extendedWhole, "yes")
	save := func(params, values map[string]string) sdk.ActionResult {
		return reader{t}.result(saveSettings(m, b, sdk.ActionRequest{Params: params, Values: values}))
	}
	res := save(main2022, map[string]string{"extensionAtYear3": extensionNewContract, "extendedAtYear3": extendedNo,
		"signedBy2024": "no"})
	if _, ok := res.(sdk.RefreshResult); !ok {
		t.Fatalf("%#v", res)
	}
	want := Mark{V: 1, AccountID: accMain, CollectionYear: "2022", ExtensionAtYear3: extensionNewContract,
		ExtendedAtYear3: extendedNo}
	if got := m.marks()["acc-main/2022"]; !reflect.DeepEqual(got, want) {
		t.Errorf("kept %+v, want %+v", got, want)
	}
	if lines := panelOf(t, m, b, accMain); lines[1] != "Ended at year 3 on: date 2025-12-31" {
		t.Errorf("the panel after: %q", lines)
	}

	res = save(main2022, map[string]string{"extensionAtYear3": extensionAutomatic, "extendedAtYear3": "always",
		"signedBy2024": "yes"})
	if fe, ok := res.(sdk.FieldErrorsResult); !ok || !reflect.DeepEqual(fe.Fields,
		map[string]string{"extendedAtYear3": "Choose one of the options."}) {
		t.Errorf("an extended off its options: %#v", res)
	}
	if got := m.marks()["acc-main/2022"]; !reflect.DeepEqual(got, want) {
		t.Errorf("a refused save changed the mark: %+v", got)
	}

	res = save(map[string]string{"accountId": accSide, "collectionYear": "2022"},
		map[string]string{"extensionAtYear3": extensionAutomatic, "extendedAtYear3": extendedWhole, "signedBy2024": "yes"})
	if msg, ok := res.(sdk.MessageResult); !ok || msg.Text != "This TBSZ is no longer marked." {
		t.Errorf("a TBSZ not marked: %#v", res)
	}
	if len(m.marks()) != 1 {
		t.Errorf("kept %v", m.marks())
	}
}

func TestRemoveDeletesTheMark(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2022", extensionAutomatic, extendedWhole, "yes")
	marked(t, m, b, accMain, "2016", extensionAutomatic, extendedWhole, "yes")
	if _, ok := views["remove"]; ok {
		t.Error("the remove view is registered, want it gone (the confirmation replaces it)")
	}
	if _, ok := (reader{t}).result(remove(m, b, sdk.ActionRequest{Params: main2022})).(sdk.CloseResult); !ok {
		t.Fatal("not closed")
	}
	if _, ok := m.marks()["acc-main/2022"]; ok || len(m.marks()) != 1 {
		t.Errorf("kept %v", m.marks())
	}
	if lines := panelOf(t, m, b, accMain); len(lines) == 0 || lines[0] != "# TBSZ 2016 | Ended" {
		t.Errorf("the panel after: %q", lines)
	}
	if _, ok := (reader{t}).result(remove(m, b, sdk.ActionRequest{Params: main2022})).(sdk.CloseResult); !ok {
		t.Error("removed again: not closed")
	}
	reader{t}.result(remove(m, b, sdk.ActionRequest{Params: map[string]string{"accountId": accMain, "collectionYear": "2016"}}))
	if lines := panelOf(t, m, b, accMain); len(lines) != 0 {
		t.Errorf("the panel after both: %q", lines)
	}
}

// TestSaveSettingsMergesAsMarking: a save that sends an extension at year 3 but no extended at year 3 starts extended
// from that extension, as marking does (rule 1): "no" for one that needs a new contract, "whole" for an automatic one.
// What it does not send stays as it was.
func TestSaveSettingsMergesAsMarking(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2022", extensionAutomatic, extendedPart, "yes")
	save := func(values map[string]string) {
		t.Helper()
		if res := (reader{t}).result(saveSettings(m, b, sdk.ActionRequest{Params: main2022, Values: values})); !isRefresh(res) {
			t.Fatalf("%#v", res)
		}
	}
	save(map[string]string{"extensionAtYear3": extensionNewContract})
	if got := m.marks()["acc-main/2022"]; got.ExtensionAtYear3 != extensionNewContract || got.ExtendedAtYear3 != extendedNo ||
		!got.SignedBy2024 {
		t.Errorf("a new contract: %+v", got)
	}
	save(map[string]string{"extensionAtYear3": extensionAutomatic})
	if got := m.marks()["acc-main/2022"]; got.ExtendedAtYear3 != extendedWhole {
		t.Errorf("automatic: %+v", got)
	}
	save(map[string]string{"extendedAtYear3": extendedPart})
	if got := m.marks()["acc-main/2022"]; got.ExtensionAtYear3 != extensionAutomatic || got.ExtendedAtYear3 != extendedPart {
		t.Errorf("extended alone: %+v", got)
	}
}

func isRefresh(res sdk.ActionResult) bool {
	_, ok := res.(sdk.RefreshResult)
	return ok
}

// TestSaveSettingsRefusesOverlappingLockPeriods: Settings keep rule 1 as marking does. Extending at year 3 a TBSZ
// that ended there, when the account holds a later one, is refused beside extended at year 3; setting a same-account
// re-contract's "re-contracted from" to None, beside that field. Each names the other TBSZ, and keeps nothing.
func TestSaveSettingsRefusesOverlappingLockPeriods(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accSide, "2019", extensionNewContract, extendedNo, "yes") // to 2022-12-31
	marked(t, m, b, accSide, "2023", extensionAutomatic, extendedWhole, "no")
	marked(t, m, b, accMain, "2019", extensionAutomatic, extendedWhole, "yes")
	reContract(t, m, b, accMain, "2024", "acc-main/2019")
	before := m.marks()
	overlaps := func(year string) string {
		return "The lock periods overlap those of TBSZ " + year + " of this account: an account holds a second TBSZ " +
			"only as a re-contract of the first."
	}
	for _, c := range []struct {
		params, values, want map[string]string
	}{
		{map[string]string{"accountId": accSide, "collectionYear": "2019"},
			map[string]string{"extendedAtYear3": extendedWhole}, map[string]string{"extendedAtYear3": overlaps("2023")}},
		{map[string]string{"accountId": accSide, "collectionYear": "2019"},
			map[string]string{"extensionAtYear3": extensionAutomatic}, map[string]string{"extendedAtYear3": overlaps("2023")}},
		{map[string]string{"accountId": accMain, "collectionYear": "2024"},
			map[string]string{"reContractedFrom": "none"}, map[string]string{"reContractedFrom": overlaps("2019")}},
	} {
		res := reader{t}.result(saveSettings(m, b, sdk.ActionRequest{Params: c.params, Values: c.values}))
		if !reflect.DeepEqual(res, sdk.FieldErrorsResult{Fields: c.want}) {
			t.Errorf("%v with %v: %#v, want %v", c.params, c.values, res, c.want)
		}
	}
	if !reflect.DeepEqual(m.marks(), before) {
		t.Errorf("kept %v", m.marks())
	}
	// A setting that keeps the lock periods apart is saved.
	res := reader{t}.result(saveSettings(m, b, sdk.ActionRequest{Params: map[string]string{"accountId": accSide,
		"collectionYear": "2023"}, Values: map[string]string{"extendedAtYear3": extendedPart}}))
	if !isRefresh(res) {
		t.Errorf("not saved: %#v", res)
	}
}

// TestSettingsKeepTheOldTBSZToItsFiveYears: Settings refuse to end at year 3 a TBSZ another names as re-contracted
// from, beside extended at year 3: only a TBSZ that reaches the end of its five-year period can be re-contracted. A
// re-contract's own Settings, sent again with the TBSZ it names, are saved, even once that one broke: the panels say
// it is not valid.
func TestSettingsKeepTheOldTBSZToItsFiveYears(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2019", extensionAutomatic, extendedWhole, "yes")
	reContract(t, m, b, accSide, "2024", "acc-main/2019")
	old := map[string]string{"accountId": accMain, "collectionYear": "2019"}
	for _, values := range []map[string]string{
		{"extendedAtYear3": extendedNo},
		{"extensionAtYear3": extensionNewContract},
	} {
		res := reader{t}.result(saveSettings(m, b, sdk.ActionRequest{Params: old, Values: values}))
		want := sdk.FieldErrorsResult{Fields: map[string]string{"extendedAtYear3": "TBSZ 2024 is re-contracted from " +
			"this one: only a TBSZ that reaches the end of its five-year period can be re-contracted."}}
		if !reflect.DeepEqual(res, want) {
			t.Errorf("with %v: %#v", values, res)
		}
	}
	if got := m.marks()["acc-main/2019"]; got.ExtendedAtYear3 != extendedWhole {
		t.Errorf("kept %+v", got)
	}
	b.row(accMain, "2022-03-01", "withdrawal", moneyOut, "1")
	side := map[string]string{"accountId": accSide, "collectionYear": "2024"}
	got := strings.Join(shown(reader{t}.view(settingsOf(m, b, sdk.ViewRequest{Params: side}))), "\n")
	if want := selectLine + ",acc-main/2019:TBSZ 2019 · Main · Erste) Re-contracted from = acc-main/2019"; !strings.HasSuffix(got, "\n"+want) {
		t.Errorf("the settings:\n%s\nwant last\n%s", got, want)
	}
	res := reader{t}.result(saveSettings(m, b, sdk.ActionRequest{Params: side,
		Values: map[string]string{"signedBy2024": "no", "reContractedFrom": "acc-main/2019"}}))
	if !isRefresh(res) {
		t.Errorf("not saved: %#v", res)
	}
	if got := m.marks()["acc-side/2024"]; got.SignedBy2024 || got.ReContractedFrom == nil {
		t.Errorf("kept %+v", got)
	}
}
