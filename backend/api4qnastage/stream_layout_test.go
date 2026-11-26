package api4qnastage

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	q "github.com/sneat-co/qnastage/backend/facade4qnastage"
	"github.com/stretchr/testify/require"
)

type streamLayoutPorts struct {
	*videoStartPorts
	preset q.StreamLayoutPreset
	err    error
}

func (*streamLayoutPorts) StreamLayoutAvailable() bool { return true }

func (p *streamLayoutPorts) CurrentStreamLayout(dal4qnastage.ShowRef) q.StreamLayoutPreset {
	return p.preset
}

func (p *streamLayoutPorts) SetStreamLayout(_ context.Context, _ dal4qnastage.ShowRef, preset q.StreamLayoutPreset) error {
	p.preset = preset
	return p.err
}

func streamLayoutScenario(t *testing.T) []recorded {
	t.Helper()
	e, video, opts, id, start := videoStartEnv(t)
	port := &streamLayoutPorts{videoStartPorts: video}
	opts.Streamer = port
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, opts)
	e.must(http.MethodPost, PathStartVideoShow, uidOwner, start)
	code := e.storedShow(id).Code
	body := fmt.Sprintf(`{"code":%q,"preset":"speaker-focus"}`, code)
	w := e.must(http.MethodPost, PathSetStreamLayout, uidOwner, body)
	require.Equal(t, q.StreamLayoutSpeaker, port.preset)
	board := e.must(http.MethodGet, strings.ReplaceAll(PathHostBoard, "{code}", code), uidOwner, "")
	require.Equal(t, "speaker-focus", jsonField(t, board.Body.Bytes(), "currentStreamLayout"))
	port.err = q.ErrVerticalStreamFailed
	portrait := e.must(http.MethodPost, PathSetStreamLayout, uidOwner, body)
	require.JSONEq(t, `{"verticalStopped":true}`, portrait.Body.String())
	port.err = q.ErrStreamFailed
	require.Equal(t, http.StatusServiceUnavailable, e.do(http.MethodPost, PathSetStreamLayout, uidOwner, body).Code)
	require.Equal(t, http.StatusForbidden, e.do(http.MethodPost, PathSetStreamLayout, uidViewerA, body).Code)
	return []recorded{{PathSetStreamLayout, w}, {"set_stream_layout_portrait_stopped", portrait}}
}
