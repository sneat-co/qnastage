// Copyright 2026 Sneat.co
package facade4qnastage

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"

	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// The go-live picture (stream picture lane contract, 2026-11-19, section 3;
// videostreaming storage proposal, approved 2026-11-19): a host picks a
// linked channel, its saved destination(s) or pastes one, "Also stream
// vertical", and a background. Channels, keys and custom backgrounds belong
// to the videostreaming module; QnAStage reaches them only through the
// StreamChannels port, which the sneat-go host binds to its facade.

var (
	// ErrChannelNotLinked: the show's Space is not linked to the channel.
	ErrChannelNotLinked = errors.New("qnastage: the channel is not linked to this Space")
	// ErrChannelNotFound: no such channel (or it was deleted).
	ErrChannelNotFound = errors.New("qnastage: the channel was not found")
	// ErrChannelForbidden: the caller may not use the channel (not an owner
	// or admin of a Space it is linked to).
	ErrChannelForbidden = errors.New("qnastage: this channel cannot be used by you")
	// ErrStreamKeyUnreadable: a saved destination is missing or its key could
	// not be opened. The show does not go live.
	ErrStreamKeyUnreadable = errors.New("qnastage: a saved stream key could not be used")
	// ErrVerticalDestinationMissing: "Also stream vertical" without a
	// portrait destination.
	ErrVerticalDestinationMissing = errors.New("qnastage: vertical streaming needs a portrait destination")
	// ErrVerticalStreamFailed is what a ShowStreamer answers, bare (never
	// joined with another error), when only the portrait feed failed and
	// landscape is live. The host maps meetingus's out-of-band
	// OnAir.VerticalStopped to it only then. QnAStage keeps landscape going and
	// records stream.verticalStatus "failed"; any other error, or the sentinel
	// joined with one, is an ordinary failure.
	ErrVerticalStreamFailed = errors.New("qnastage: the vertical stream stopped; the main stream is still live")
	// ErrTooManySpaceChannels: the Space already has MaxSpaceChannels linked.
	ErrTooManySpaceChannels = errors.New("qnastage: the Space has the most linked channels")
)

// StreamChannels is the port to the videostreaming module (bound by the
// sneat-go host to its facade). Both calls check the user is an owner or
// admin of a Space the channel is linked to. Errors are matched with
// errors.Is against ErrChannelNotLinked, ErrChannelNotFound,
// ErrChannelForbidden and ErrStreamKeyUnreadable; anything else is answered as unavailable and never
// shown (it may carry provider text).
type StreamChannels interface {
	SpaceChannels(ctx context.Context, userID, spaceID string) ([]StreamChannel, error)
	// ResolveGoLive opens the keys of r.DestinationIDs (always at least one)
	// and writes the key audit.
	ResolveGoLive(ctx context.Context, r ChannelGoLive) (ResolvedChannelStream, error)
	// ResolveBackground answers a choice's URLs with the same role and
	// linked checks, opening no key and writing no key audit.
	ResolveBackground(ctx context.Context, userID, spaceID, platform, channelID string, choice BackgroundChoice) (StreamBackgroundURLs, error)
}

// ChannelGoLive asks the port for the stream of one go-live: at least one
// DestinationID (a channel without one uses ResolveBackground).
type ChannelGoLive struct {
	UserID, SpaceID, ShowID, Platform, ChannelID string
	DestinationIDs                               []string
	Background                                   BackgroundChoice
}

// BackgroundChoice is exactly one of a preset or a channel background, or
// both empty for the channel's default.
type BackgroundChoice struct {
	Preset       string `json:"preset,omitempty"`
	BackgroundID string `json:"backgroundID,omitempty"`
}

// StreamChannel is one linked channel as the go-live picker shows it.
type StreamChannel struct {
	Platform          string             `json:"platform"`
	ChannelID         string             `json:"channelID"`
	Title             string             `json:"title"`
	Handle            string             `json:"handle,omitempty"`
	VerticalByDefault bool               `json:"verticalByDefault,omitempty"`
	Destinations      []SavedDestination `json:"destinations"`
	Backgrounds       []BackgroundOption `json:"backgrounds"`
	Presets           []BackgroundOption `json:"presets"`
	Default           BackgroundChoice   `json:"default"`
}

// SavedDestination is a saved destination's public view: never key material.
type SavedDestination struct {
	ID          string `json:"id"`
	Orientation string `json:"orientation"`
	Label       string `json:"label,omitempty"`
	KeyLast4    string `json:"keyLast4,omitempty"`
	Platform    string `json:"platform"`
}

