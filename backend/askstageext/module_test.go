package askstageext

import (
	"testing"

	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/sneat-go-core/extension"
)

func TestExtension(t *testing.T) {
	extension.AssertExtension(t, Extension(), extension.Expected{
		ExtID:         const4askstage.ExtensionID,
		HandlersCount: 0,
		DelayersCount: 0,
	})
}
