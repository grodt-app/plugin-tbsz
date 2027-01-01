package main

import (
	"reflect"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/sdk"
)

// markWith runs the action mark with the values, as the core reads its result.
func markWith(t *testing.T, m *memory, b *books, values map[string]string) sdk.ActionResult {
	t.Helper()
	return reader{t}.result(markAction(m, b, sdk.ActionRequest{Values: values}))
}

// marked marks the account as a TBSZ of the year with the settings given, and checks that it closes the flow.
func marked(t *testing.T, m *memory, b *books, account, year, extension, extended, signed string) {
	t.Helper()
	res := markWith(t, m, b, map[string]string{"accountId": account, "collectionYear": year,
		"extensionAtYear3": extension, "extendedAtYear3": extended, "signedBy2024": signed})
	if _, ok := res.(sdk.CloseResult); !ok {
		t.Fatalf("marking %s as %s: %#v", account, year, res)
	}
}

func TestMarkKeepsTheMark(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2022", extensionNewContract, extendedPart, "no")
	want := map[string]Mark{"acc-main/2022": {V: 1, AccountID: accMain, CollectionYear: "2022",
		ExtensionAtYear3: extensionNewContract, ExtendedAtYear3: extendedPart, SignedBy2024: false}}
	if got := m.marks(); !reflect.DeepEqual(got, want) {
		t.Errorf("kept %+v, want %+v", got, want)
	}
	if b := string(m.docs[colMarks]["acc-main/2022"]); !strings.Contains(b, `"reContractedFrom":null`) {
		t.Errorf("the document: %s", b)
	}
}

// TestMarkRefuses: marking checks the plugin's own marks only: the collection year from 2010 to the owner's current
// year, 2026; one TBSZ per account and year; and the settings. Each refusal names its field, and keeps nothing.
func TestMarkRefuses(t *testing.T) {
	good := map[string]string{"accountId": accMain, "collectionYear": "2022", "extensionAtYear3": extensionAutomatic,
		"extendedAtYear3": extendedWhole, "signedBy2024": "yes"}
	with := func(k, v string) map[string]string {
		out := map[string]string{}
		for gk, gv := range good {
			out[gk] = gv
		}
		if v == "" {
			delete(out, k)
		} else {
			out[k] = v
		}
		return out
	}
	years := "Enter a year from 2010 to 2026."
	for name, c := range map[string]struct {
		values map[string]string
		want   map[string]string
	}{
		"no account":             {with("accountId", ""), map[string]string{"accountId": "Choose an account."}},
		"no year":                {with("collectionYear", ""), map[string]string{"collectionYear": years}},
		"words":                  {with("collectionYear", "twenty"), map[string]string{"collectionYear": years}},
		"a fraction":             {with("collectionYear", "2022.5"), map[string]string{"collectionYear": years}},
		"before 2010":            {with("collectionYear", "2009"), map[string]string{"collectionYear": years}},
		"after the current year": {with("collectionYear", "2027"), map[string]string{"collectionYear": years}},
		"an extension":           {with("extensionAtYear3", "sometimes"), map[string]string{"extensionAtYear3": "Choose one of the options."}},
		"extended":               {with("extendedAtYear3", "mostly"), map[string]string{"extendedAtYear3": "Choose one of the options."}},
		"signed":                 {with("signedBy2024", "maybe"), map[string]string{"signedBy2024": "Choose one of the options."}},
	} {
		m, b := newMemory(t), newBooks(t)
		res := markWith(t, m, b, c.values)
		if fe, ok := res.(sdk.FieldErrorsResult); !ok || !reflect.DeepEqual(fe.Fields, c.want) {
			t.Errorf("%s: %#v, want %v", name, res, c.want)
		}
		if len(m.marks()) != 0 {
			t.Errorf("%s: kept %v", name, m.marks())
		}
	}

	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2022", extensionAutomatic, extendedWhole, "yes")
	res := markWith(t, m, b, with("extendedAtYear3", extendedPart))
	if fe, ok := res.(sdk.FieldErrorsResult); !ok || fe.Fields["collectionYear"] != "This account already has a TBSZ 2022." ||
		len(fe.Fields) != 1 {
		t.Errorf("the same account and year again: %#v", res)
	}
	if m.marks()["acc-main/2022"].ExtendedAtYear3 != extendedWhole {
		t.Errorf("the mark changed: %+v", m.marks())
	}
	marked(t, m, b, accSide, "2022", extensionAutomatic, extendedWhole, "yes")
	b.accounts["acc-growth"] = sdk.AccountSummary{ID: "acc-growth", Name: "Growth", BrokerageID: "brk-erste", Brokerage: "Erste"}
	marked(t, m, b, "acc-growth", "2026", extensionAutomatic, extendedWhole, "no")
	marked(t, m, b, accMain, "2010", extensionAutomatic, extendedWhole, "yes")
	marked(t, m, b, accKincstar, " 2023 ", extensionAutomatic, extendedWhole, "yes")
	if _, ok := m.marks()["acc-kincstar/2023"]; !ok || len(m.marks()) != 5 {
		t.Errorf("kept %v", m.marks())
	}
}

