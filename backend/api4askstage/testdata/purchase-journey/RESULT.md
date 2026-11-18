# AskStage signed-in purchase and partial-return integration

The fixture sends requests through the organizer HTTP handlers, opens hosted checkout through Paymentus, and delivers a signed TEST webhook twice. Money becomes available only after Paymentus reads the original TEST account, customer, offer, invoice, payment allocation, charge and settlement. The provider is an in-process HTTP transport with a synthetic key. The product uses its normal organizer show lifecycle and the shared Sneat wallet transaction against an isolated DAL database.

| EUR purchase | Delivered | Confirmed wallet credit | Entitlement outcome |
| --- | ---: | ---: | --- |
| Five shows, €75 | 3 | €18 | Two remaining shows retired |
| Ten shows, €110 | 5 | €15 | Five remaining shows retired |
| Weekly, €36 for four weeks | 1 | €17 | Remaining paid period closed |
| Monthly, €96 for one year | 3 | €39 | Remaining paid period closed |
| Five shows, €75 | 4 | €0 | One show stays redeemable |
| Weekly, €36 for four weeks | 2 | €0 | Future releases and auto-renewal preserved |

A separate weekly-plan scenario expires the latest paid period while the provider still renews. The payer can then stop the original subscription and the billing list reflects the acknowledged stop. The test also exercises a three-booking reversal scenario. One live show ends through the sweep, one reserved show cancels manually, and the third reservation releases through the no-start sweep.

## Reproduce

From the AskStage root, use the dependency versions in `backend/go.mod` and run

```sh
GOTOOLCHAIN=local GOPROXY=off backend/api4askstage/testdata/purchase-journey/verify.sh
```

Both journeys now run in the normal Go package suite. The dedicated DAL path persists actual Space purchase documents and show references. With one delivered show the five-show pack credits €56, and a weekly purchase credits €17. Current funding and the provider account use synthetic TEST authorities.

The test checks EUR cents to the original payer, authenticated organizer permissions, a second checkout request, duplicate paid notifications, booking restored on cancellation, duplicate delivery and return, and reserved-show exclusion from returns. A stale quote keeps renewal active. A positive end-now request pins the quoted amount before stopping renewal. If the wallet transaction fails after the stop, retry completes the original quote exactly once. A former Space member can manage their subscription and stop future renewal. Issued shows still unlock through the paid period after stopping only renewal.

The separate Firestore emulator suite also exercises a five-show pack and a weekly period against the host's Firestore DAL driver and the shared wallet transaction. It reads back the original show binding, delivered count, closed purchase, receipt and payer balance after repeating settlement, delivery and refund confirmation. The emulator cases use a synthetic funding authority. Run these from the repository's `emulatortest` directory with a local JDK 21 and the Firebase CLI pinned in CI.

```sh
firebase emulators:exec --only firestore --project demo-askstage \
  'go test -tags emulator -count=1 -v ./...'
```

These runs use synthetic provider evidence and local databases. The credited amounts are shared EUR wallet balances. Production checkout, real Stripe payments and card-network refunds were not exercised.
