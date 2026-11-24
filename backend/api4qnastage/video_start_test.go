// Copyright 2026 Sneat.app

package api4qnastage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/strongo/logus"
)

type videoStartPorts struct {
	videoRoomRehearsal
	closeErr, startErr error
}

func (p *videoStartPorts) SetRoomClose(ctx context.Context, ref dal4qnastage.ShowRef, at time.Time) error {
	_ = p.videoRoomRehearsal.SetRoomClose(ctx, ref, at)
	return p.closeErr
}
func (p *videoStartPorts) StartStream(ctx context.Context, ref dal4qnastage.ShowRef, stream facade4qnastage.VideoStream) error {
	_ = p.videoRoomRehearsal.StartStream(ctx, ref, stream)
	return p.startErr
}

func videoStartEnv(t *testing.T) (*env, *videoStartPorts, facade4qnastage.Options, string, string) {
	t.Helper()
	e := newEnv(t)
	ports := &videoStartPorts{}
	opts := options(e.clock, 3)
	opts.ShowEntries, opts.Happenings = e.cal, e.cal
	opts.ShowRoom, opts.Streamer = ports, ports
	opts.UnpaidVideoSpaces = []coretypes.SpaceID{spaceID}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, opts)
	id, _ := e.plan(uidOwner, "rq-video-start-boundary")
	e.must(http.MethodPost, PathEditShow, uidOwner, levelBody(id, "video"))
	e.must(http.MethodPost, PathSetShowDate, uidOwner, dateBody(id, friSlot))
	e.must(http.MethodPost, PathPublishShow, uidOwner, refBody(id))
	e.noTick = true
	e.clock.t = time.Date(2026, 11, 21, 18, 0, 0, 0, time.UTC)
	body := fmt.Sprintf(`{"spaceID":%q,"showID":%q,"target":{"url":"rtmps://synthetic-secret.invalid/live","key":"synthetic-secret-key"}}`, spaceID, id)
	return e, ports, opts, id, body
}

func TestVideoStartHTTPRefusals(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*facade4qnastage.Options)
		body   func(string) string
		method string
		status int
	}{
		{name: "missing room", mutate: func(o *facade4qnastage.Options) { o.ShowRoom = nil }, status: 503},
		{name: "missing streamer", mutate: func(o *facade4qnastage.Options) { o.Streamer = nil }, status: 503},
		{name: "not pilot", mutate: func(o *facade4qnastage.Options) { o.UnpaidVideoSpaces = nil }, status: 409},
		{name: "second without target", body: func(b string) string { return strings.Replace(b, `"target":`, `"secondTarget":`, 1) }, status: 400},
		{name: "target without key", body: func(b string) string { return strings.Replace(b, `"key":"synthetic-secret-key"`, `"key":""`, 1) }, status: 400},
		{name: "bad scheme", body: func(b string) string { return strings.Replace(b, "rtmps:", "https:", 1) }, status: 400},
		{name: "long key", body: func(b string) string { return strings.Replace(b, "synthetic-secret-key", strings.Repeat("k", 513), 1) }, status: 400},
		{name: "long url", body: func(b string) string { return strings.Replace(b, "/live", "/"+strings.Repeat("x", 513), 1) }, status: 400},
		{name: "duplicate key", body: func(b string) string { return strings.Replace(b, `"key":`, `"key":"duplicate","key":`, 1) }, status: 400},
		{name: "wrong case", body: func(b string) string { return strings.Replace(b, `"key":`, `"Key":`, 1) }, status: 400},
		{name: "unknown field", body: func(b string) string { return strings.Replace(b, `"target":`, `"role":"owner","target":`, 1) }, status: 400},
		{name: "too large", body: func(b string) string { return b + strings.Repeat(" ", int(MaxBodyBytes)) }, status: 413},
		{name: "wrong method", method: http.MethodGet, status: 405},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, ports, opts, id, body := videoStartEnv(t)
			before, _ := json.Marshal(e.storedShow(id))
			if tc.mutate != nil {
				tc.mutate(&opts)
			}
			e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, opts)
			if tc.body != nil {
				body = tc.body(body)
			}
			method := tc.method
			if method == "" {
				method = http.MethodPost
			}
			w := e.do(method, PathStartVideoShow, uidOwner, body)
			if w.Code != tc.status {
				t.Fatalf("status=%d, want %d", w.Code, tc.status)
			}
			if w.Header().Get("Cache-Control") != "private, no-store" || w.Header().Get("CDN-Cache-Control") != "" {
				t.Fatal("refusal cache policy")
			}
			after, _ := json.Marshal(e.storedShow(id))
			if !bytes.Equal(before, after) || len(ports.closes) != 0 || len(ports.starts) != 0 {
				t.Fatal("refusal wrote or reached provider port")
			}
			if strings.Contains(w.Body.String(), "synthetic-secret") {
				t.Fatal("secret in response")
			}
		})
	}
}