// TestMarkWithoutSettingsTakesTheDefaults: a mark sent before the form showed its settings starts with them as rule 1
// says.
func TestMarkWithoutSettingsTakesTheDefaults(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	b.accounts["acc-growth"] = sdk.AccountSummary{ID: "acc-growth", Name: "Growth", BrokerageID: "brk-erste", Brokerage: "Erste"}
	b.accounts["acc-bonds"] = sdk.AccountSummary{ID: "acc-bonds", Name: "Bonds", BrokerageID: "brk-kincstar", Brokerage: "Kincstár"}
	marked(t, m, b, accMain, "2021", extensionNewContract, extendedNo, "yes")
	marked(t, m, b, accKincstar, "2018", extensionNewContract, extendedNo, "yes")
	marked(t, m, b, accKincstar, "2022", extensionAutomatic, extendedPart, "yes")
	for _, c := range []struct {
		account, year string
		want          Mark
	}{
		{accSide, "2024", Mark{ExtensionAtYear3: extensionNewContract, ExtendedAtYear3: extendedNo, SignedBy2024: true}},
		{"acc-growth", "2025", Mark{ExtensionAtYear3: extensionNewContract, ExtendedAtYear3: extendedNo}},
		{"acc-bonds", "2025", Mark{ExtensionAtYear3: extensionAutomatic, ExtendedAtYear3: extendedWhole}},
	} {
		res := markWith(t, m, b, map[string]string{"accountId": c.account, "collectionYear": c.year})
		if _, ok := res.(sdk.CloseResult); !ok {
			t.Fatalf("%s %s: %#v", c.account, c.year, res)
		}
		c.want.V, c.want.AccountID, c.want.CollectionYear = 1, c.account, c.year
		if got := m.marks()[c.account+"/"+c.year]; !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %s: %+v, want %+v", c.account, c.year, got, c.want)
		}
	}
}

// TestDefaultsLeaveOutATBSZWhoseAccountIsGone: a TBSZ of an account the plugin can no longer read sets no default.
func TestDefaultsLeaveOutATBSZWhoseAccountIsGone(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	b.accounts["acc-gone"] = sdk.AccountSummary{ID: "acc-gone", Name: "Old", BrokerageID: "brk-kincstar", Brokerage: "Kincstár"}
	marked(t, m, b, accKincstar, "2019", extensionAutomatic, extendedWhole, "yes")
	marked(t, m, b, "acc-gone", "2023", extensionNewContract, extendedNo, "yes")
	delete(b.accounts, "acc-gone")
	if _, ok := markWith(t, m, b, map[string]string{"accountId": accKincstar, "collectionYear": "2025"}).(sdk.CloseResult); !ok {
		t.Fatal("not marked")
	}
	if got := m.marks()["acc-kincstar/2025"]; got.ExtensionAtYear3 != extensionAutomatic {
		t.Errorf("%+v", got)
	}
	res := markWith(t, m, b, map[string]string{"accountId": "acc-gone", "collectionYear": "2025"})
	if fe, ok := res.(sdk.FieldErrorsResult); !ok || fe.Fields["accountId"] != "Choose an account." {
		t.Errorf("an account that is gone: %#v", res)
	}
}

