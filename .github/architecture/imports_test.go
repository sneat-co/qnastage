// Package architecture checks dependencies on every backend source file,
// including platform- and build-tag-specific implementations.
package architecture

import (
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const paymentus = "github.com/sneat-co/paymentus/backend/"

// meetingus is the Meetingus backend: only its public contract package may be
// imported (rule:sneat-extension-contract-only-imports, sneat-co/backstage),
// as for Paymentus's contract4paymentus.
const meetingus = "github.com/sneat-co/meetingus/backend/"

var peerBackend = regexp.MustCompile(`^github\.com/sneat-co/([^/]+)/backend(/|$)`)
var extension = regexp.MustCompile(`^ext-[a-z0-9-]+$`)

func allowed(file, dependency string) bool {
	for _, forbidden := range []string{"github.com/sneat-co/sneat-go", "github.com/sneat-co/sneat-bots", "github.com/bots-go-framework"} {
		if dependency == forbidden || strings.HasPrefix(dependency, forbidden+"/") {
			return false
		}
	}
	peer := peerBackend.FindStringSubmatch(dependency)
	if peer == nil || peer[1] == "qnastage" || extension.MatchString(peer[1]) || dependency == paymentus+"contract4paymentus" || dependency == meetingus+"contract4meetingus" {
		return true
	}
	// Paymentus's hosted TEST contract takes a provider client. Only organizer
	// API tests compose that client with their offline HTTP transport. Go does
	// not compile their helpers into application packages.
	return dependency == paymentus+"stripeplumbing" && path.Dir(file) == "api4qnastage" && strings.HasSuffix(file, "_test.go")
}

func checkImports(file string, source []byte) error {
	parsed, err := parser.ParseFile(token.NewFileSet(), file, source, parser.ImportsOnly)
	if err != nil {
		return err
	}
	for _, spec := range parsed.Imports {
		dependency, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			return err
		}
		if !allowed(file, dependency) {
			return fmt.Errorf("%s imports unauthorized implementation %q", file, dependency)
		}
	}
	return nil
}

func TestBackendImports(t *testing.T) {
	backend := os.DirFS("../../backend")
	err := fs.WalkDir(backend, ".", func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(file, ".go") {
			return err
		}
		source, err := fs.ReadFile(backend, file)
		if err != nil {
			return err
		}
		if err := checkImports(file, source); err != nil {
			t.Error(err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCapabilityBoundary(t *testing.T) {
	for _, tc := range []struct {
		file, dependency string
		wantAllowed      bool
	}{
		{"showpurchase/estimate.go", paymentus + "contract4paymentus", true},
		{"api4qnastage/hosted_test.go", paymentus + "stripeplumbing", true},
		{"api4qnastage/hosted.go", paymentus + "stripeplumbing", false},
		{"internal/helper.go", paymentus + "stripeplumbing", false},
		{"internal/helper_test.go", paymentus + "stripeplumbing", false},
		{"api4qnastage/hosted_test.go", paymentus + "stripeplumbing/internal", false},
		{"showpurchase/estimate.go", paymentus + "contract4paymentus/impl", false},
		{"showpurchase/estimate.go", paymentus + "contract4paymentusExtra", false},
		{"facade4qnastage/captions.go", meetingus + "contract4meetingus", true},
		{"facade4qnastage/captions.go", meetingus + "line4meetingus", false},
		{"facade4qnastage/captions.go", meetingus + "contract4meetingus/impl", false},
		{"facade4qnastage/captions.go", meetingus + "room4meetingus", false},
		{"internal/helper.go", "github.com/sneat-co/sneat-go/host", false},
		{"internal/helper_test.go", "github.com/sneat-co/sneat-bots", false},
		{"internal/helper.go", "github.com/bots-go-framework/bots-fw", false},
		{"internal/helper.go", "github.com/sneat-co/sneat-go-core/coretypes", true},
		{"internal/helper.go", "github.com/sneat-co/another/backend/impl", false},
		{"internal/helper.go", "github.com/sneat-co/ext-sample/backend/pkg", true},
	} {
		for _, form := range []string{"import %q", "import alias %q", "import ( _ %q )", "import ( . `%s` )"} {
			source := "package sample\n" + fmt.Sprintf(form, tc.dependency) + "\n"
			err := checkImports(tc.file, []byte(source))
			if (err == nil) != tc.wantAllowed {
				t.Errorf("%s: %s: %v", tc.file, source, err)
			}
		}
	}
}
