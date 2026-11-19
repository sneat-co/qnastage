// Copyright 2026 Sneat.app

package api4askstage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/stretchr/testify/require"
	"github.com/strongo/logus"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/sneat-co/askstage/backend/facade4askstage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// The never-log guard (saved stream key proposal 1.5.4): a canary stream key
// sealed into the channel port, pasted, and echoed by every failing port,
// never reaches a response body, a log line (logus or slog), an error text
// or a stored field.
func TestStreamKeyCanaryNeverLeaks(t *testing.T) {
	const canary = "CANARY-k3y-7Qx9-do-not-leak"
	videoLogOnce.Do(func() { logus.AddLogEntryHandler(&videoLogHandler{}) })
	videoLogSink.Lock()
	videoLogSink.Reset()
	videoLogSink.active = true
	videoLogSink.Unlock()
	t.Cleanup(func() { videoLogSink.Lock(); videoLogSink.active = false; videoLogSink.Reset(); videoLogSink.Unlock() })
	var slogged bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&slogged, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	saved := facade4askstage.StreamTarget{URL: "rtmps://saved.invalid/live", Key: canary + "-landscape"}
	portrait := facade4askstage.StreamTarget{URL: "rtmps://saved.invalid/live", Key: canary + "-portrait"}
	leak := errors.New("provider said: rtmps://saved.invalid/live/" + canary)
	var seen []string
	body := func(id, extra string) string {
		return fmt.Sprintf(`{"spaceID":%q,"showID":%q%s}`, spaceID, id, extra)
	}
	const savedPicture = `,"channel":{"platform":"youtube","channelID":"UCa1"},"destinationIDs":["d7Qa2m","dV3r9x"],"vertical":true`
	pasted := fmt.Sprintf(`,"target":{"url":"rtmps://paste.invalid/live","key":%q},"verticalTarget":{"url":"rtmps://paste.invalid/live","key":%q},"vertical":true`, canary+"-a", canary+"-b")
	for _, tc := range []struct {
		name             string
		extra            string
		resolveErr       error
		startErr, stored error
	}{
		{name: "saved vertical", extra: savedPicture},
		{name: "pasted vertical", extra: pasted},
		{name: "port fails", extra: savedPicture, resolveErr: leak},
		{name: "key unreadable", extra: savedPicture, resolveErr: errors.Join(facade4askstage.ErrStreamKeyUnreadable, leak)},
		{name: "stream fails", extra: savedPicture, startErr: leak},
		{name: "vertical fails", extra: savedPicture, startErr: facade4askstage.ErrVerticalStreamFailed},
		{name: "pasted stream fails", extra: pasted, startErr: leak},
	} {
		e, ports, ch, id := channelsEnv(t)
		ch.resolved = facade4askstage.ResolvedChannelStream{Landscape: []facade4askstage.StreamTarget{saved}, Portrait: &portrait}
		ch.resolveErr, ports.startErr = tc.resolveErr, tc.startErr
		ch.listErr = leak
		seen = append(seen, e.do(http.MethodGet, PathStreamChannels+"?spaceID="+string(spaceID), uidOwner, "").Body.String())
		w := e.do(http.MethodPost, PathStartVideoShow, uidOwner, body(id, tc.extra))
		seen = append(seen, tc.name+": "+w.Body.String())
		show, _ := json.Marshal(e.storedShow(id))
		seen = append(seen, string(show), recordJSON(t, e.db, dal4askstage.NewSpaceRecordKey(spaceID)))

		// The facade's own error text, called directly.
		f := facade4askstage.NewFacade(e.db, facade4askstage.Options{Now: e.clock.now, SpaceRoles: ownerRoles{}, ShowEntries: e.cal, Happenings: e.cal,
			UnpaidVideoSpaces: []coretypes.SpaceID{spaceID}, ShowRoom: ports, Streamer: verticalPorts{ports}, StreamChannels: ch})
		_, err := f.StartVideoShow(context.Background(), facade4askstage.Caller{UserID: uidOwner}, facade4askstage.VideoStartRequest{
			ShowRequest: facade4askstage.ShowRequest{SpaceID: spaceID, ShowID: id}, Channel: &facade4askstage.ChannelChoice{Platform: "youtube", ChannelID: "UCa1"},
			DestinationIDs: []string{"d7Qa2m"}})
		if err != nil {
			seen = append(seen, err.Error())
		}
	}
	// Positive control: both sinks capture what is logged, so their
	// silence about the canary means something.
	const control = "canary-sink-control-line"
	logus.Warningf(context.Background(), "%s", control)
	slog.Info(control)
	videoLogSink.Lock()
	logged := videoLogSink.String()
	videoLogSink.Unlock()
	require.Contains(t, logged, control, "logus sink captures")
	require.Contains(t, slogged.String(), control, "slog sink captures")
	seen = append(seen, logged, slogged.String())
	for _, s := range seen {
		require.NotContains(t, s, canary)
	}
	require.Contains(t, strings.Join(seen, "\n"), "stream_key_unreadable", "the scenarios ran")
}

type ownerRoles struct{}

func (ownerRoles) SpaceRoles(context.Context, string, coretypes.SpaceID) ([]string, error) {
	return []string{facade4askstage.SpaceRoleOwner}, nil
}

func recordJSON(t *testing.T, db dal.DB, key *record.Key) string {
	t.Helper()
	var space dbo4askstage.SpaceDbo
	err := db.RunReadonlyTransaction(context.Background(), func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.Get(ctx, record.NewRecordWithData(key, &space))
	})
	if err != nil && !record.IsNotFound(err) {
		t.Fatal(err)
	}
	b, _ := json.Marshal(space)
	return string(b)
}