// markForm is the view mark called with the values, as the core reads it.
func markForm(t *testing.T, m *memory, b *books, values map[string]string) string {
	t.Helper()
	return strings.Join(shown(reader{t}.view(markView(m, b, sdk.ViewRequest{Values: values}))), "\n")
}

// TestMarkForm: the form asks the account and the collection year, and, once both are given, shows the three settings
// as they start for them (rule 1), calling itself again as the user types so that they follow.
func TestMarkForm(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accKincstar, "2019", extensionNewContract, extendedNo, "yes")
	head := strings.Join([]string{
		"form (live) [Mark] → action mark",
		"  accountId (account) Account = -",
		"  collectionYear (text) Collection year = -",
	}, "\n")
	if got, want := markForm(t, m, b, nil), head+"\nIts settings show once its collection year is given."; got != want {
		t.Errorf("at first:\n%s\nwant\n%s", got, want)
	}
	for _, c := range []struct {
		values map[string]string
		want   string
	}{
		{map[string]string{"accountId": accMain, "collectionYear": "20"}, "\nIts settings show once its collection year is given."},
		{map[string]string{"accountId": accMain, "collectionYear": "2009"}, "\nIts settings show once its collection year is given."},
		{map[string]string{"collectionYear": "2022"}, "\nIts settings show once its collection year is given."},
		{map[string]string{"accountId": accMain, "collectionYear": "2022"}, strings.Join([]string{"\n  group: At year 3",
			"  extensionAtYear3 (select automatic:Automatic,new-contract:Needs a new contract) Extension at year 3 = automatic",
			"  extendedAtYear3 (select whole:Whole,part:In part,no:No) Extended at year 3 = whole",
			"  signedBy2024 (select yes:Yes,no:No) Signed by 31 Dec 2024 = yes",
		}, "\n")},
		{map[string]string{"accountId": accKincstar, "collectionYear": "2025"}, strings.Join([]string{"\n  group: At year 3",
			"  extensionAtYear3 (select automatic:Automatic,new-contract:Needs a new contract) Extension at year 3 = new-contract",
			"  extendedAtYear3 (select whole:Whole,part:In part,no:No) Extended at year 3 = no",
			"  signedBy2024 (select yes:Yes,no:No) Signed by 31 Dec 2024 = no",
		}, "\n")},
		// The extension the form shows, typed or not, starts extended; the extension itself starts by the account.
		{map[string]string{"accountId": accKincstar, "collectionYear": " 2024 ", "extensionAtYear3": extensionAutomatic,
			"extendedAtYear3": extendedNo, "signedBy2024": "no"}, strings.Join([]string{"\n  group: At year 3",
			"  extensionAtYear3 (select automatic:Automatic,new-contract:Needs a new contract) Extension at year 3 = new-contract",
			"  extendedAtYear3 (select whole:Whole,part:In part,no:No) Extended at year 3 = whole",
			// The TBSZ 2019 is five years older, but ends at year 3: it cannot be re-contracted from (rule 9).
			"  signedBy2024 (select yes:Yes,no:No) Signed by 31 Dec 2024 = yes",
		}, "\n")},
	} {
		if got := markForm(t, m, b, c.values); got != head+c.want {
			t.Errorf("with %v:\n%s\nwant\n%s", c.values, got, head+c.want)
		}
	}
}

