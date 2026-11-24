package facade4qnastage

import (
	"context"

	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
)

// The video steps for the show a public code names (bycode.go's rule: sign-in,
// then the request's form, then the code).

// VideoByCodeRequest names the caller's draft in the show a code names.
type VideoByCodeRequest struct {
	UploadID, CheckID string
	Code              string
	RequestID         string
	Text              string
	DisplayName       string
}

func (f *Facade) videoShow(ctx context.Context, caller Caller, req VideoByCodeRequest) (VideoRequest, error) {
	if err := f.videoOn(caller); err != nil {
		return VideoRequest{}, err
	}
	show, err := f.ResolveCode(ctx, req.Code)
	return VideoRequest{Show: show, UploadID: req.UploadID, RequestID: req.RequestID}, err
}

// VideoChooseByCode is V1 for the show a code names.
func (f *Facade) VideoChooseByCode(ctx context.Context, caller Caller, req VideoByCodeRequest) (*ChooseResult, error) {
	v, err := f.videoShow(ctx, caller, req)
	if err != nil {
		return nil, err
	}
	return f.VideoChoose(ctx, caller, v)
}

// VideoDiscardByCode is V1b for the show a code names.
func (f *Facade) VideoDiscardByCode(ctx context.Context, caller Caller, req VideoByCodeRequest) error {
	v, err := f.videoShow(ctx, caller, req)
	if err != nil {
		return err
	}
	return f.VideoDiscard(ctx, caller, v)
}

// VideoCheckByCode is V3 for the show a code names.
func (f *Facade) VideoCheckByCode(ctx context.Context, caller Caller, req VideoByCodeRequest) (*CheckResult, error) {
	v, err := f.videoShow(ctx, caller, req)
	if err != nil {
		return nil, err
	}
	return f.VideoCheck(ctx, caller, v)
}

// VideoSendByCode is V5 for the show a code names.
func (f *Facade) VideoSendByCode(ctx context.Context, caller Caller, req VideoByCodeRequest) (*QuestionResult, error) {
	v, err := f.videoShow(ctx, caller, req)
	if err != nil {
		return nil, err
	}
	return f.VideoSend(ctx, caller, SendVideoRequest{VideoRequest: v, CheckID: req.CheckID, Text: req.Text, DisplayName: req.DisplayName})
}

// RejectAllFromPersonByCode is V9b for the show a code names, named by one
// of the person's questions.
func (f *Facade) RejectAllFromPersonByCode(ctx context.Context, caller Caller, req QuestionByCodeRequest) (int, error) {
	var n int
	_, err := f.questionStep(ctx, caller, req, func(ctx context.Context, caller Caller, r QuestionRequest) (*dbo4qnastage.QuestionDbo, error) {
		var err error
		n, err = f.RejectAllFromPerson(ctx, caller, r)
		return nil, err
	})
	return n, err
}
