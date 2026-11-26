package facade4qnastage

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/strongo/logus"
)

// The by-code entry points (docs/slice4-plan.md, section 3). A show is named
// by its public code only: the show record stands on its own (Sheet 1a, R1),
// and the HTTP contract of these routes never carries a Space ID or a show
// ID. A code that names a show in planning is refused by ResolveCode with the
// unknown-code answer, before any of these steps (R5). Each one checks sign-in, then the request's
// form, then resolves the code (ResolveCode, the 60 s memory), then the
// caller's Space roles in the resolved show's Space (the SpaceRoles port),
// and runs the existing step unchanged: its role check before and on every
// attempt, its one-a-second limit and its retry answer.

// SpaceRoles answers a user's roles in a Space: the user record's copy
// (Appendix B, Roles). The host implements it.
type SpaceRoles interface {
	SpaceRoles(ctx context.Context, userID string, spaceID coretypes.SpaceID) ([]string, error)
}

// MaxRequestIDBytes bounds a request ID taken by a by-code entry point.
const MaxRequestIDBytes = 128

// QuestionByCodeRequest names one question of the show a public code names.
type QuestionByCodeRequest struct {
	Code       string
	QuestionID string
	// ClipTag and StillTag: approve's tags of the files the card loaded (V7).
	ClipTag, StillTag string
}

// validQuestionID reports whether id has the form questionID draws: "q_" and
// 18 base62 characters. Any other ID cannot name a question, and checking it
// before any read keeps a malformed ID out of a record key.
func validQuestionID(id string) bool {
	if len(id) != 20 || !strings.HasPrefix(id, "q_") {
		return false
	}
	for _, c := range id[2:] {
		if !strings.ContainsRune(base62, c) {
			return false
		}
	}
	return true
}

func checkQuestionID(id string) error {
	if !validQuestionID(id) {
		return fmt.Errorf("%w: questionID is not a question ID", ErrBadRequest)
	}
	return nil
}

// signedIn refuses a caller without a user ID, before anything is read.
func signedIn(caller Caller) error {
	if caller.UserID == "" {
		return ErrUnauthenticated
	}
	return nil
}

// questionStep runs one question step for the show a code names.
func (f *Facade) questionStep(ctx context.Context, caller Caller, req QuestionByCodeRequest,
	step func(context.Context, Caller, QuestionRequest) (*dbo4qnastage.QuestionDbo, error)) (*dbo4qnastage.QuestionDbo, error) {
	if err := signedIn(caller); err != nil {
		return nil, err
	}
	if err := checkQuestionID(req.QuestionID); err != nil {
		return nil, err
	}
	show, err := f.ResolveCode(ctx, req.Code)
	if err != nil {
		return nil, err
	}
	return step(ctx, caller, QuestionRequest{Show: show, QuestionID: req.QuestionID, ClipTag: req.ClipTag, StillTag: req.StillTag})
}

// ApproveQuestionByCode is T3 for the show a code names.
func (f *Facade) ApproveQuestionByCode(ctx context.Context, caller Caller, req QuestionByCodeRequest) (*dbo4qnastage.QuestionDbo, error) {
	return f.questionStep(ctx, caller, req, f.ApproveQuestion)
}

// RejectQuestionByCode is T4 for the show a code names.
func (f *Facade) RejectQuestionByCode(ctx context.Context, caller Caller, req QuestionByCodeRequest) (*dbo4qnastage.QuestionDbo, error) {
	return f.questionStep(ctx, caller, req, f.RejectQuestion)
}

// HideQuestionByCode is T4b for the show a code names.
func (f *Facade) HideQuestionByCode(ctx context.Context, caller Caller, req QuestionByCodeRequest) (*dbo4qnastage.QuestionDbo, error) {
	return f.questionStep(ctx, caller, req, f.HideQuestion)
}

// PresentQuestionByCode is T5 present for the show a code names.
func (f *Facade) PresentQuestionByCode(ctx context.Context, caller Caller, req QuestionByCodeRequest) (*dbo4qnastage.QuestionDbo, error) {
	return f.questionStep(ctx, caller, req, f.PresentQuestion)
}