// A process-wide logus sink is registered once; inactive tests retain no data.
var videoLogSink struct {
	sync.Mutex
	active bool
	bytes.Buffer
}
var videoLogOnce sync.Once

type videoLogHandler struct{}

func (*videoLogHandler) Log(_ context.Context, entry logus.LogEntry) error {
	videoLogSink.Lock()
	defer videoLogSink.Unlock()
	if videoLogSink.active {
		fmt.Fprintf(&videoLogSink.Buffer, entry.MessageFormat, entry.MessageArgs...)
	}
	return nil
}

func TestVideoStartHTTPPortFailureAndRetry(t *testing.T) {
	videoLogOnce.Do(func() { logus.AddLogEntryHandler(&videoLogHandler{}) })
	videoLogSink.Lock()
	videoLogSink.Reset()
	videoLogSink.active = true
	videoLogSink.Unlock()
	t.Cleanup(func() { videoLogSink.Lock(); videoLogSink.active = false; videoLogSink.Reset(); videoLogSink.Unlock() })
	e, ports, _, id, body := videoStartEnv(t)
	ports.closeErr = errors.New("rtmps://synthetic-secret.invalid/live synthetic-secret-key")
	w := e.do(http.MethodPost, PathStartVideoShow, uidOwner, body)
	if w.Code != 503 || strings.Contains(w.Body.String(), "synthetic-secret") {
		t.Fatal("unsafe room failure response")
	}
	liveAt := *e.storedShow(id).LiveAt
	if len(ports.starts) != 0 {
		t.Fatal("stream started after failed retime")
	}
	ports.closeErr = nil
	ports.startErr = errors.New("synthetic-secret-key")
	w = e.do(http.MethodPost, PathStartVideoShow, uidOwner, body)
	if w.Code != 503 || strings.Contains(w.Body.String(), "synthetic-secret") {
		t.Fatal("unsafe stream failure response")
	}
	if e.storedShow(id).Stream.LastError != facade4qnastage.StreamErrorStart {
		t.Fatal("existing stream failure state missing")
	}
	ports.startErr = nil
	e.clock.t = e.clock.t.Add(time.Minute)
	w = e.must(http.MethodPost, PathStartVideoShow, uidOwner, body)
	if !e.storedShow(id).LiveAt.Equal(liveAt) || len(ports.closes) != 3 || len(ports.starts) != 2 {
		t.Fatal("retry changed timing or missed ports")
	}
	if ports.closes[0] != ports.closes[2] || ports.starts[1].Target.Key != "synthetic-secret-key" {
		t.Fatal("retry changed target or deadline")
	}
	if strings.Contains(w.Body.String(), "synthetic-secret") {
		t.Fatal("secret in success response")
	}
	videoLogSink.Lock()
	defer videoLogSink.Unlock()
	if videoLogSink.Len() == 0 {
		t.Fatal("log sink did not observe unavailable handling")
	}
	if strings.Contains(videoLogSink.String(), "synthetic-secret") {
		t.Fatal("destination leaked into log sink")
	}
}

