module github.com/sneat-co/qnastage/emulatortest

go 1.27.0

toolchain go1.27.4

// The backend under test, from this checkout.
replace github.com/sneat-co/qnastage/backend => ../backend

// The Firestore client sneat-go runs (sneat-go go.mod): its fork of the
// official client.
replace cloud.google.com/go/firestore => github.com/trakhimenok/google-cloud-go/firestore v1.24.1-sneat.1

require (
	cloud.google.com/go/firestore v1.29.2
	github.com/dal-go/dalgo v0.105.0
	github.com/dal-go/dalgo2firestore v0.11.7
	github.com/dal-go/record v0.1.6-0.20261201094123-a7001b3b931a
	github.com/sneat-co/paymentus/backend v0.103.2-0.20261205135912-61ed290d2e79
	github.com/sneat-co/qnastage/backend v0.0.0-00010101000000-000000000000
	github.com/sneat-co/sneat-core-modules v0.137.2-0.20261205103032-a6c934e649f9
	github.com/sneat-co/sneat-ext-contracts/calendarius v0.29.0
	github.com/sneat-co/sneat-ext-contracts/contactus v0.12.14-0.20261128103951-7adf1035b7e6
	github.com/sneat-co/sneat-go-core v0.88.0
	github.com/stretchr/testify v1.12.1
	github.com/strongo/strongoapp v0.31.75
	google.golang.org/api v0.317.0
	google.golang.org/grpc v1.85.0
)

require (
	cloud.google.com/go v0.123.0 // indirect
	cloud.google.com/go/auth v0.24.3 // indirect
	cloud.google.com/go/auth/oauth2adapt v0.3.1 // indirect
	cloud.google.com/go/compute/metadata v0.10.0 // indirect
	cloud.google.com/go/longrunning v1.5.0 // indirect
	github.com/RoaringBitmap/roaring/v2 v2.32.1 // indirect
	github.com/alexsergivan/transliterator v1.0.1 // indirect
	github.com/bits-and-blooms/bitset v1.29.0 // indirect
	github.com/bots-go-framework/bots-fw-store v0.14.2 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/crediterra/money v0.4.2 // indirect
	github.com/felixge/httpsnoop v1.1.0 // indirect
	github.com/go-logr/logr v1.4.4 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/google/s2a-go v0.1.11 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/googleapis/enterprise-certificate-proxy v0.3.25 // indirect
	github.com/googleapis/gax-go/v2 v2.27.0 // indirect
	github.com/mschoch/smat v0.2.0 // indirect
	github.com/pkg/errors v0.9.1 // indirect
	github.com/rivo/uniseg v0.4.7 // indirect
	github.com/sneat-co/meetingus/backend v0.12.5 // indirect
	github.com/sneat-co/sneat-ext-contracts/media v0.1.2 // indirect
	github.com/sneat-co/sneat-translations v0.11.2 // indirect
	github.com/strongo/analytics v0.2.13 // indirect
	github.com/strongo/decimal v0.2.0 // indirect
	github.com/strongo/delaying v0.2.11 // indirect
	github.com/strongo/i18n v0.8.27 // indirect
	github.com/strongo/logus v0.4.9 // indirect
	github.com/strongo/random v0.0.3 // indirect
	github.com/strongo/slice v0.3.16 // indirect
	github.com/strongo/validation v0.0.19 // indirect
	go.opentelemetry.io/auto/sdk v1.2.1 // indirect
	go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc v0.72.0 // indirect
	go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp v0.72.0 // indirect
	go.opentelemetry.io/otel v1.47.0 // indirect
	go.opentelemetry.io/otel/log v1.47.0 // indirect
	go.opentelemetry.io/otel/metric v1.47.0 // indirect
	go.opentelemetry.io/otel/trace v1.47.0 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/crypto v0.59.0 // indirect
	golang.org/x/net v0.63.0 // indirect
	golang.org/x/oauth2 v0.38.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	golang.org/x/time v0.16.0 // indirect
	google.golang.org/genproto v0.0.0-20261110000943-09e21b237f2c // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20261110000943-09e21b237f2c // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20261118221215-c8830f628b3f // indirect
	google.golang.org/protobuf v1.36.12 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)