// TakeQuestionLiveByCode is an explicit live host action even when the question
// was previously displayed in the scheduled preview. Ordinary Present never
// upgrades a delayed preview or a duplicate into a paid take.
func (f *Facade) TakeQuestionLiveByCode(ctx context.Context, caller Caller, req QuestionByCodeRequest) (*dbo4qnastage.QuestionDbo, error) {
	if !f.questionLiveTakes {
		return nil, ErrInvalidState
	}
	return f.questionStep(ctx, caller, req, func(ctx context.Context, c Caller, q QuestionRequest) (*dbo4qnastage.QuestionDbo, error) {
		recorded, err := f.presentOrFinish(ctx, c, q, true, true)
		if err == nil && recorded.SettlementDue {
			// A repeat of a take that has already settled settles nothing. The
			// take is committed: a settlement failure is not the host's, and
			// recovery (the due marker stays set) settles it later.
			if serr := f.settleTake(ctx, q.Show, q.QuestionID); serr != nil {
				logus.Errorf(ctx, "qnastage: settling the take of %s/%s failed, recovery will retry: %v", q.Show.ShowID, q.QuestionID, serr)
			}
		}
		return recorded, err
	})
}

// FinishQuestionByCode is T5 finish for the show a code names.
func (f *Facade) FinishQuestionByCode(ctx context.Context, caller Caller, req QuestionByCodeRequest) (*dbo4qnastage.QuestionDbo, error) {
	return f.questionStep(ctx, caller, req, f.FinishQuestion)
}

// RemoveOwnQuestionByCode is T4c (the author withdraws or removes their own
// question) for the show a code names. It needs no Space role and reads
// none (a failing roles port never blocks an author): the author check stays
// inside the step's transaction.
func (f *Facade) RemoveOwnQuestionByCode(ctx context.Context, caller Caller, req QuestionByCodeRequest) (*dbo4qnastage.QuestionDbo, error) {
	return f.questionStep(ctx, caller, req, f.RemoveOwnQuestion)
}

// SetSubmissionsByCodeRequest asks T5 pause, reopen or close for the show a
// code names, from the controls revision the asker saw
// (SetSubmissionsRequest.Rev, HostBoardAnswer.Rev).
type SetSubmissionsByCodeRequest struct {
	Code        string
	Rev         int
	Submissions string
}

// SetSubmissionsByCode is T5 pause, reopen and close for the show a code
// names.
func (f *Facade) SetSubmissionsByCode(ctx context.Context, caller Caller, req SetSubmissionsByCodeRequest) (*dbo4qnastage.ControlsDbo, error) {
	if err := signedIn(caller); err != nil {
		return nil, err
	}
	if err := checkSubmissionsChange(req.Rev, req.Submissions); err != nil {
		return nil, err
	}
	show, err := f.ResolveCode(ctx, req.Code)
	if err != nil {
		return nil, err
	}
	return f.SetSubmissions(ctx, caller, SetSubmissionsRequest{Show: show, Rev: req.Rev, Submissions: req.Submissions})
}

// EndShowByCode is T7 for the show a code names. It answers the show's public
// state after the step: "ending" from End until the count, then "ended" (the
// stamp's form, Appendix A).
func (f *Facade) EndShowByCode(ctx context.Context, caller Caller, code string) (string, error) {
	if err := signedIn(caller); err != nil {
		return "", err
	}
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return "", err
	}
	s, err := f.EndShow(ctx, caller, show)
	if err != nil {
		return "", err
	}
	if s.Usage != nil {
		return dbo4qnastage.StampEnded, nil
	}
	return dbo4qnastage.StampEnding, nil
}

// checkSubmitInput checks a typed question's request ID, text and name, in
// the same way T1 does, before the code is looked up: nothing is read for a
// request T1 would refuse.
func checkSubmitInput(req SubmitByCodeRequest) error {
	if req.RequestID == "" || len(req.RequestID) > MaxRequestIDBytes {
		return fmt.Errorf("%w: requestID is 1 to %d bytes", ErrBadRequest, MaxRequestIDBytes)
	}
	_, _, err := questionInput(req.Text, req.DisplayName)
	return err
}

