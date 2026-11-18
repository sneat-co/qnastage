# Customer-card HTTP contract

`exchanges.json` is a byte-for-byte copy of `backend/contract4paymentus/testdata/customer_card_exchanges.json` from sneat-co/paymentus at `74e312b905f5e39b50ec640b8c7d0be83a8c69dc`. Its Go test calls the actual TEST HTTP handler with synthetic wallet, quote and operation results. No card processor or credentials are needed.

With both repositories checked out at the matching revisions, run from the AskStage root:

```sh
go -C ../paymentus/backend test -count=1 -run '^TestCustomerCardExchanges$' ./contract4paymentus
cmp ../paymentus/backend/contract4paymentus/testdata/customer_card_exchanges.json backend/api4askstage/testdata/card-provider/exchanges.json
go -C backend test -count=1 -run '^TestContract$' ./api4askstage
```

When the provider contract changes, review its output, update the pinned revision and copy the exchanges. Regenerate the product responses with `go -C backend test -run '^TestContract$' ./api4askstage -update`. The signed-in AskStage router adds its own headers and owns the disabled response. Angular's card API test sends the same methods, queries and bodies, and the mobile component reads the product responses.
