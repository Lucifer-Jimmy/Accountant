package app

import "github.com/wailsapp/wails/v3/pkg/application"

// EventLedgerChanged is emitted with the affected period ("YYYY-MM") after data
// changes, so open views reload.
const EventLedgerChanged = "ledger:changed"

func init() {
	// Registering the event lets the binding generator produce a typed
	// frontend API for it.
	application.RegisterEvent[string](EventLedgerChanged)
}