// BackgroundOption is a preset or a channel's custom background.
type BackgroundOption struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	LandscapeURL string `json:"landscapeURL"`
	PortraitURL  string `json:"portraitURL"`
	// ThumbURL is a small (320x180) landscape preview for the picker.
	ThumbURL string `json:"thumbURL,omitempty"`
	Preset   bool   `json:"preset,omitempty"`
}

// ResolvedChannelStream is the port's answer: the landscape destinations (at
// most 2), the optional portrait one, the background URLs and the channel's
// handle for the mark.
type ResolvedChannelStream struct {
	Landscape  []StreamTarget
	Portrait   *StreamTarget
	Background StreamBackgroundURLs
	Handle     string
}

// StreamBackgroundURLs are resolved https image URLs; empty = none.
type StreamBackgroundURLs struct {
	Landscape string
	Portrait  string
}

// Destination orientations.
const (
	OrientationLandscape = "landscape"
	OrientationPortrait  = "portrait"
)

// The built-in presets (lane contract section 5), served by qnastage.tv.
// The videostreaming module holds the same list for its channel pages; this
// copy answers a show streamed without a channel.
const (
	DefaultBackgroundPreset = "sunrise-soft"
	presetBaseURL           = "https://qnastage.tv/assets/stream-backgrounds/"
	maxBackgroundURLBytes   = 1024
	maxPickerIDBytes        = 64
	maxGoLiveDestinations   = 3
	maxStreamMarkRunes      = 48
)

var presets = []struct{ ID, Title string }{
	{"sunrise-soft", "Sunrise soft"}, {"peach-haze", "Peach haze"}, {"dawn-linen", "Dawn linen"},
	{"apricot-glow", "Apricot glow"}, {"sand-dune", "Sand dune"}, {"morning-mist", "Morning mist"},
	{"honey-light", "Honey light"}, {"coral-calm", "Coral calm"},
}

// BackgroundPresets lists the 8 built-in backgrounds with their URLs.
func BackgroundPresets() []BackgroundOption {
	out := make([]BackgroundOption, len(presets))
	for i, p := range presets {
		u := presetURLs(p.ID)
		out[i] = BackgroundOption{ID: p.ID, Title: p.Title, LandscapeURL: u.Landscape, PortraitURL: u.Portrait, ThumbURL: presetBaseURL + p.ID + "-thumb.webp", Preset: true}
	}
	return out
}

func presetURLs(id string) StreamBackgroundURLs {
	return StreamBackgroundURLs{Landscape: presetBaseURL + id + "-landscape.png", Portrait: presetBaseURL + id + "-portrait.png"}
}

func knownPreset(id string) bool {
	return slices.ContainsFunc(presets, func(p struct{ ID, Title string }) bool { return p.ID == id })
}

// pickerID accepts an ID the server gave out: 1..64 bytes of [A-Za-z0-9_-].
func pickerID(id string) bool {
	if id == "" || len(id) > maxPickerIDBytes {
		return false
	}
	for _, r := range id {
		if !pickerRune(r) {
			return false
		}
	}
	return true
}

