package facade4askstage

import (
	"context"
	"reflect"
	"slices"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// ShowParticipation covers the caller's authored questions in ID order.
// Vote IDs are the caller's own selections, without anyone else's question text.
type ShowParticipation struct {
	DisplayName string                  `json:"displayName,omitempty"`
	FirstSeenAt *time.Time              `json:"firstSeenAt,omitempty"`
	Questions   []ParticipationQuestion `json:"questions"`
	Votes       []string                `json:"votes"`
	Next        string                  `json:"next,omitempty"`
	// Viewer: the caller holds the viewer role on this show, so the page
	// offers Watch (L35). Best effort: an unreadable role answers false.
	Viewer bool `json:"viewer,omitempty"`
	// Guest: the caller is an invited guest of the show (R7.1a).
	Guest bool `json:"guest,omitempty"`
}

// ParticipationQuestion contains only the author’s own submitted content and status.
type ParticipationQuestion struct {
	ID          string    `json:"id"`
	Status      string    `json:"status"`
	Text        string    `json:"text"`
	DisplayName string    `json:"displayName,omitempty"`
	SubmittedAt time.Time `json:"submittedAt"`
}

const participationPageSize = 50

// MyShowParticipationByCode reads the original question records, including ones
// evicted from the bounded my_questions list. Each page and its personal vote
// list come from one snapshot. The caller cannot select another subject.
func (f *Facade) MyShowParticipationByCode(ctx context.Context, caller Caller, code, after string) (*ShowParticipation, error) {
	if caller.UserID == "" {
		return nil, ErrUnauthenticated
	}
	if caller.UserID == "erased" {
		return nil, ErrForbidden
	}
	if after != "" && !validQuestionID(after) {
		return nil, ErrBadRequest
	}
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return nil, err
	}
	var page ShowParticipation
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		person, _, _, err := getPerson(ctx, tx, show, caller.UserID, time.Time{})
		if err != nil {
			return err
		}
		page = ShowParticipation{DisplayName: person.DisplayName, Questions: []ParticipationQuestion{}, Votes: []string{}, Viewer: f.holdsViewer(ctx, tx, show, caller.UserID), Guest: f.holdsShowRole(ctx, tx, show, caller.UserID, ParticipantRoleGuest)}
		if !person.FirstSeenAt.IsZero() {
			page.FirstSeenAt = &person.FirstSeenAt
		}
		for id, voted := range person.Votes {
			if voted && validQuestionID(id) {
				page.Votes = append(page.Votes, id)
			}
		}
		slices.Sort(page.Votes)

		query := dal.NewQueryBuilder(dal.From(dal4askstage.NewQuestionsRef(show))).
			WhereField("author.userID", dal.Equal, caller.UserID).
			OrderBy(dal.Ascending(dal.DocumentID())).Limit(participationPageSize + 1)
		if after != "" {
			query = query.StartAfter(dal.Cursor(after))
		}
		records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, query.SelectIntoRecord(func() record.Record {
			return record.NewRecordWithIncompleteKey(const4askstage.QuestionsCollection, reflect.String, new(dbo4askstage.QuestionDbo))
		}), tx)
		if err != nil {
			return err
		}
		for _, rec := range records {
			q := rec.Data().(*dbo4askstage.QuestionDbo)
			id := rec.Key().ID.(string)
			if !validQuestionID(id) || q.Author.UserID != caller.UserID {
				return ErrInvalidState
			}
			if len(page.Questions) == participationPageSize {
				page.Next = page.Questions[len(page.Questions)-1].ID
				break
			}
			page.Questions = append(page.Questions, ParticipationQuestion{
				ID: id, Status: q.Status, Text: q.Text,
				DisplayName: q.Author.DisplayName, SubmittedAt: q.SubmittedAt,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &page, nil
}
