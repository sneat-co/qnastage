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

// paymentusCapabilities are the generic Paymentus capability packages that
// AskStage's payment, purchase and referral packages consume directly
// (plan generic-paymentus, lane C-Q1).
var paymentusCapabilities = map[string]bool{
	paymentus + "capabilities":      true,
	paymentus + "exactlyonce":       true,
	paymentus + "hostedfundingdal":  true,
	paymentus + "hostedteststore":   true,
	paymentus + "moneymodule":       true,
	paymentus + "paymentreversal":   true,
	paymentus + "stripesubs":        true,
	paymentus + "wallets":           true,
	paymentus + "wallets/walletdbo": true,
	paymentus + "stripeevents":      true,
	paymentus + "stripemeta":        true,
}

var paymentusConsumers = map[string]bool{
	"purchase4qnastage": true,
	"founding4qnastage": true,
	"showpurchase":      true,
	"facade4qnastage":   true,
	"api4qnastage":      true,
	"qnastageext":       true,
}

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
	dir := path.Dir(file)
	if paymentusCapabilities[dependency] && paymentusConsumers[dir] {
		return true
	}
	// G7 stripesubs exposes stripeplumbing types directly in its public hook
	// signatures (Approval.Approved() -> stripeplumbing.SubscriptionPrice,
	// SaveCard/UpdateCard -> stripeplumbing.SetupCheckout), and Founding Checkout
	// calls stripeplumbing.CheckoutSession types directly. Allow stripeplumbing
	// in purchase4qnastage and founding4qnastage only, keeping stripeplumbing/internal forbidden.
	if dependency == paymentus+"stripeplumbing" && (dir == "purchase4qnastage" || dir == "founding4qnastage") {
		return true
	}
	// Paymentus's hosted TEST contract takes a provider client and test owner
	// metadata. Only payment/purchase/API tests compose that client with their
	// offline HTTP transport or cross-product wallettopup rig; Go does not compile them into application packages.
	if strings.HasSuffix(file, "_test.go") && paymentusConsumers[dir] {
		return dependency == paymentus+"stripeplumbing" || dependency == paymentus+"stripemeta/stripemetatest" || dependency == paymentus+"wallettopup"
	}
	return false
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
		{"purchase4qnastage/product.go", paymentus + "capabilities", true},
		{"purchase4qnastage/product.go", paymentus + "exactlyonce", true},
		{"purchase4qnastage/product.go", paymentus + "hostedfundingdal", true},
		{"purchase4qnastage/product.go", paymentus + "hostedteststore", true},
		{"purchase4qnastage/product.go", paymentus + "moneymodule", true},
		{"purchase4qnastage/product.go", paymentus + "paymentreversal", true},
		{"purchase4qnastage/product.go", paymentus + "stripesubs", true},
		{"purchase4qnastage/product.go", paymentus + "wallets", true},
		{"purchase4qnastage/product.go", paymentus + "wallets/walletdbo", true},
		{"purchase4qnastage/product.go", paymentus + "stripeevents", true},
		{"purchase4qnastage/product.go", paymentus + "stripemeta", true},
		{"purchase4qnastage/product.go", paymentus + "purchasereturn", false},
		{"purchase4qnastage/product.go", paymentus + "subscriptions", false},
		{"purchase4qnastage/product.go", paymentus + "directcharge", false},
		{"purchase4qnastage/product.go", paymentus + "wallets/walletdal", false},
		{"dbo4qnastage/records.go", paymentus + "capabilities", false},
		{"internal/helper.go", paymentus + "capabilities", false},
		{"api4qnastage/hosted_test.go", paymentus + "stripeplumbing", true},
		{"api4qnastage/hosted_test.go", paymentus + "stripemeta/stripemetatest", true},
		{"purchase4qnastage/product_test.go", paymentus + "stripeplumbing", true},
		{"purchase4qnastage/product_test.go", paymentus + "stripemeta/stripemetatest", true},
		{"api4qnastage/hosted.go", paymentus + "stripeplumbing", false},
		{"api4qnastage/hosted.go", paymentus + "stripemeta/stripemetatest", false},
		{"purchase4qnastage/product.go", paymentus + "stripeplumbing", true},
		{"purchase4qnastage/product.go", paymentus + "stripeplumbing/internal", false},
		{"purchase4qnastage/product.go", paymentus + "wallettopup", false},
		{"purchase4qnastage/founding_integration_test.go", paymentus + "wallettopup", true},
		{"founding4qnastage/checkout.go", paymentus + "capabilities", true},
		{"founding4qnastage/checkout.go", paymentus + "stripeplumbing", true},
		{"founding4qnastage/checkout.go", paymentus + "stripeplumbing/internal", false},
		{"founding4qnastage/checkout.go", paymentus + "wallettopup", false},
		{"purchase4qnastage/product.go", paymentus + "stripemeta/stripemetatest", false},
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