func TestVideoStartHTTPRejectsText(t *testing.T) {
	e, ports, _, id, body := videoStartEnv(t)
	body = strings.Replace(body, fmt.Sprintf(`"showID":%q`, id), fmt.Sprintf(`"showID":%q`, showID), 1)
	w := e.do(http.MethodPost, PathStartVideoShow, uidOwner, body)
	if w.Code != 409 || len(ports.closes) != 0 || len(ports.starts) != 0 || e.storedShow(showID).State != dbo4qnastage.ShowStateScheduled {
		t.Fatal("text show crossed video boundary")
	}
}

func TestVideoStartHTTPRejectsPaid(t *testing.T) {
	e, ports, _, id, body := videoStartEnv(t)
	stored := e.storedShow(id)
	stored.Charge = &dbo4qnastage.ShowCharge{ID: "synthetic-charge", State: "paid"}
	if err := e.db.RunReadwriteTransaction(t.Context(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4qnastage.NewShowKey(dal4qnastage.ShowRef{SpaceID: spaceID, ShowID: id}), stored))
	}); err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(stored)
	w := e.do(http.MethodPost, PathStartVideoShow, uidOwner, body)
	after, _ := json.Marshal(e.storedShow(id))
	if w.Code != 409 || !bytes.Equal(before, after) || len(ports.closes) != 0 || len(ports.starts) != 0 {
		t.Fatal("paid show crossed founder-test boundary")
	}
}

type twoVideoStartPorts struct{ *videoStartPorts }

func (p twoVideoStartPorts) ValidateSimulcast(_, _ facade4qnastage.StreamTarget) error { return nil }

func TestVideoStartWithSecondTarget(t *testing.T) {
	for _, tc := range []struct {
		name, second string
		status       int
		legacy       bool
	}{
		{"two destinations", `{"url":"rtmps://second.example.test/live","key":"second-secret"}`, 200, false},
		{"older host", `{"url":"rtmps://second.example.test/live","key":"second-secret"}`, 503, true},
		{"duplicate destination", `{"url":"rtmps://synthetic-secret.invalid/live/","key":"synthetic-secret-key"}`, 400, false},
		{"case-equivalent endpoint", `{"url":"RTMPS://SYNTHETIC-SECRET.INVALID/live","key":"synthetic-secret-key"}`, 400, false},
		{"incomplete destination", `{"url":"rtmps://second.example.test/live"}`, 400, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, ports, opts, id, body := videoStartEnv(t)
			if !tc.legacy {
				opts.Streamer = twoVideoStartPorts{ports}
			}
			e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, opts)
			body = strings.TrimSuffix(body, "}") + `,"secondTarget":` + tc.second + "}"
			before, _ := json.Marshal(e.storedShow(id))
			res := e.do(http.MethodPost, PathStartVideoShow, uidOwner, body)
			after, _ := json.Marshal(e.storedShow(id))
			if res.Code != tc.status || strings.Contains(res.Body.String(), "second-secret") || strings.Contains(string(after), "second-secret") {
				t.Fatalf("unexpected status or secret exposure, status %d", res.Code)
			}
			if tc.status != 200 {
				if len(ports.starts) != 0 || !bytes.Equal(before, after) {
					t.Fatal("rejected request changed the show or submitted a start")
				}
				return
			}
			if len(ports.starts) != 1 || ports.starts[0].SecondTarget == nil || ports.starts[0].Target.Key != "synthetic-secret-key" || ports.starts[0].SecondTarget.Key != "second-secret" {
				t.Fatal("both destinations must reach a single start")
			}
		})
	}
}

// AC go-live-without-destination over HTTP: target omitted or null.
func TestVideoStartHTTPWithoutTarget(t *testing.T) {
	for _, target := range []string{"", `,"target":null`} {
		e, ports, _, id, _ := videoStartEnv(t)
		w := e.must(http.MethodPost, PathStartVideoShow, uidOwner, fmt.Sprintf(`{"spaceID":%q,"showID":%q%s}`, spaceID, id, target))
		if !strings.Contains(w.Body.String(), `"streamMode":"none"`) || len(ports.starts) != 0 || len(ports.closes) != 1 {
			t.Fatal(w.Body.String(), ports.starts)
		}
		if s := e.storedShow(id); s.Stream == nil || s.Stream.Mode != dbo4qnastage.StreamModeNone {
			t.Fatal(s.Stream)
		}
	}
}
