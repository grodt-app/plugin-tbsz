// Command plugin-tbsz is the Grodt plugin tbsz: Hungarian long-term investment accounts (tartós befektetési számla).
// It marks an account as a TBSZ and follows its lock periods, locked sum, lock yield and the tax if broken today, by
// the plugin's rules.
package main

import "github.com/grodt-app/grodt/sdk"

// The views and actions, as the manifest and the views' targets name them; the parameters that name a TBSZ; and the
// fields of its settings.
const (
	panelView      = "panel"    // the Account panel
	overviewView   = "overview" // the navigation entry "TBSZ"
	markViewName   = "mark"
	markActionName = "mark"
	settingsView   = "settings"
	saveAction     = "save-settings"
	removeAction   = "remove"

	paramAccount = "accountId"
	paramYear    = "collectionYear"

	fieldExtension = "extensionAtYear3"
	fieldExtended  = "extendedAtYear3"
	fieldSigned    = "signedBy2024"
	fieldReFrom    = "reContractedFrom"
)

// views are the plugin's views, by name, each given the owner's storage and ledger.
var views = map[string]func(store, ledger, sdk.ViewRequest) (sdk.View, error){
	overviewView: overview,
	panelView:    panel,
	markViewName: markView,
	settingsView: settingsOf,
}

// actions are the plugin's actions, by name.
var actions = map[string]func(store, ledger, sdk.ActionRequest) (sdk.ActionResult, error){
	markActionName: markAction,
	saveAction:     saveSettings,
	removeAction:   remove,
}

func main() {
	sdk.Serve(register)
}

// register registers the plugin's views and actions.
func register(p *sdk.Plugin) {
	for name, view := range views {
		p.View(name, func(c *sdk.Call, req sdk.ViewRequest) (sdk.View, error) {
			return view(callStore{c}, callLedger{c}, req)
		})
	}
	for name, action := range actions {
		p.Action(name, func(c *sdk.Call, req sdk.ActionRequest) (sdk.ActionResult, error) {
			return action(callStore{c}, callLedger{c}, req)
		})
	}
}