func pickerRune(r rune) bool {
	return r == '-' || r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

func (b BackgroundChoice) validate() error {
	switch {
	case b.Preset != "" && b.BackgroundID != "":
	case b.Preset != "" && !knownPreset(b.Preset):
	case b.BackgroundID != "" && !pickerID(b.BackgroundID):
	default:
		return nil
	}
	return fmt.Errorf("%w: the background is not one of the choices", ErrBadRequest)
}

func (b BackgroundChoice) stored() *dbo4qnastage.StreamBackground {
	if b.Preset == "" && b.BackgroundID == "" {
		return nil
	}
	return &dbo4qnastage.StreamBackground{Preset: b.Preset, BackgroundID: b.BackgroundID}
}

// valid: both URLs empty, or each https with a host and at most 1024 bytes.
func (u StreamBackgroundURLs) valid() bool {
	for _, s := range []string{u.Landscape, u.Portrait} {
		if s == "" {
			continue
		}
		p, err := url.Parse(s)
		if err != nil || p.Scheme != "https" || p.Host == "" || len(s) > maxBackgroundURLBytes {
			return false
		}
	}
	return true
}

// ChannelChoice names the channel a show goes live with.
type ChannelChoice struct {
	Platform  string
	ChannelID string
}

// StreamChannelsAnswer is the go-live picker's data: the Space's linked
// channels and the built-in presets. ChannelsUnavailable says the host has
// no videostreaming module bound, so only paste and presets are offered.
type StreamChannelsAnswer struct {
	Channels            []StreamChannel    `json:"channels"`
	Presets             []BackgroundOption `json:"presets"`
	ChannelsUnavailable bool               `json:"channelsUnavailable,omitempty"`
}

// SpaceStreamChannels answers the go-live picker for the Space's owner and
// admins (everyone else: ErrShowNotFound, as the planning reads).
func (f *Facade) SpaceStreamChannels(ctx context.Context, caller Caller, spaceID coretypes.SpaceID) (*StreamChannelsAnswer, error) {
	if err := checkSpaceID(spaceID); err != nil {
		return nil, err
	}
	if err := f.planner(ctx, caller, spaceID); err != nil {
		return nil, err
	}
	answer := &StreamChannelsAnswer{Channels: []StreamChannel{}, Presets: BackgroundPresets()}
	if f.streamChannels == nil {
		answer.ChannelsUnavailable = true
		return answer, nil
	}
	channels, err := f.streamChannels.SpaceChannels(ctx, caller.UserID, string(spaceID))
	if err != nil {
		return nil, channelPortError(err)
	}
	for _, ch := range channels {
		// Lists answer [] rather than null, so a client can range them.
		ch.Destinations = orEmpty(ch.Destinations)
		ch.Backgrounds, ch.Presets = orEmpty(ch.Backgrounds), orEmpty(ch.Presets)
		answer.Channels = append(answer.Channels, ch)
	}
	return answer, nil
}

// channelPortError keeps the three fixed refusals and hides anything else:
// a port error may carry provider or credential text.
func channelPortError(err error) error {
	for _, known := range []error{ErrChannelNotLinked, ErrChannelNotFound, ErrChannelForbidden, ErrStreamKeyUnreadable} {
		if errors.Is(err, known) {
			return known
		}
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return ErrTryAgain
	}
	return ErrRoomUnavailable
}

// goLivePicture is a go-live's resolved destinations and picture.
type goLivePicture struct {
	target, second, vertical *StreamTarget
	background               StreamBackgroundURLs
	// The show-side record of the choice (IDs only).
	channel        *dbo4qnastage.ShowChannel
	choice         BackgroundChoice
	destinationIDs []string
	wantVertical   bool
	// keep: a live show asked again without a destination; nothing changes.
	keep bool
}

func (r VideoStartRequest) validatePicture() error {
	if err := r.Background.validate(); err != nil {
		return err
	}
	if r.Channel == nil {
		if len(r.DestinationIDs) > 0 || r.Background.BackgroundID != "" {
			return fmt.Errorf("%w: saved destinations and channel backgrounds need a channel", ErrBadRequest)
		}
		return nil
	}
	if r.Channel.Platform == "" || !pickerID(r.Channel.ChannelID) {
		return fmt.Errorf("%w: the channel is not valid", ErrBadRequest)
	}
	if len(r.DestinationIDs) > 0 && (r.Target != nil || r.SecondTarget != nil || r.VerticalTarget != nil) {
		return fmt.Errorf("%w: saved destinations and a pasted target are exclusive", ErrBadRequest)
	}
	if len(r.DestinationIDs) > maxGoLiveDestinations {
		return fmt.Errorf("%w: too many destinations", ErrBadRequest)
	}
	for i, id := range r.DestinationIDs {
		if !pickerID(id) || slices.Contains(r.DestinationIDs[:i], id) {
			return fmt.Errorf("%w: a destination ID is not valid", ErrBadRequest)
		}
	}
	return nil
}

// resolvePicture turns the request into destinations and a picture. It runs
// after the read-only pre-check (every refusable check of the go-live), so a
// key is opened only for a go-live that can happen. Saved destinations go
// through ResolveGoLive (at least one ID); a channel without them (a pasted
// key, or going live without streaming) through ResolveBackground, which
// opens no key. Without a channel, a preset's URLs are local. A live show
// asked again without any destination, or live without a stream, touches
// nothing (L35): no port call, no write.
func (f *Facade) resolvePicture(ctx context.Context, caller Caller, show dal4qnastage.ShowRef, req VideoStartRequest, stored *dbo4qnastage.ShowDbo) (*goLivePicture, error) {
	pic := &goLivePicture{target: req.Target, second: req.SecondTarget, vertical: req.VerticalTarget, choice: req.Background, wantVertical: req.Vertical}
	// A live show without a stream stays so (L35): a destination sent to it
	// opens no key and is not stored.
	if stored.State == dbo4qnastage.ShowStateLive && ((req.Target == nil && len(req.DestinationIDs) == 0) || stored.StreamMode() == dbo4qnastage.StreamModeNone) {
		pic.keep = true
		return pic, nil
	}
	if req.Channel == nil {
		preset := req.Background.Preset
		if preset == "" {
			preset = DefaultBackgroundPreset
		}
		pic.background = presetURLs(preset)
		return pic, pic.checkVertical()
	}
	if f.streamChannels == nil {
		return nil, ErrRoomUnavailable
	}
	handle := ""
	if resolved, err := f.resolveChannel(ctx, caller, show, req, pic); err != nil {
		return nil, err
	} else {
		handle = strings.TrimPrefix(resolved, "@")
	}
	if handle == "" && stored.Channel != nil && (stored.Channel.ChannelID == "" ||
		(stored.Channel.Platform == req.Channel.Platform && stored.Channel.ChannelID == req.Channel.ChannelID)) {
		handle = stored.Channel.Handle // the show's own handle, or the same channel's
	}
	pic.channel = &dbo4qnastage.ShowChannel{Platform: req.Channel.Platform, ChannelID: req.Channel.ChannelID, Handle: handle}
	return pic, pic.checkVertical()
}

// resolveChannel asks the port and fills pic; it answers the channel's handle.
func (f *Facade) resolveChannel(ctx context.Context, caller Caller, show dal4qnastage.ShowRef, req VideoStartRequest, pic *goLivePicture) (string, error) {
	if len(req.DestinationIDs) == 0 {
		bg, err := f.streamChannels.ResolveBackground(ctx, caller.UserID, string(show.SpaceID), req.Channel.Platform, req.Channel.ChannelID, req.Background)
		if err != nil {
			return "", channelPortError(err)
		}
		if !bg.valid() {
			return "", ErrRoomUnavailable // a port that broke its contract
		}
		pic.background = bg
		return "", nil
	}
	resolved, err := f.streamChannels.ResolveGoLive(ctx, ChannelGoLive{
		UserID: caller.UserID, SpaceID: string(show.SpaceID), ShowID: show.ShowID,
		Platform: req.Channel.Platform, ChannelID: req.Channel.ChannelID, DestinationIDs: slices.Clone(req.DestinationIDs), Background: req.Background,
	})
	if err != nil {
		return "", channelPortError(err)
	}
	if len(resolved.Landscape) == 0 || len(resolved.Landscape) > 2 || !resolved.Background.valid() {
		return "", ErrRoomUnavailable // a port that broke its contract
	}
	pic.target, pic.second, pic.vertical = &resolved.Landscape[0], nil, resolved.Portrait
	if len(resolved.Landscape) == 2 {
		pic.second = &resolved.Landscape[1]
	}
	pic.background = resolved.Background
	pic.destinationIDs = slices.Clone(req.DestinationIDs)
	return resolved.Handle, nil
}

// checkVertical keeps the portrait feed only when asked for, and refuses
// the ask without a portrait destination (with any destination at all).
func (p *goLivePicture) checkVertical() error {
	if !p.wantVertical {
		p.vertical = nil
		return nil
	}
	if p.target != nil && p.vertical == nil {
		return ErrVerticalDestinationMissing
	}
	return nil
}

// streamMark is the short centred footer mark (lane contract, at most 48
// runes, one line): "QnAStage.tv/show/{code} @{handle}" while it fits, then
// without the code, then without the handle.
func streamMark(code string, ch *dbo4qnastage.ShowChannel) string {
	handle := ""
	if ch != nil && strings.TrimPrefix(ch.Handle, "@") != "" {
		handle = " @" + strings.TrimPrefix(ch.Handle, "@")
	}
	site := "QnAStage.tv"
	withCode := site
	if code != "" {
		withCode += "/show/" + code
	}
	for _, mark := range []string{withCode + handle, site + handle, withCode} {
		if utf8.RuneCountInString(mark) <= maxStreamMarkRunes {
			return mark
		}
	}
	return site
}

// A streamer opts into a portrait destination, as into simulcast: an older
// host driver must refuse a vertical start before the show goes live.
type verticalCapability interface {
	ValidateVertical(landscape, portrait StreamTarget) error
}

// validateVertical checks a portrait destination against the landscape ones.
func validateVertical(first, second, vertical *StreamTarget, streamer ShowStreamer) error {
	if vertical == nil {
		return nil
	}
	if first == nil {
		return fmt.Errorf("%w: %w", ErrBadRequest, errStreamTarget)
	}
	if err := vertical.Validate(); err != nil {
		return err
	}
	id := vertical.endpointIdentity()
	if id == first.endpointIdentity() || (second != nil && id == second.endpointIdentity()) {
		return fmt.Errorf("%w: %w", ErrBadRequest, errStreamTarget)
	}
	supported, ok := streamer.(verticalCapability)
	if !ok {
		return ErrRoomUnavailable
	}
	return supported.ValidateVertical(*first, *vertical)
}

// showUpdates are the writes of the picture that differ from the stored
// show: the channel (when one was used), stream.vertical, stream.background
// and stream.destinationIDs (IDs only). A first go-live writes the choice; a
// live retry writes only what changed. s is updated to match.
func (p *goLivePicture) showUpdates(s *dbo4qnastage.ShowDbo) []update.Update {
	if p.keep {
		return nil
	}
	if s.Stream == nil {
		s.Stream = &dbo4qnastage.ShowStream{}
	}
	var updates []update.Update
	if p.channel != nil && (s.Channel == nil || *s.Channel != *p.channel) {
		s.Channel = p.channel
		updates = append(updates, set(*p.channel, dbo4qnastage.FieldChannel))
	}
	if vertical := p.vertical != nil; vertical != s.Stream.Vertical {
		s.Stream.Vertical = vertical
		updates = append(updates, set(vertical, dbo4qnastage.FieldStream, dbo4qnastage.FieldVertical))
	}
	if bg := p.choice.stored(); !sameBackground(bg, s.Stream.Background) {
		s.Stream.Background = bg
		var v any
		if bg != nil {
			v = *bg
		}
		updates = append(updates, set(v, dbo4qnastage.FieldStream, dbo4qnastage.FieldBackground))
	}
	if urls := p.background.stored(); !sameBackgroundURLs(urls, s.Stream.BackgroundURLs) {
		s.Stream.BackgroundURLs = urls
		var v any
		if urls != nil {
			v = *urls
		}
		updates = append(updates, set(v, dbo4qnastage.FieldStream, dbo4qnastage.FieldBackgroundURLs))
	}
	if !slices.Equal(p.destinationIDs, s.Stream.DestinationIDs) {
		s.Stream.DestinationIDs = p.destinationIDs
		var v any
		if len(p.destinationIDs) > 0 {
			v = p.destinationIDs
		}
		updates = append(updates, set(v, dbo4qnastage.FieldStream, dbo4qnastage.FieldDestinationIDs))
	}
	return updates
}

func (u StreamBackgroundURLs) stored() *dbo4qnastage.StreamBackgroundURLs {
	if u == (StreamBackgroundURLs{}) {
		return nil
	}
	return &dbo4qnastage.StreamBackgroundURLs{Landscape: u.Landscape, Portrait: u.Portrait}
}

func sameBackgroundURLs(a, b *dbo4qnastage.StreamBackgroundURLs) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

func sameBackground(a, b *dbo4qnastage.StreamBackground) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

// recordVertical keeps the portrait feed's outcome on a live show: a failure
// sets stream.verticalStatus "failed" and verticalFailedAt once; a later
// successful start clears them. It answers the failure's recorded time.
func (f *Facade) recordVertical(ctx context.Context, show dal4qnastage.ShowRef, original *dbo4qnastage.ShowDbo, failed bool) (*time.Time, error) {
	var at *time.Time
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		at = nil
		s, err := readShow(ctx, tx, show)
		if err != nil {
			return err
		}
		if !sameVideoStart(s, original) || s.State != dbo4qnastage.ShowStateLive {
			return nil // ended or replaced meanwhile: nothing to tell
		}
		st := s.Stream
		alreadyFailed := st != nil && st.VerticalStatus == dbo4qnastage.VerticalStatusFailed
		key := dal4qnastage.NewShowKey(show)
		switch {
		case failed && alreadyFailed:
			at = st.VerticalFailedAt
			return nil
		case failed:
			now := f.clock()
			at = &now
			return write(ctx, tx, key, set(dbo4qnastage.VerticalStatusFailed, dbo4qnastage.FieldStream, dbo4qnastage.FieldVerticalStatus),
				set(now, dbo4qnastage.FieldStream, dbo4qnastage.FieldVerticalFailedAt))
		case alreadyFailed:
			return write(ctx, tx, key, set("", dbo4qnastage.FieldStream, dbo4qnastage.FieldVerticalStatus),
				set(nil, dbo4qnastage.FieldStream, dbo4qnastage.FieldVerticalFailedAt))
		}
		return nil
	})
	return at, err
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
