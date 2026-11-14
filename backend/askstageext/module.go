// Package askstageext is the AskStage.tv extension entry point that a Sneat
// host (sneat-go) wires in. It registers nothing yet: no routes, no delayers.
package askstageext

import (
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/sneat-go-core/extension"
)

// Extension returns the AskStage.tv extension configuration.
func Extension() extension.Config {
	return extension.NewExtension(const4askstage.ExtensionID)
}