// Staff roles as the host board answers them: an organiser may do what a
// host may, so both are "host".
const (
	StaffRoleHost      = "host"
	StaffRoleModerator = "moderator"
)

// HostBoardQueueMax is how many waiting questions the host board lists.
const HostBoardQueueMax = 50

// WaitingQuestion is one waiting question on the host board: its own text
// and the author's display name, never the author's account.
type WaitingQuestion struct {
	ID          string    `json:"id"`
	Text        string    `json:"text"`
	Name        string    `json:"name"`
	SubmittedAt time.Time `json:"submittedAt"`
	// A waiting video question's card (Sheet V3): both texts open, the
	// clip's seconds and the tags approve sends back.
	Video *WaitingVideo `json:"video,omitempty"`
}

// WaitingVideo is a waiting video question's part of the moderator's card.
type WaitingVideo struct {
	Seconds    int    `json:"seconds"`
	TextSource string `json:"textSource"`
	AIText     string `json:"aiText,omitempty"`
	ClipTag    string `json:"clipTag"`
	StillTag   string `json:"stillTag"`
}

// HostBoardAnswer is the staff board (the host lane's contract,
// docs/slice4-plan.md section 3): the labels and the public fields from one
// moment, the caller's staff role and the waiting queue.
type HostBoardAnswer struct {
	// CanTakeLive is board-wide: the caller may take approved questions live.
	CanTakeLive bool `json:"canTakeLive,omitempty"`
	// CurrentCanTakeLive: the question on air can be taken live now.
	CurrentCanTakeLive bool `json:"currentCanTakeLive,omitempty"`
	CurrentTakenLive   bool `json:"currentTakenLive,omitempty"`
	Labels
	Header      LiveHeader `json:"header"`
	Role        string     `json:"role"`
	State       string     `json:"state"`
	Submissions string     `json:"submissions"`
	Current     string     `json:"current,omitempty"`
	Mode        string     `json:"mode"`
	StampID     string     `json:"stampID"`
	// Rev is the controls revision (controls.rev), for set_submissions to
	// send back. It is not public (Appendix P): it appears here, on the
	// staff-only, never cached board, and in no other answer.
	Rev       int               `json:"rev"`
	Queue     []WaitingQuestion `json:"queue"`
	QueueMore bool              `json:"queueMore,omitempty"`
	AsOf      time.Time         `json:"asOf"`
	// A live video show's timing and mode, and a demo's caps (L35, L36),
	// for the host's countdown and controls.
	LiveAt         *time.Time `json:"liveAt,omitempty"`
	GrantedMinutes int        `json:"grantedMinutes,omitempty"`
	StreamMode     string     `json:"streamMode,omitempty"`
	// VerticalStatus is "failed" once the 9:16 feed stopped while the main
	// stream stays live: the host is told.
	VerticalStatus string `json:"verticalStatus,omitempty"`
	// StreamInstances names the live stream's instances (landscape, and
	// vertical when asked for), so the host's call client can tell the
	// provider's live-streaming events apart (A15).
	StreamInstances              *StreamInstanceIDs `json:"streamInstances,omitempty"`
	StreamLayoutAvailable        bool               `json:"streamLayoutAvailable,omitempty"`
	CurrentStreamLayout          StreamLayoutPreset `json:"currentStreamLayout,omitempty"`
	StreamQuestionFocusAvailable bool               `json:"streamQuestionFocusAvailable,omitempty"`
	Demo                         bool               `json:"demo,omitempty"`
	DemoCaps                     *DemoCaps          `json:"demoCaps,omitempty"`
	// Video: the show's level is video, so the dashboard shows its video
	// controls without reading show_by_code.
	Video bool `json:"video,omitempty"`
	// Watch is a video show's stream.watch, never cached (the public live
	// answer may be up to 5 min old), for Studio's watch-link form; with
	// none set it is left out, which a loaded video answer reads as none.
	Watch []dbo4qnastage.StreamWatch `json:"watch,omitempty"`
	// Visibility is for the host role only: Studio's Public / Unlisted
	// switch (AP-6d), saved by code with set_show_visibility_by_code, which
	// checks the Space's owner or admin itself. show_by_code does not answer
	// an ended show, when question pages matter most.
	Visibility string `json:"visibility,omitempty"`
}

