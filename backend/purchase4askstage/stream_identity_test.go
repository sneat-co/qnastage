package purchase4askstage

import (
	"testing"

	d "github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/stretchr/testify/require"
)

func TestStreamIdentity(t *testing.T) {
	recorded := &d.ShowDbo{StampID: "stamp", Stream: &d.ShowStream{ProviderStreamID: new("instance"), Destinations: []d.StreamDestination{{Label: "a"}, {Label: "b"}},
		Mode: d.StreamModeRTMP, DestinationIDs: []string{"ignored"}}}
	id, outputs, ok := streamIdentity(recorded)
	require.True(t, ok)
	require.Equal(t, "instance", id)
	require.Equal(t, []string{"a", "b"}, outputs)

	saved := &d.ShowDbo{StampID: "stamp", Stream: &d.ShowStream{Mode: d.StreamModeRTMP, DestinationIDs: []string{"d7Qa2m"}}}
	id, outputs, ok = streamIdentity(saved)
	require.True(t, ok)
	require.Equal(t, "stamp", id, "the stamp identifies the stream")
	require.Equal(t, []string{"d7Qa2m"}, outputs)

	for name, show := range map[string]*d.ShowDbo{
		"no show":                            nil,
		"no stamp":                           {Stream: &d.ShowStream{Mode: d.StreamModeRTMP, DestinationIDs: []string{"x"}}},
		"no stream":                          {StampID: "stamp"},
		"pasted target":                      {StampID: "stamp", Stream: &d.ShowStream{Mode: d.StreamModeRTMP}},
		"two saved destinations":             {StampID: "stamp", Stream: &d.ShowStream{Mode: d.StreamModeRTMP, DestinationIDs: []string{"x", "y"}}},
		"empty destination ID":               {StampID: "stamp", Stream: &d.ShowStream{Mode: d.StreamModeRTMP, DestinationIDs: []string{""}}},
		"no stream mode recorded":            {StampID: "stamp", Stream: &d.ShowStream{DestinationIDs: []string{"x"}}},
		"streamed nowhere":                   {StampID: "stamp", Stream: &d.ShowStream{Mode: d.StreamModeNone, DestinationIDs: []string{"x"}}},
		"provider without outputs":           {StampID: "stamp", Stream: &d.ShowStream{ProviderStreamID: new("instance")}},
		"empty provider stream":              {StampID: "stamp", Stream: &d.ShowStream{ProviderStreamID: new(""), Destinations: []d.StreamDestination{{Label: "a"}}}},
		"provider and one saved destination": {StampID: "stamp", Stream: &d.ShowStream{ProviderStreamID: new("instance"), Mode: d.StreamModeRTMP, DestinationIDs: []string{"x"}}},
		"outputs and one saved destination":  {StampID: "stamp", Stream: &d.ShowStream{Destinations: []d.StreamDestination{{Label: "a"}, {Label: "b"}}, Mode: d.StreamModeRTMP, DestinationIDs: []string{"x"}}},
	} {
		_, _, ok := streamIdentity(show)
		require.False(t, ok, name)
	}
}
