package main

import (
	"bytes"
	"encoding/json"
	"log"
	"os"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/sdk"
)

// TestAMarkWithAnUnreadableYearIsSkipped: a stored mark whose collection year is not a year, which the plugin never
// writes, is skipped, and logged: the overview and the account's panel show the account's other TBSZ, and Settings
// say it is no longer marked.
func TestAMarkWithAnUnreadableYearIsSkipped(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2025", extensionAutomatic, extendedWhole, "yes")
	bad, err := json.Marshal(Mark{V: 1, AccountID: accMain, CollectionYear: "20x2", ExtensionAtYear3: extensionAutomatic,
		ExtendedAtYear3: extendedWhole})
	if err != nil {
		t.Fatal(err)
	}
	m.docs[colMarks]["acc-main/20x2"] = bad
	if got, want := overviewOf(t, m, b), strings.Join([]string{
		"# TBSZ (plus Mark an account as TBSZ → view mark sheet=Mark an account as TBSZ)",
		"Market value: 0 HUF | Estimated tax: 0 HUF",
		"# 2025 [Three-year period]",
		"Main | Erste | 0 HUF | Tax 0 HUF → view panel accountId=acc-main collectionYear=2025 page=1",
		"Estimate at ECB-based rates, not tax advice.",
	}, "\n"); got != want {
		t.Errorf("the overview:\n%s\nwant\n%s", got, want)
	}
	if got := panelOf(t, m, b, accMain); len(got) == 0 || got[0] != "# TBSZ 2025 | Three-year period" {
		t.Errorf("the panel: %q", got)
	}
	params := map[string]string{"accountId": accMain, "collectionYear": "20x2"}
	if got := shown(reader{t}.view(settingsOf(m, b, sdk.ViewRequest{Params: params}))); strings.Join(got, "\n") != notMarked {
		t.Errorf("its settings: %q", got)
	}
	if !strings.Contains(logged.String(), `the mark acc-main/20x2 is skipped: its collection year "20x2" is not a year`) {
		t.Errorf("logged %q", logged.String())
	}
}