// staffLevelOf answers the caller's staff level on the show: host (an
// organiser counts as host) or moderator; ErrForbidden for anyone else.
func (f *Facade) staffLevelOf(ctx context.Context, show dal4qnastage.ShowRef, caller Caller) (staffLevel, error) {
	err := f.authorize(ctx, show, caller, levelHost)
	if err == nil {
		return levelHost, nil
	}
	if !errors.Is(err, ErrForbidden) {
		return 0, err
	}
	if err := f.authorize(ctx, show, caller, levelModerator); err != nil {
		return 0, err
	}
	return levelModerator, nil
}

// HostBoardByCode is the staff board read for the show a code names (roles:
// moderator or above). It writes nothing. One read-only transaction reads S,
// the stamp, O and the waiting queue (questions with status pending, oldest
// first, by the sheet's index status + submittedAt, Appendix A), so the
// labels and the public fields come from one moment (S5); the header's title
// is the show's (Sheet 1a, M-4) and its start is read through the Happenings
// port outside it, as T6 does. It
// also answers after End, when hiding still works. The state and submissions
// are the stamp's (the public form: "ending" after End), the question on air
// is open's.
func (f *Facade) HostBoardByCode(ctx context.Context, caller Caller, code string) (*HostBoardAnswer, error) {
	if err := signedIn(caller); err != nil {
		return nil, err
	}
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return nil, err
	}
	level, err := f.staffLevelOf(ctx, show, caller)
	if err != nil {
		return nil, err
	}
	answer := &HostBoardAnswer{Role: StaffRoleModerator, Queue: []WaitingQuestion{}}
	if level > levelModerator {
		answer.Role = StaffRoleHost
	}
	s, b, o, c := new(dbo4qnastage.ShowDbo), new(dbo4qnastage.StampDbo), new(dbo4qnastage.OpenDbo), new(dbo4qnastage.ControlsDbo)
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		// A retried attempt answers from its own reads alone.
		*s, *b, *o, *c = dbo4qnastage.ShowDbo{}, dbo4qnastage.StampDbo{}, dbo4qnastage.OpenDbo{}, dbo4qnastage.ControlsDbo{}
		answer.CanTakeLive, answer.CurrentCanTakeLive, answer.CurrentTakenLive, answer.Queue = false, false, false, []WaitingQuestion{}
		answer.AsOf = f.clock()
		if err := mustGet(ctx, tx, record.NewRecordWithData(dal4qnastage.NewShowKey(show), s), ErrShowNotFound); err != nil {
			return err
		}
		if err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewStampKey(s.StampID), b)); err != nil {
			return err
		}
		if err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewOpenKey(show), o)); err != nil {
			return err
		}
		if err := tx.Get(ctx, record.NewRecordWithData(dal4qnastage.NewControlsKey(show), c)); err != nil {
			return err
		}
		if f.questionLiveTakes && f.boostEnrolled(show) && s.State == dbo4qnastage.ShowStateLive && level >= levelHost {
			// A missing host-authority read withholds only the paid action.
			a, roleErr := f.followUpRoles(ctx, tx, show, caller.UserID)
			// Board-wide: the host may take any approved question live.
			answer.CanTakeLive = roleErr == nil && a.host
			if answer.CanTakeLive && o.Current != nil {
				// The question on air alone: its take is offered only while
				// it is presenting with its original text and not yet taken.
				// A failed read withholds this take, never the board's.
				q, _, err := getQuestion(ctx, tx, QuestionRequest{Show: show, QuestionID: *o.Current})
				answer.CurrentTakenLive = err == nil && q.LiveTake != nil
				answer.CurrentCanTakeLive = err == nil && q.LiveTake == nil && q.Status == dbo4qnastage.QuestionPresenting && hasBoostText(q.Text)
			}
		}
		if s.State == dbo4qnastage.ShowStateCancelled {
			return nil // no queue: nothing can be approved or rejected, and no question is listed
		}
		query := dal.NewQueryBuilder(dal.From(dal4qnastage.NewQuestionsRef(show))).
			WhereField(dbo4qnastage.FieldStatus, dal.Equal, dbo4qnastage.QuestionPending).
			OrderBy(dal.AscendingField(dbo4qnastage.FieldSubmittedAt)).
			Limit(HostBoardQueueMax + 1).
			SelectIntoRecord(func() record.Record {
				return record.NewRecordWithIncompleteKey(const4qnastage.QuestionsCollection, reflect.String, new(dbo4qnastage.QuestionDbo))
			})
		records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, query, tx)
		if err != nil {
			return err
		}
		for _, rec := range records {
			q := rec.Data().(*dbo4qnastage.QuestionDbo)
			w := WaitingQuestion{ID: fmt.Sprint(rec.Key().ID), Text: q.Text, Name: q.Author.DisplayName, SubmittedAt: q.SubmittedAt}
			if v := q.Video; v != nil {
				w.Video = &WaitingVideo{Seconds: v.Seconds, TextSource: q.TextSource, AIText: q.AIText, ClipTag: v.ClipTag, StillTag: v.StillTag}
			}
			answer.Queue = append(answer.Queue, w)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(answer.Queue) > HostBoardQueueMax {
		answer.Queue, answer.QueueMore = answer.Queue[:HostBoardQueueMax], true
	}
	answer.Labels = labelsOf(o)
	answer.Rev = c.Rev
	answer.Header.Code, answer.Header.Title, answer.Header.Description = s.Code, s.Title, s.Description
	answer.State, answer.Submissions, answer.Current, answer.Mode, answer.StampID = b.State, b.Submissions, dbo4qnastage.Value(o.Current), b.Mode, s.StampID
	if s.LiveAt != nil && s.LevelKind() == dbo4qnastage.LevelVideo {
		answer.LiveAt, answer.GrantedMinutes, answer.StreamMode = s.LiveAt, s.GrantedMinutes, s.StreamMode()
		if s.Stream != nil {
			answer.VerticalStatus = s.Stream.VerticalStatus
		}
		if s.State == dbo4qnastage.ShowStateLive && s.StreamMode() == dbo4qnastage.StreamModeRTMP {
			answer.StreamInstances = f.streamInstanceIDs(ctx, show, s)
			if setter, ok := f.streamer.(StreamLayoutSetter); ok && answer.Role == StaffRoleHost {
				answer.StreamLayoutAvailable = setter.StreamLayoutAvailable()
				if focus, ok := setter.(StreamQuestionFocusSetter); ok && answer.StreamLayoutAvailable {
					answer.StreamQuestionFocusAvailable = focus.StreamQuestionFocusAvailable()
				}
				if reader, ok := setter.(interface {
					CurrentStreamLayout(dal4qnastage.ShowRef) StreamLayoutPreset
				}); ok && answer.StreamLayoutAvailable {
					answer.CurrentStreamLayout = reader.CurrentStreamLayout(show)
				}
			}
		}
	}
	answer.Demo, answer.DemoCaps, answer.Video = s.IsDemo(), demoCaps(s), s.LevelKind() == dbo4qnastage.LevelVideo
	if answer.Role == StaffRoleHost {
		answer.Visibility = cmp.Or(s.Settings.Visibility, dbo4qnastage.ShowVisibilityUnlisted)
	}
	if answer.Video {
		var watch []dbo4qnastage.StreamWatch
		if s.Stream != nil {
			watch = s.Stream.Watch
		}
		answer.Watch = watch
	}
	if f.happenings != nil && s.State != dbo4qnastage.ShowStateCancelled {
		// A cancelled show has no start, as in live: the calendar is not read.
		brief, err := f.happenings.HappeningBrief(ctx, show.SpaceID, show.ShowID)
		if err != nil {
			return nil, err
		}
		if brief != nil {
			answer.Header.Start = brief.Start
		}
	}
	return answer, nil
}
