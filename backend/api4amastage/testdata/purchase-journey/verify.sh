#!/bin/sh
# The published companion revisions are pinned in the AMAStage backend module.
set -eu
cd "$(dirname "$0")/../../.."
wb run -- go test -count=1 -race -v ./api4amastage -run '^(TestOrganizerPaymentJourney|TestNativePurchaseStoreJourney)$'
