package facade4askstage

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
	"github.com/stretchr/testify/require"
)

func TestMyShowParticipationIncludesEvictedQuestionsAndOwnVotes(t *testing.T) {
	e := newEnv(t)
	show := e.createShow()
	ctx := t.Context()
	var ids []string
	for i := 0; i < participationPageSize+2; i++ {
		id := e.submitAs(viewer1, fmt.Sprintf("own-%d", i), fmt.Sprintf("Own question %d", i))
		e.approve(id)
		ids = append(ids, id)
	}
	foreign := e.submitAs(viewer2, "another", "Another person's text")
	e.approve(foreign)
	_, err := e.vote(viewer1, foreign)
	require.NoError(t, err)
	_, err = e.vote(viewer2, ids[0])
	require.NoError(t, err)
	require.Len(t, e.person(viewer1.UserID).Mine, 50)
	_, otherShow := e.createShowWith("other-participation-show")
	other, err := e.f.MyShowParticipationByCode(ctx, viewer1, otherShow.Code, "")
	require.NoError(t, err)
	require.Empty(t, other.Questions)
	require.Empty(t, other.Votes)
	for _, phase := range []string{"running", "counted"} {
		if phase == "counted" {
			e.endShow()
			e.clock.t = e.clock.t.Add(countWait)
			_, err = e.f.CountUsage(ctx, testShow)
			require.NoError(t, err)
		}
		before := e.snapshot()
		first, err := e.f.MyShowParticipationByCode(ctx, viewer1, show.Code, "")
		require.NoError(t, err)
		require.Len(t, first.Questions, participationPageSize)
		require.Equal(t, first.Questions[participationPageSize-1].ID, first.Next)
		require.Equal(t, []string{foreign}, first.Votes)
		require.NotNil(t, first.FirstSeenAt)
		second, err := e.f.MyShowParticipationByCode(ctx, viewer1, show.Code, first.Next)
		require.NoError(t, err)
		require.Len(t, second.Questions, 2)
		require.Empty(t, second.Next)
		var got []string
		for _, q := range append(first.Questions, second.Questions...) {
			got = append(got, q.ID)
			require.Equal(t, e.question(q.ID).Text, q.Text)
			require.Equal(t, "Viewer "+viewer1.UserID, q.DisplayName)
			require.Equal(t, "approved", q.Status)
		}
		slices.Sort(ids)
		require.Equal(t, ids, got)
		noRows, err := e.f.MyShowParticipationByCode(ctx, organiser, show.Code, "")
		require.NoError(t, err)
		require.Empty(t, noRows.Questions)
		require.Empty(t, noRows.Votes)
		require.Nil(t, noRows.FirstSeenAt)
		require.Equal(t, before, e.snapshot())
	}
}

func TestMyShowParticipationRefusals(t *testing.T) {
	e := newEnv(t)
	ctx := t.Context()
	show := e.createShow()
	planned, _, err := e.publisher().CreateShow(ctx, organiser, createReq("participation-private"))
	require.NoError(t, err)
	for _, tc := range []struct {
		who         Caller
		code, after string
		want        error
	}{
		{Caller{}, show.Code, "", ErrUnauthenticated}, {Caller{UserID: "erased"}, show.Code, "", ErrForbidden},
		{viewer1, show.Code, "invalid", ErrBadRequest}, {viewer1, "invalid", "", ErrShowNotFound},
		{viewer1, planned.Code, "", ErrShowNotFound},
	} {
		got, err := e.f.MyShowParticipationByCode(ctx, tc.who, tc.code, tc.after)
		require.ErrorIs(t, err, tc.want)
		require.Nil(t, got)
	}
	q := e.submitAs(viewer1, "private", "Personal text")
	e.clock.tick()
	_, err = e.f.RemoveOwnQuestion(ctx, viewer1, qreq(q))
	require.NoError(t, err)
	got, err := e.f.MyShowParticipationByCode(ctx, viewer1, show.Code, "")
	require.NoError(t, err)
	require.Len(t, got.Questions, 1)
	require.Equal(t, e.question(q).Text, got.Questions[0].Text)
	require.Empty(t, got.Questions[0].DisplayName)
	p := e.person(viewer1.UserID)
	p.Votes["invalid"] = true
	p.Votes[q] = false
	e.setRecord(dal4askstage.NewPersonKey(testShow, viewer1.UserID), p)
	got, err = e.f.MyShowParticipationByCode(ctx, viewer1, show.Code, "")
	require.NoError(t, err)
	require.Empty(t, got.Votes)
}

type participationDB struct {
	dal.TransactionCoordinator
	failQuery bool
}

func (d participationDB) RunReadonlyTransaction(ctx context.Context, run dal.ROTxWorker, options ...dal.TransactionOption) error {
	return d.TransactionCoordinator.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return run(ctx, participationTx{ReadTransaction: tx, d: d})
	}, options...)
}

type participationTx struct {
	dal.ReadTransaction
	d participationDB
}

func (tx participationTx) ExecuteQueryToRecordsReader(ctx context.Context, query dal.Query) (dal.RecordsReader, error) {
	if tx.d.failQuery {
		return nil, errFault
	}
	reader, err := tx.ReadTransaction.ExecuteQueryToRecordsReader(ctx, query)
	if err != nil {
		return nil, err
	}
	return alteredParticipation{RecordsReader: reader}, nil
}

type alteredParticipation struct{ dal.RecordsReader }

func (r alteredParticipation) Next() (record.Record, error) {
	rec, err := r.RecordsReader.Next()
	if err == nil {
		rec.Data().(*dbo4askstage.QuestionDbo).Author.UserID = "somebody-else"
	}
	return rec, err
}

func TestParticipationReadFailureReturnsNoPartialData(t *testing.T) {
	e := newEnv(t)
	show := e.createShow()
	e.submitAs(viewer1, "own", "my record")
	for _, tc := range []struct {
		db   dal.TransactionCoordinator
		want error
	}{
		{&faultyDB{inner: e.db, failAt: 3}, errFault},
		{participationDB{TransactionCoordinator: e.db, failQuery: true}, errFault},
		{participationDB{TransactionCoordinator: e.db}, ErrInvalidState},
	} {
		f := e.facade(tc.db)
		got, err := f.MyShowParticipationByCode(t.Context(), viewer1, show.Code, "")
		require.Nil(t, got)
		require.ErrorIs(t, err, tc.want)
	}
}
