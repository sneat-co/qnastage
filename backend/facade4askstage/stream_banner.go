// Copyright 2026 Sneat.co
package facade4askstage

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/meetingus/backend/line4meetingus"
	"github.com/sneat-co/meetingus/backend/provider4meetingus"
	"github.com/strongo/logus"

	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// The featured-speaker lower third (studio-show-design A16, AP-3): the
// Studio's host or co-host features one person on the picture now (a host,
// or a guest on stage with broadcast consent "yes") and the live stream
// shows their agreed caption as the banner title (the provider's baseline
// banner); or hides it. Free text is not part
// of A16, so the title always comes from the agreed caption and there is no
// subtitle. Not stored: the featured person is kept in this process only, so
// the Studio's caption list (ShowCaptionsByCode) can hide the banner once
// they leave the stage or withdraw consent; a restarted host resumes
// without it. The banner
// reaches the stream through the StreamCoordinator of the one host instance
// that runs the stream (in-process state; see the backend README).

// MaxBannerTitle bounds the banner title, in grapheme clusters: Meetingus's
// MaxStreamBannerTitleLen (an agreed caption always fits).
const MaxBannerTitle = provider4meetingus.MaxStreamBannerTitleLen

// StreamBanner is the lower third: Visible false hides it. Subtitle is the
// provider's second line; AskStage leaves it empty (A16 has none).
type StreamBanner struct {
	Title    string
	Subtitle string
	Visible  bool
}

// StreamBannerSetter is an optional ShowStreamer capability (the host:
// meetingus StreamLayout.Banner on the running stream's update). The host
// must assert it at compile time (var _ StreamBannerSetter = ...).
type StreamBannerSetter interface {
	SetStreamBanner(ctx context.Context, show dal4askstage.ShowRef, b StreamBanner) error
}

// StreamBannerRequest addresses a show by code: Visible with the UserID of
// the person to feature, or not Visible to hide the banner.
type StreamBannerRequest struct {
	Code    string
	UserID  string
	Visible bool
}

// SetStreamBannerByCode shows the featured person's agreed caption as the
// lower third on a live streaming show, or hides it, for its host or
// co-host. The caller is authorized before the request is checked. The
// person must be on the stream now and have an agreed caption (else
// ErrInvalidState).
func (f *Facade) SetStreamBannerByCode(ctx context.Context, caller Caller, req StreamBannerRequest) error {
	if err := signedIn(caller); err != nil {
		return err
	}
	show, err := f.ResolveCode(ctx, req.Code)
	if err != nil {
		return err
	}
	if level, err := f.staffLevelOf(ctx, show, caller); err != nil {
		return err
	} else if level < levelHost {
		return ErrForbidden
	}
	b := StreamBanner{Visible: req.Visible}
	if req.Visible {
		if b.Title, err = f.featuredTitle(ctx, show, req.UserID); err != nil {
			return err
		}
	} else if req.UserID != "" {
		return fmt.Errorf("%w: hiding the banner names nobody", ErrBadRequest)
	}
	s, err := f.readShowOnly(ctx, show)
	if err != nil {
		return err
	}
	if s.State != dbo4askstage.ShowStateLive || s.LevelKind() != dbo4askstage.LevelVideo || s.StreamMode() != dbo4askstage.StreamModeRTMP {
		return ErrInvalidState
	}
	setter, ok := f.streamer.(StreamBannerSetter)
	if !ok {
		return ErrRoomUnavailable
	}
	if err := setter.SetStreamBanner(ctx, show, b); err != nil {
		return ErrStreamFailed // provider text never leaves
	}
	f.banners.set(show, req.UserID)
	return nil
}

// dropBanner hides the lower third of a person no longer on the stream
// (best effort: on a failure it stays remembered, is logged, and the
// Studio's next caption refresh tries again).
func (f *Facade) dropBanner(ctx context.Context, show dal4askstage.ShowRef, userID string) {
	setter, ok := f.streamer.(StreamBannerSetter)
	if ok {
		if err := setter.SetStreamBanner(ctx, show, StreamBanner{}); err != nil {
			logus.Warningf(ctx, "askstage: hiding the lower third of %s/%s failed, the next refresh retries: %v", show.SpaceID, show.ShowID, err)
			return
		}
	}
	f.banners.clearIf(show, userID)
}

// dropFeatured hides the lower third right away when userID is the person
// it features and has just left the picture (taken off stage, or withdrew
// broadcast consent), so their name never waits for a Studio refresh.
func (f *Facade) dropFeatured(ctx context.Context, show dal4askstage.ShowRef, userID string) {
	f.onStream.forget(show)
	if f.banners.get(show) == userID {
		f.dropBanner(ctx, show, userID)
	}
}

// featuredBanners is the person each show features, in process memory.
type featuredBanners struct {
	mu     sync.Mutex
	byShow map[dal4askstage.ShowRef]string
}

func newFeaturedBanners() *featuredBanners {
	return &featuredBanners{byShow: map[dal4askstage.ShowRef]string{}}
}

func (b *featuredBanners) get(show dal4askstage.ShowRef) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.byShow[show]
}

// set remembers userID, or forgets the show for "" (hidden).
func (b *featuredBanners) set(show dal4askstage.ShowRef, userID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if userID == "" {
		delete(b.byShow, show)
	} else {
		b.byShow[show] = userID
	}
}

