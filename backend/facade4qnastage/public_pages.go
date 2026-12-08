package facade4qnastage

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

// Public pages (studio packet qnastage#128, architecture §11–§12): the
// channel link /youtube/@{handle} (A10, R6c), the public show page's meta and
// the public question pages /show/{code}/q/{questionID} (A11, AP-7). All are
// public reads: no sign-in, no writes.

// ChannelHandles resolves a platform handle to its verified channel (AP-6b:
// videostreaming's handles/{handleLower} doc, then the channel record). The
// host binds it to videostreaming.
type ChannelHandles interface {
	ResolveHandle(ctx context.Context, platform, handle string) (ChannelHandle, error)
}

// ChannelHandle is a resolved channel: its immutable ID, current @handle and
// title, and the Spaces linked to it (the channel record's spaceIDs).
type ChannelHandle struct {
	Platform, ChannelID, Handle, Title string
	SpaceIDs                           []string
}

// ErrChannelHandleNotFound answers a handle no verified channel has now: an
// old handle 404s (R6, no legacy redirects). The host maps the port's
// not-found to it.
var ErrChannelHandleNotFound = errors.New("qnastage: no channel has this handle")

// ErrChannelsUnavailable answers when no ChannelHandles port is bound.
var ErrChannelsUnavailable = errors.New("qnastage: channel links are not available")

// ChannelPlatformYouTube is the one platform /…/@{handle} serves (R6;
// /twitch/@name is later).
const ChannelPlatformYouTube = "youtube"

// MaxDispatchSpaces bounds the Spaces the dispatcher queries per hit: the
// most videostreaming links a channel to (const4videostreaming
// MaxLinkedSpaces), so more is a fault and the rest are not read.
const MaxDispatchSpaces = 20

// youTubeHandle is a handle without its "@": YouTube's 3 to 30 letters,
// digits, underscores, hyphens and periods.
var youTubeHandle = regexp.MustCompile(`^[A-Za-z0-9._-]{3,30}$`)

// ChannelAnswer is the channel link's answer: the channel header, and the
// code of its one live public show, if exactly one is live.
type ChannelAnswer struct {
	Platform      string `json:"platform"`
	ChannelID     string `json:"channelID"`
	Handle        string `json:"handle"`
	Title         string `json:"title"`
	LiveCode      string `json:"liveCode,omitempty"`
	LiveAskHandle string `json:"liveAskHandle,omitempty"`
	LiveShowSlug  string `json:"liveShowSlug,omitempty"`
}

// ChannelDispatch resolves /{platform}/@{handle} (R6b): the channel, and
// LiveCode when exactly one public show of the channel is live (found
// through the channel recorded at go-live, show.channel.channelID; AP-6c
// declined, so upcoming shows are not listed). Otherwise the caller shows the
// profile. A malformed handle, another platform and an unknown or stale
// handle answer ErrChannelHandleNotFound.
func (f *Facade) ChannelDispatch(ctx context.Context, platform, handle string) (*ChannelAnswer, error) {
	handle = strings.TrimPrefix(handle, "@")
	if platform != ChannelPlatformYouTube || !youTubeHandle.MatchString(handle) {
		return nil, ErrChannelHandleNotFound
	}
	if f.channelHandles == nil {
		return nil, ErrChannelsUnavailable
	}
	ch, err := f.channelHandles.ResolveHandle(ctx, platform, "@"+handle)
	if err != nil {
		return nil, err
	}
	answer := &ChannelAnswer{Platform: platform, ChannelID: ch.ChannelID, Handle: ch.Handle, Title: ch.Title}
	spaces := ch.SpaceIDs
	if len(spaces) > MaxDispatchSpaces {
		spaces = spaces[:MaxDispatchSpaces]
	}
	type liveMatch struct {
		spaceID coretypes.SpaceID
		code    string
		slug    string
	}
	var matches []liveMatch
	var liveAskHandle string
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		matches = matches[:0] // a retried transaction starts over
		liveAskHandle = ""
		for _, spaceID := range spaces {
			records, err := liveChannelShows(ctx, tx, coretypes.SpaceID(spaceID), ch.ChannelID)
			if err != nil {
				return err
			}
			for _, r := range records {
				sd := r.Data().(*dbo4qnastage.ShowDbo)
				matches = append(matches, liveMatch{spaceID: coretypes.SpaceID(spaceID), code: sd.Code, slug: sd.Slug})
			}
			if len(matches) > 1 { // several live: the profile, whatever the rest hold
				break
			}
		}
		if len(matches) == 1 && matches[0].slug != "" {
			liveAskHandle, _ = readSpaceAskHandle(ctx, tx, matches[0].spaceID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(matches) == 1 {
		answer.LiveCode = matches[0].code
		if liveAskHandle != "" && matches[0].slug != "" {
			answer.LiveAskHandle = liveAskHandle
			answer.LiveShowSlug = matches[0].slug
		}
	}
	return answer, nil
}

// liveChannelShows reads at most 2 of a Space's live public shows streaming
// to channelID: 2 are enough to tell one from several.
func liveChannelShows(ctx context.Context, tx dal.ReadTransaction, spaceID coretypes.SpaceID, channelID string) ([]record.Record, error) {
	query := dal.NewQueryBuilder(dal.From(dal4qnastage.NewShowsRef(spaceID))).
		WhereField(dbo4qnastage.FieldChannel+".channelID", dal.Equal, channelID).
		WhereField(dbo4qnastage.FieldState, dal.Equal, dbo4qnastage.ShowStateLive).
		WhereField("settings.visibility", dal.Equal, dbo4qnastage.ShowVisibilityPublic).
		Limit(2).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(const4qnastage.ShowsCollection, reflect.String, new(dbo4qnastage.ShowDbo))
		})
	return dal.ExecuteQueryAndReadAllToRecords(ctx, query, tx)
}

