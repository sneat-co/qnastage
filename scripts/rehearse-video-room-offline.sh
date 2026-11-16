#!/usr/bin/env bash
set -euo pipefail

if [[ $# != 1 ]]; then
  printf 'Usage: bash %s <Meetingus checkout at c9a2165>\n' "$0" >&2
  exit 2
fi

askstage_root=$(git -C "$(dirname "$0")" rev-parse --show-toplevel)
meetingus_root=$(git -C "$1" rev-parse --show-toplevel)
meetingus_head=c9a2165fe35a80a0d38f6bb7789622bec1cbc5d9

if [[ $(git -C "$meetingus_root" rev-parse HEAD) != "$meetingus_head" ]] ||
  [[ -n $(git -C "$meetingus_root" status --porcelain) ]]; then
  printf 'Use a clean Meetingus checkout at %s.\n' "$meetingus_head" >&2
  exit 2
fi

askstage_revisions=(
  5da45fa606b71641a1830fba59945383f25de4ae
  9eb2e384df47750ec0bb520bab40d1c9f28222a6
  e968a8b375b99810edb4b5593970c50bd674c64c
)
for revision in "${askstage_revisions[@]}"; do
  if ! git -C "$askstage_root" merge-base --is-ancestor "$revision" HEAD; then
    printf 'The rehearsal checkout must include AskStage revision %s.\n' "$revision" >&2
    exit 2
  fi
done

export GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off
go_bin=${GO_BIN:-go}
wb_bin=${WB_BIN:-wb}

printf '%s\n' 'AskStage facade rehearsal with test-only room and stream ports'
(
  cd "$askstage_root"
  "$wb_bin" run -- "$go_bin" -C backend test -race -count=1 -v ./facade4askstage ./showclock4askstage \
    -run '^(TestOfflineVideoRoomRehearsal|TestStartVideoShowPortFailures|TestEndVideo(Show|SlowStopPreservesRoomRetime|CleanupFailuresAreIndependent|RetryAfterRoomDeadline|StopDoesNotDependOnRoomPort)|TestCanExtendOnlyDuringLiveGrant|TestHostAbsence)$'
)

printf '%s\n' 'Meetingus stage stream and room policy with in-process provider fakes'
(
  cd "$meetingus_root"
  "$wb_bin" run -- "$go_bin" -C backend test -race -count=1 -v ./pkg/extensions/meetingus/room4meetingus \
    -run '^(TestStartThenSyncSendsOnAirSessions|TestSyncRevokedNeverSent|TestSyncEjectedNeverSent|TestSyncLastPersonOffStopsStream|TestStartWaitsForEarlierStreamToStop|TestSyncStopsOnCancelledContext|TestSyncTruncatedPresence)$'
)