func (b *featuredBanners) clearIf(show dal4askstage.ShowRef, userID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.byShow[show] == userID {
		delete(b.byShow, show)
	}
}

// featuredTitle is the banner title for userID: their agreed caption.
func (f *Facade) featuredTitle(ctx context.Context, show dal4askstage.ShowRef, userID string) (string, error) {
	if !callInID.MatchString(userID) {
		return "", fmt.Errorf("%w: userID is not valid", ErrBadRequest)
	}
	if f.captions == nil {
		return "", ErrCaptionsUnavailable
	}
	p, err := f.captionPersonOf(ctx, show, userID)
	if err != nil {
		return "", err
	}
	if !p.onStream {
		return "", fmt.Errorf("%w: only the host or a broadcast guest on stage is featured", ErrInvalidState)
	}
	c, err := f.captions.Get(ctx, show, userID)
	if err != nil {
		return "", captionPortError(err)
	}
	if c.State != CaptionAgreed || !line4meetingus.Valid(c.Agreed, MaxBannerTitle) {
		return "", fmt.Errorf("%w: the person has no agreed caption", ErrInvalidState)
	}
	return c.Agreed, nil
}

// readShowOnly reads the show record in a read-only transaction.
func (f *Facade) readShowOnly(ctx context.Context, show dal4askstage.ShowRef) (*dbo4askstage.ShowDbo, error) {
	s := new(dbo4askstage.ShowDbo)
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		*s = dbo4askstage.ShowDbo{}
		return mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(show), s), ErrShowNotFound)
	})
	return s, err
}

// OnStreamAnswer is on_stream: the agreed captions of the people on the
// live stream's picture now (the host, on-stage guests with broadcast
// consent), for the public show page (A8).
type OnStreamAnswer struct {
	Lines []string `json:"lines"`
}

// OnStreamTTL is how long this process keeps a show's on_stream answer.
const OnStreamTTL = 15 * time.Second

// onStreamCacheMax bounds the shows kept; past it the memory starts over.
const onStreamCacheMax = 1000

type onStreamEntry struct {
	at     time.Time
	answer *OnStreamAnswer
}

// onStreamCache keeps each show's answer OnStreamTTL in process memory, so
// viewers polling a show cost the ports one classification a show.
type onStreamCache struct {
	mu     sync.Mutex
	byShow map[dal4askstage.ShowRef]onStreamEntry
}

func newOnStreamCache() *onStreamCache {
	return &onStreamCache{byShow: map[dal4askstage.ShowRef]onStreamEntry{}}
}

func (c *onStreamCache) get(show dal4askstage.ShowRef, now time.Time) (*OnStreamAnswer, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.byShow[show]
	if !ok || now.Sub(e.at) >= OnStreamTTL || now.Before(e.at) {
		return nil, false
	}
	return e.answer, true
}

// forget drops show's answer: the stage or a consent changed, so the next
// read is fresh (and the CDN's copy is at most its 15 s old).
func (c *onStreamCache) forget(show dal4askstage.ShowRef) {
	if c == nil {
		return // a Facade built without newFacade keeps nothing
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.byShow, show)
}

func (c *onStreamCache) put(show dal4askstage.ShowRef, now time.Time, a *OnStreamAnswer) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.byShow) >= onStreamCacheMax {
		clear(c.byShow)
	}
	c.byShow[show] = onStreamEntry{at: now, answer: a}
}

// OnStreamByCode answers OnStreamAnswer for anyone: nothing unless the show
// is a live video show streaming over RTMP and captions are bound. A caption
// is public once it is on the stream. An answer is kept OnStreamTTL.
func (f *Facade) OnStreamByCode(ctx context.Context, code string) (*OnStreamAnswer, error) {
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return nil, err
	}
	now := f.clock()
	if kept, ok := f.onStream.get(show, now); ok {
		return kept, nil
	}
	answer, err := f.onStreamNow(ctx, show)
	if err != nil {
		return nil, err
	}
	f.onStream.put(show, now, answer)
	return answer, nil
}

func (f *Facade) onStreamNow(ctx context.Context, show dal4askstage.ShowRef) (*OnStreamAnswer, error) {
	answer := &OnStreamAnswer{Lines: []string{}}
	s, err := f.readShowOnly(ctx, show)
	if err != nil {
		return nil, err
	}
	if f.captions == nil || s.State != dbo4askstage.ShowStateLive || s.LevelKind() != dbo4askstage.LevelVideo || s.StreamMode() != dbo4askstage.StreamModeRTMP {
		return answer, nil
	}
	list, err := f.captions.List(ctx, show)
	if err != nil {
		return nil, captionPortError(err)
	}
	var uids []string
	for _, c := range list {
		if storedCaption(c) && c.State == CaptionAgreed && c.Agreed != "" {
			uids = append(uids, c.UserID)
		}
	}
	people, err := f.captionPeople(ctx, show, uids)
	if err != nil {
		return nil, err
	}
	for _, c := range list {
		if people[c.UserID].onStream && c.State == CaptionAgreed {
			answer.Lines = append(answer.Lines, c.Agreed)
		}
	}
	return answer, nil
}