// visibility is a show's stored visibility; none stored reads as unlisted.
func visibility(s *dbo4qnastage.ShowDbo) string {
	if s.IsPublic() {
		return dbo4qnastage.ShowVisibilityPublic
	}
	return dbo4qnastage.ShowVisibilityUnlisted
}

// PublicShow is the show part of a public page's answer: what the page's
// head shows (title, description, canonical or noindex). It names no
// channel: a show's channel handle can be typed by its organiser (a plan's
// channel, or one copied at go live), so a public page never credits one.
type PublicShow struct {
	Code        string `json:"code"`
	Slug        string `json:"slug,omitempty"`
	AskHandle   string `json:"askHandle,omitempty"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	State       string `json:"state"`
	Visibility  string `json:"visibility"`
}

// PublicPageAnswer is a public page's answer: the show, and on a question
// page the question.
type PublicPageAnswer struct {
	Show     PublicShow      `json:"show"`
	Question *PublicQuestion `json:"question,omitempty"`
}

// PublicQuestion is an aired question of a public show, without its asker
// (AP-7: the name is omitted).
type PublicQuestion struct {
	ID          string        `json:"id"`
	Text        string        `json:"text"`
	Number      int           `json:"number,omitempty"`
	PresentedAt time.Time     `json:"presentedAt"`
	Slug        string        `json:"slug,omitempty"`
	Path        string        `json:"path"`
	Clip        *QuestionClip `json:"clip,omitempty"`
}

// QuestionClip is where the question plays in the show's recording: a
// YouTube video from Start to End seconds (End 0: to the video's end).
type QuestionClip struct {
	Platform string `json:"platform"`
	VideoID  string `json:"videoID"`
	Start    int    `json:"start"`
	End      int    `json:"end,omitempty"`
}

// ClipPadSec is the lead before a question's start and the tail after its
// finish. UNCALIBRATED (QnAStage MVP session ruling, 2026-11-19): spike S8
// (the VOD's offset against our interval start) has not run; calibrate it at
// the next YouTube rehearsal. A measured offset goes in watch.offsetSec.
const ClipPadSec = 5

// PublicPage is a show page's public head data (GET public_page/{code}): any
// show past planning, in the same answer for every visibility; the page is
// noindex unless Visibility is public.
func (f *Facade) PublicPage(ctx context.Context, code string) (*PublicPageAnswer, error) {
	_, s, err := f.readByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	if s.State == dbo4qnastage.ShowStatePlanning {
		return nil, ErrShowNotFound
	}
	return &PublicPageAnswer{Show: publicShow(s)}, nil
}

func publicShow(s *dbo4qnastage.ShowDbo) PublicShow {
	return PublicShow{Code: s.Code, Slug: s.Slug, Title: s.Title, Description: s.Description, State: s.State, Visibility: visibility(s)}
}

func publicShowWithAsk(s *dbo4qnastage.ShowDbo, askHandle string) PublicShow {
	ps := publicShow(s)
	ps.AskHandle = askHandle
	return ps
}

// PublicQuestionPage is a question page's data (GET
// public_page/{code}/q/{questionID}; AP-7): an aired question (presented,
// then presenting or finished, its text not removed) of a public show.
// Anything else, and a malformed question ID, answers ErrQuestionNotFound.
// The ID is matched exactly: question IDs are case-sensitive.
func (f *Facade) PublicQuestionPage(ctx context.Context, code, questionID string) (*PublicPageAnswer, error) {
	if !validQuestionID(questionID) {
		return nil, ErrQuestionNotFound
	}
	show, s, err := f.readByCode(ctx, code)
	if err != nil {
		return nil, err
	}
	return f.publicQuestionForShow(ctx, show, s, questionID, "")
}

func (f *Facade) publicQuestionForShow(ctx context.Context, show dal4qnastage.ShowRef, s *dbo4qnastage.ShowDbo, questionID, askHandle string) (*PublicPageAnswer, error) {
	if s.State == dbo4qnastage.ShowStatePlanning {
		// A plan answers as an unknown code does, to everyone (R5).
		return nil, ErrShowNotFound
	}
	if !s.IsPublic() || s.State == dbo4qnastage.ShowStateCancelled {
		// A cancelled show's page lists no questions (cancel.go), so none
		// has a page of its own either, even one presented before the
		// cancel.
		return nil, ErrQuestionNotFound
	}
	var q dbo4qnastage.QuestionDbo
	var next *time.Time
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		q = dbo4qnastage.QuestionDbo{} // a retried transaction starts over
		if err := mustGet(ctx, tx, record.NewRecordWithData(dal4qnastage.NewQuestionKey(show, questionID), &q), ErrQuestionNotFound); err != nil {
			return err
		}
		if !aired(&q) {
			return ErrQuestionNotFound
		}
		var err error
		next, err = nextPresented(ctx, tx, show, *q.PresentedAt)
		return err
	})
	if err != nil {
		return nil, err
	}
	slug := Slug(q.Text)
	path := QuestionPath(s.Code, questionID, slug)
	if askHandle != "" && s.Slug != "" {
		path = AskQuestionPath(askHandle, s.Slug, questionID, slug)
	}
	pq := &PublicQuestion{ID: questionID, Text: q.Text, PresentedAt: *q.PresentedAt, Slug: slug,
		Path: path, Clip: questionClip(s.Stream, *q.PresentedAt, next, q.FinishedAt)}
	if q.Number != nil {
		pq.Number = *q.Number
	}
	return &PublicPageAnswer{Show: publicShowWithAsk(s, askHandle), Question: pq}, nil
}

// aired reports a question shown on air whose text is public.
func aired(q *dbo4qnastage.QuestionDbo) bool {
	if q.PresentedAt == nil || q.Text == dbo4qnastage.RemovedText {
		return false
	}
	return q.Status == dbo4qnastage.QuestionPresenting || q.Status == dbo4qnastage.QuestionFinished
}

// nextPresented is the earliest presentedAt after at among the show's
// questions, or nil: 1 read.
func nextPresented(ctx context.Context, tx dal.ReadTransaction, show dal4qnastage.ShowRef, at time.Time) (*time.Time, error) {
	query := dal.NewQueryBuilder(dal.From(dal4qnastage.NewQuestionsRef(show))).
		WhereField(dbo4qnastage.FieldPresentedAt, dal.GreaterThen, at).
		OrderBy(dal.AscendingField(dbo4qnastage.FieldPresentedAt)).
		Limit(1).
		SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(const4qnastage.QuestionsCollection, reflect.String, new(dbo4qnastage.QuestionDbo))
		})
	records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, query, tx)
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, nil
	}
	return records[0].Data().(*dbo4qnastage.QuestionDbo).PresentedAt, nil
}

// questionClip is the question's clip (architecture §12): the stream
// interval i holding presentedAt, the youtube watch entry recorded in i, and
//
//	start = floor(presentedAt − intervals[i].start) + offsetSec − ClipPadSec (≥ 0)
//	end   = ceil(next − intervals[i].start) + offsetSec, with next the next
//	        question's presentedAt when it is in the same interval; else
//	        finishedAt + ClipPadSec; else the interval's stop; never past the
//	        stop.
//
// nil without such an entry.
func questionClip(st *dbo4qnastage.ShowStream, presentedAt time.Time, next, finishedAt *time.Time) *QuestionClip {
	if st == nil {
		return nil
	}
	i := intervalAt(st.Intervals, presentedAt)
	if i < 0 {
		return nil
	}
	var w *dbo4qnastage.StreamWatch
	for k := range st.Watch {
		if st.Watch[k].Platform == dbo4qnastage.WatchYouTube && st.Watch[k].Interval == i {
			w = &st.Watch[k]
			break
		}
	}
	if w == nil {
		return nil
	}
	iv := st.Intervals[i]
	clip := &QuestionClip{Platform: dbo4qnastage.WatchYouTube, VideoID: w.VideoID,
		Start: max(0, int(math.Floor(presentedAt.Sub(iv.Start).Seconds()))+w.OffsetSec-ClipPadSec)}
	stop := iv.Stop
	var end *time.Time
	switch {
	case next != nil && (stop == nil || next.Before(*stop)):
		end = next
	case finishedAt != nil:
		e := finishedAt.Add(ClipPadSec * time.Second)
		end = &e
	}
	if stop != nil && (end == nil || end.After(*stop)) {
		end = stop
	}
	if end != nil {
		if e := int(math.Ceil(end.Sub(iv.Start).Seconds())) + w.OffsetSec; e > clip.Start {
			clip.End = e
		}
	}
	return clip
}

// intervalAt is the index of the interval holding t (start ≤ t, before its
// stop or still open), or -1.
func intervalAt(intervals []dbo4qnastage.StreamInterval, t time.Time) int {
	for i, iv := range intervals {
		if !t.Before(iv.Start) && (iv.Stop == nil || t.Before(*iv.Stop)) {
			return i
		}
	}
	return -1
}

// MaxSlugBytes bounds a question page's slug.
const MaxSlugBytes = 80

// Slug is a question's URL slug: lowercase ASCII letters and digits of the
// text, words joined by "-", at most MaxSlugBytes, cut at a word. It is
// ignored when a page is matched (the canonical link carries it), so an
// edited text never breaks a link. "" when the text has no such letters.
func Slug(text string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(text) {
		ok := r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r))
		if !ok {
			dash = b.Len() > 0
			continue
		}
		if dash {
			b.WriteByte('-')
			dash = false
		}
		b.WriteRune(r)
	}
	s := b.String()
	if len(s) > MaxSlugBytes {
		s = s[:MaxSlugBytes]
		if cut := strings.LastIndexByte(s, '-'); cut > 0 {
			s = s[:cut]
		}
		s = strings.TrimSuffix(s, "-")
	}
	return s
}

// QuestionPath is a question page's canonical path.
func QuestionPath(code, questionID, slug string) string {
	p := "/show/" + code + "/q/" + questionID
	if slug != "" {
		p += "/" + slug
	}
	return p
}

// SetShowVisibilityRequest sets a show's settings.visibility (AP-6d).
type SetShowVisibilityRequest struct {
	ShowRequest
	Visibility string
}

// SetShowVisibility lets the Space's owner or an admin opt a show in to
// public, or back to unlisted (AP-6d), in any state but cancelled. One
// transaction reads the show and writes settings.visibility when it changes;
// the answer carries the date as ShowByCode's does (1 more read), so the
// organiser page keeps it. The code memory is not involved: the public pages
// read the show itself.
func (f *Facade) SetShowVisibility(ctx context.Context, caller Caller, req SetShowVisibilityRequest) (*PlannedShow, error) {
	if !dbo4qnastage.ValidVisibility(req.Visibility) {
		return nil, fmt.Errorf("%w: visibility must be %q or %q", ErrBadRequest, dbo4qnastage.ShowVisibilityUnlisted, dbo4qnastage.ShowVisibilityPublic)
	}
	show, err := f.planShow(ctx, caller, req.ShowRequest)
	if err != nil {
		return nil, err
	}
	var s *dbo4qnastage.ShowDbo
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		s = new(dbo4qnastage.ShowDbo) // a retried transaction starts over
		if err := mustGet(ctx, tx, record.NewRecordWithData(dal4qnastage.NewShowKey(show), s), ErrShowNotFound); err != nil {
			return err
		}
		if s.State == dbo4qnastage.ShowStateCancelled {
			return ErrInvalidState
		}
		if s.Settings.Visibility == req.Visibility {
			return nil
		}
		s.Settings.Visibility = req.Visibility
		return write(ctx, tx, dal4qnastage.NewShowKey(show), set(req.Visibility, "settings", "visibility"))
	})
	if err != nil {
		return nil, err
	}
	p := plannedShow(show, s)
	f.withDate(ctx, p)
	return p, nil
}

// SetShowVisibilityByCode is SetShowVisibility for the show a code names, for
// Studio's switch (the staff board never carries the show's IDs). It answers
// the visibility after the step.
func (f *Facade) SetShowVisibilityByCode(ctx context.Context, caller Caller, code, visibility string) (string, error) {
	if err := signedIn(caller); err != nil {
		return "", err
	}
	ref, err := f.ResolveCode(ctx, code)
	if err != nil {
		return "", err
	}
	show, err := f.SetShowVisibility(ctx, caller, SetShowVisibilityRequest{
		ShowRequest: ShowRequest{SpaceID: ref.SpaceID, ShowID: ref.ShowID}, Visibility: visibility})
	if err != nil {
		return "", err
	}
	return show.Visibility, nil
}