// TestMarkRefusesASecondTBSZInTheSameAccount: an account holds at most one TBSZ on a day, and a second only as a
// re-contract of the first (rule 1). A TBSZ whose lock periods, from 1 January of its collection year to its last day
// (31 December Y+5, or Y+3 when not extended at year 3), overlap another's of the same account is refused beside its
// year, naming the other; unless it is re-contracted from that one. Another account's TBSZ does not count.
func TestMarkRefusesASecondTBSZInTheSameAccount(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2019", extensionAutomatic, extendedWhole, "yes")    // to 2024-12-31
	marked(t, m, b, accKincstar, "2019", extensionNewContract, extendedNo, "yes") // to 2022-12-31
	marked(t, m, b, accSide, "2021", extensionAutomatic, extendedWhole, "yes")    // another account
	overlaps := func(year string) map[string]string {
		return map[string]string{"collectionYear": "The lock periods overlap those of TBSZ " + year + " of this " +
			"account: an account holds a second TBSZ only as a re-contract of the first."}
	}
	for _, c := range []struct {
		account, year, extended, from string
		want                          map[string]string
	}{
		{accMain, "2022", extendedWhole, "", overlaps("2019")},
		{accMain, "2024", extendedWhole, "", overlaps("2019")},
		{accMain, "2024", extendedWhole, "none", overlaps("2019")},
		{accMain, "2014", extendedWhole, "", overlaps("2019")}, // to 2019-12-31
		{accMain, "2016", extendedNo, "", overlaps("2019")},    // to 2019-12-31
		{accKincstar, "2022", extendedWhole, "", overlaps("2019")},
	} {
		values := map[string]string{"accountId": c.account, "collectionYear": c.year, "extensionAtYear3": extensionAutomatic,
			"extendedAtYear3": c.extended, "signedBy2024": "yes"}
		if c.from != "" {
			values["reContractedFrom"] = c.from
		}
		before := m.marks()
		if res := markWith(t, m, b, values); !reflect.DeepEqual(res, sdk.FieldErrorsResult{Fields: c.want}) {
			t.Errorf("%s %s extended %s: %#v, want %v", c.account, c.year, c.extended, res, c.want)
		}
		if !reflect.DeepEqual(m.marks(), before) {
			t.Errorf("%s %s: kept %v", c.account, c.year, m.marks())
		}
	}
	marked(t, m, b, accMain, "2013", extensionAutomatic, extendedWhole, "yes") // to 2018-12-31
	marked(t, m, b, accKincstar, "2023", extensionAutomatic, extendedWhole, "yes")
	reContract(t, m, b, accMain, "2024", "acc-main/2019")
	res := markWith(t, m, b, map[string]string{"accountId": accMain, "collectionYear": "2025"})
	if want := (sdk.FieldErrorsResult{Fields: overlaps("2024")}); !reflect.DeepEqual(res, want) {
		t.Errorf("a TBSZ 2025 beside the re-contract: %#v", res)
	}
}

// TestMarkFormHoldsFieldGroupOnceKnown: with no heading (the sheet has the title), the form holds the three settings
// in a FieldGroup titled "At year 3" once account and year are given, and no FieldGroup before.
func TestMarkFormHoldsFieldGroupOnceKnown(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	findGroup := func(values map[string]string) (sdk.Node, bool) {
		tree := reader{t}.view(markView(m, b, sdk.ViewRequest{Values: values}))
		if len(tree.Nodes) != 1 || tree.Nodes[0].Type != "Form" {
			t.Fatalf("nodes = %#v, want one Form", tree.Nodes)
		}
		for _, c := range childrenOf(tree.Nodes[0]) {
			if c.Type == "FieldGroup" {
				return c, true
			}
		}
		return sdk.Node{}, false
	}
	if _, ok := findGroup(nil); ok {
		t.Error("a FieldGroup before account and year are given")
	}
	group, ok := findGroup(map[string]string{"accountId": accMain, "collectionYear": "2022"})
	if !ok {
		t.Fatal("no FieldGroup once account and year are given")
	}
	if got := wordsOf(group.Props["title"]); got != "At year 3" {
		t.Errorf("the group's title = %q, want At year 3", got)
	}
	var names []string
	for _, f := range childrenOf(group) {
		name, _ := f.Props["name"].(string)
		names = append(names, name)
	}
	if want := []string{fieldExtension, fieldExtended, fieldSigned}; !reflect.DeepEqual(names, want) {
		t.Errorf("the group's fields = %v, want %v", names, want)
	}
}
