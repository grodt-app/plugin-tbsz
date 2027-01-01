package main

import (
	"os"
	"testing"

	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/manifest"
)

func TestManifest(t *testing.T) {
	b, err := os.ReadFile("manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := manifest.Read("tbsz", b)
	if err != nil {
		t.Fatal(err)
	}
	if m.ID != "tbsz" || m.Name != "TBSZ" {
		t.Errorf("id %q, name %q", m.ID, m.Name)
	}
	if c, ok := m.Collections[colMarks]; !ok || c.Shared != nil && *c.Shared ||
		c.Indexed["accountId"] != "string" || c.Indexed["collectionYear"] != "string" || len(c.Indexed) != 2 {
		t.Errorf("the collection %s: %+v", colMarks, c)
	}
	if m.AccountPanel == nil || *m.AccountPanel != panelView {
		t.Errorf("the account panel: %v", m.AccountPanel)
	}
	if e, ok := m.Navigation["tbsz"]; !ok || e.Label != "TBSZ" || e.View != overviewView || len(m.Navigation) != 1 {
		t.Errorf("the navigation: %+v", m.Navigation)
	}
	if len(m.Jobs)+len(m.Providers)+len(m.Settings)+len(m.InstrumentKinds)+len(m.MarketDataProviders)+
		len(m.TransactionEntries) != 0 {
		t.Errorf("the manifest asks for more than marks, a panel and an entry: %+v", m)
	}
}

// TestEveryManifestHandlerIsRegistered: the manifest names no handler the plugin does not register, so that sdk.Serve
// starts it.
func TestEveryManifestHandlerIsRegistered(t *testing.T) {
	if err := sdk.Run(register, nil).CheckManifest("."); err != nil {
		t.Fatal(err)
	}
}

// TestEveryTargetIsRegistered: the manifest's views, and every view and action a view leads to, are the plugin's.
func TestEveryTargetIsRegistered(t *testing.T) {
	m, b := newMemory(t), newBooks(t)
	marked(t, m, b, accMain, "2022", extensionAutomatic, extendedWhole, "yes")
	for _, v := range []string{panelView, overviewView} {
		if _, ok := views[v]; !ok {
			t.Errorf("the manifest's view %s is not registered", v)
		}
	}
	params := map[string]string{"accountId": accMain, "collectionYear": "2022"}
	values := map[string]string{"accountId": accMain, "collectionYear": "2022"}
	seen := 0
	for name, view := range views {
		v := reader{t}.view(view(m, b, sdk.ViewRequest{Params: params, Values: values}))
		var targets []sdk.Target
		for _, n := range v.Nodes {
			collectTargets(n, &targets)
		}
		for _, tg := range targets {
			seen++
			if tg.View != nil {
				if _, ok := views[*tg.View]; !ok {
					t.Errorf("%s leads to the view %s, which is not registered", name, *tg.View)
				}
			} else if _, ok := actions[*tg.Action]; !ok {
				t.Errorf("%s leads to the action %s, which is not registered", name, *tg.Action)
			}
		}
	}
	if seen < 6 {
		t.Errorf("only %d targets", seen)
	}
}

// collectTargets gathers every target in a read node's props, at any depth.
func collectTargets(n sdk.Node, out *[]sdk.Target) {
	for _, v := range n.Props {
		collectValue(v, out)
	}
}

func collectValue(v any, out *[]sdk.Target) {
	switch v := v.(type) {
	case sdk.Target:
		*out = append(*out, v)
	case sdk.Node:
		collectTargets(v, out)
	case []sdk.Node:
		for _, c := range v {
			collectTargets(c, out)
		}
	case map[string]any:
		for _, c := range v {
			collectValue(c, out)
		}
	case []map[string]any:
		for _, c := range v {
			for _, e := range c {
				collectValue(e, out)
			}
		}
	}
}
