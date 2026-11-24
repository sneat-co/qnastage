package facade4amastage

import (
	"context"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
)

// BoostQuestionEvidence contains the private original question's editorial history.
// ShowCreatedBy identifies the draft author. Payee selection and financial decisions
// require separate authority. A host may present on a scheduled board, and only
// video shows record LiveAt. PresentedAt alone does not establish a broadcast.
type BoostQuestionEvidence struct {
	LiveTake                  *dbo4amastage.QuestionLiveTake
	Show                      dal4amastage.ShowRef
	QuestionID, ShowCreatedBy string
	ShowState, QuestionStatus string
	ShowLiveAt, ShowEndedAt   *time.Time
	PresentedAt, FinishedAt   *time.Time
	// False for the removal placeholder, including a literal submission of that
	// text. This is not evidence of who requested removal or when.
	HasOriginalText bool
}

// ReadBoostQuestion reads both original records in the consumer's transaction.
// This server-side port has no public route. It returns no author identity,
// question text, moderation details or media, and never reads a public projection.
func ReadBoostQuestion(ctx context.Context, tx dal.ReadTransaction, show dal4amastage.ShowRef, questionID string) (BoostQuestionEvidence, error) {
	var empty BoostQuestionEvidence
	if tx == nil || validateShow(show) != nil || !validShowID(show.ShowID) || !validQuestionID(questionID) {
		return empty, ErrBadRequest
	}
	s, err := getShow(ctx, tx, show)
	if err != nil {
		return empty, err
	}
	if s.Kind != dbo4amastage.ShowKind || strings.TrimSpace(s.CreatedBy) == "" || s.PublishedAt == nil || s.PublishedAt.IsZero() {
		return empty, ErrInvalidState
	}
	switch s.State {
	case dbo4amastage.ShowStateScheduled, dbo4amastage.ShowStateLive, dbo4amastage.ShowStateEnded, dbo4amastage.ShowStateCancelled:
	default:
		return empty, ErrInvalidState
	}
	if (s.State == dbo4amastage.ShowStateEnded) != (s.EndedAt != nil) ||
		s.EndedAt != nil && s.EndedAt.Before(*s.PublishedAt) ||
		s.LiveAt != nil && (s.LiveAt.Before(s.PublishedAt.Truncate(time.Second)) || s.State == dbo4amastage.ShowStateScheduled || s.State == dbo4amastage.ShowStateCancelled || s.EndedAt != nil && s.LiveAt.After(*s.EndedAt)) {
		return empty, ErrInvalidState
	}
	q, _, err := getQuestion(ctx, tx, QuestionRequest{Show: show, QuestionID: questionID})
	if err != nil {
		return empty, err
	}
	if !consistentBoostQuestion(q, s) {
		return empty, ErrInvalidState
	}
	return BoostQuestionEvidence{
		LiveTake: q.LiveTake, Show: show, QuestionID: questionID, ShowCreatedBy: s.CreatedBy, ShowState: s.State, QuestionStatus: q.Status,
		ShowLiveAt: s.LiveAt, ShowEndedAt: s.EndedAt, PresentedAt: q.PresentedAt, FinishedAt: q.FinishedAt,
		HasOriginalText: hasBoostText(q.Text),
	}, nil
}

func hasBoostText(text string) bool {
	return strings.TrimSpace(text) != "" && text != dbo4amastage.RemovedText
}

func consistentBoostQuestion(q *dbo4amastage.QuestionDbo, s *dbo4amastage.ShowDbo) bool {
	if take := q.LiveTake; take != nil && (strings.TrimSpace(take.By) == "" || take.At.IsZero() || q.PresentedAt == nil || take.At.Before(*q.PresentedAt) || (s.State != dbo4amastage.ShowStateLive && s.State != dbo4amastage.ShowStateEnded) || (s.LiveAt != nil && take.At.Before(*s.LiveAt)) || (q.FinishedAt != nil && take.At.After(*q.FinishedAt)) || (s.EndedAt != nil && take.At.After(*s.EndedAt))) {
		return false
	}
	if q.SubmittedAt.Before(*s.PublishedAt) ||
		q.PresentedAt != nil && q.PresentedAt.Before(q.SubmittedAt) ||
		q.FinishedAt != nil && (q.PresentedAt == nil || q.FinishedAt.Before(*q.PresentedAt)) {
		return false
	}
	if end := s.EndedAt; end != nil && (q.SubmittedAt.After(*end) ||
		q.PresentedAt != nil && q.PresentedAt.After(*end) || q.FinishedAt != nil && q.FinishedAt.After(*end)) {
		return false
	}
	switch q.Status {
	case dbo4amastage.QuestionPending, dbo4amastage.QuestionRejected, dbo4amastage.QuestionWithdrawn:
		return q.Number == nil && q.PresentedAt == nil && q.FinishedAt == nil
	}
	if q.Number == nil || *q.Number < 1 {
		return false
	}
	switch q.Status {
	case dbo4amastage.QuestionApproved:
		return q.PresentedAt == nil && q.FinishedAt == nil
	case dbo4amastage.QuestionPresenting:
		return q.PresentedAt != nil && q.FinishedAt == nil
	case dbo4amastage.QuestionFinished:
		return q.FinishedAt != nil
	case dbo4amastage.QuestionHidden:
		// A moderator can hide before, during, or after presentation.
		return true
	default:
		return false
	}
}
