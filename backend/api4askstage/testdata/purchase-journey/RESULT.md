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

Use this AskStage checkout, Paymentus at commit `389d75cc9efa4f96cd0c40a93ac4e940bccb41f2`, and sneat-core-modules at `a37d7501dbcacb83707413339319b0457a46747b`. The runner uses temporary Go module replacements and an overlay so the published AskStage module keeps its existing dependency graph. With the dependencies in the local Go cache and WB on PATH, run from the AskStage root.

```sh
GOTOOLCHAIN=local GOPROXY=off \
  backend/api4askstage/testdata/purchase-journey/verify.sh \
  /path/to/paymentus/backend /path/to/sneat-core-modules
```

The test checks EUR cents to the original payer, authenticated organizer permissions, a second checkout request, duplicate paid notifications, booking restored on cancellation, duplicate delivery and return, and reserved-show exclusion from returns. A stale quote keeps renewal active. A positive end-now request pins the quoted amount before stopping renewal. If the wallet transaction fails after the stop, retry completes the original quote exactly once. A former Space member can manage their subscription and stop future renewal. Issued shows still unlock through the paid period after stopping only renewal.

The host under test supplies storage, verified checkout admission and delivery evidence. Real Stripe credentials, a durable deployment of these bindings, a card-network refund and a production show are outside this run. Funds shown above go to the shared EUR wallet.
