package facade4askstage

// The viewer's video steps (VIDEO_QUESTIONS_SHEET.md, Appendix VT; approved
// 2026-11-16): V1 choose, V1b discard, V3 check (with the AI step V4) and V5
// send. Each writes in one transaction; files are touched only after it
// commits, so a crash leaves only private files, which a later step or the
// sweep deletes.

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/askstage/backend/clipcheck4askstage"
	"github.com/sneat-co/askstage/backend/const4askstage"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// VideoRequest names the caller's video draft in a show; RequestID is V1's
// and V5's retry key.
type VideoRequest struct {
	UploadID  string
	Show      dal4askstage.ShowRef
	RequestID string
}

func (r VideoRequest) validate(needID bool) error {
	if err := validateShow(r.Show); err != nil {
		return err
	}
	if needID && (r.RequestID == "" || len(r.RequestID) > MaxRequestIDBytes) {
		return fmt.Errorf("%w: requestID is 1 to %d bytes", ErrBadRequest, MaxRequestIDBytes)
	}
	return nil
}

// validateTakeID accepts exactly the opaque identifiers returned by choose and check.
func validateTakeID(id, prefix string) error {
	if len(id) == len(prefix)+20 && strings.HasPrefix(id, prefix) && strings.Trim(id[len(prefix):], base62) == "" {
		return nil
	}
	return fmt.Errorf("%w: invalid recording identifier", ErrBadRequest)
}

// videoOn refuses every video step while video is off, and an anonymous
// caller.
func (f *Facade) videoOn(caller Caller) error {
	if f.video == nil {
		return ErrVideoOff
	}
	return signedIn(caller)
}

// UploadLink is one of V1's write links.
type UploadLink struct {
	URL       string            `json:"url"`
	Method    string            `json:"method"`
	Headers   map[string]string `json:"headers,omitempty"`
	ExpiresAt time.Time         `json:"expiresAt"`
}

// ChooseResult is V1's answer: the draft and the two write links.
type ChooseResult struct {
	UploadID   string     `json:"uploadID"`
	ExpiresAt  time.Time  `json:"expiresAt"`
	Recordings int        `json:"recordings"`
	Clip       UploadLink `json:"clip"`
	Still      UploadLink `json:"still"`
}

// VideoChoose is V1: a signed-in viewer (not a guest) starts a recording's
// upload. A retry with the same request ID answers the same draft with new
// links; an expired draft is replaced; otherwise one draft or waiting video
// at a time, 5 recordings per show, and none after "reject all".
func (f *Facade) VideoChoose(ctx context.Context, caller Caller, req VideoRequest) (*ChooseResult, error) {
	if err := f.videoOn(caller); err != nil {
		return nil, err
	}
	if !caller.FullSignIn {
		return nil, ErrGuestCannotRecord
	}
	if err := req.validate(true); err != nil {
		return nil, err
	}
	var draft dbo4askstage.ClipDraft
	var stampID string
	var replaced *dbo4askstage.ClipDraft
	var recordings int
	var adm admission
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		replaced = nil
		c, _, err := getRunningControls(ctx, tx, req.Show)
		if err != nil {
			return err
		}
		if c.Submissions != dbo4askstage.SubmissionsOpen {
			return ErrSubmissionsClosed
		}
		if _, err := getVideoShow(ctx, tx, req.Show, c); err != nil {
			return err
		}
		stampID = c.StampID
		now := f.clock()
		p, pRec, found, err := getPerson(ctx, tx, req.Show, caller.UserID, now)
		if err != nil {
			return err
		}
		if p.NoVideo {
			return ErrNoVideo
		}
		if p.Draft != nil && p.Draft.RequestID == req.RequestID {
			draft, recordings = *p.Draft, p.Recordings
			return nil // a retry: the same draft, new links
		}
		if err := f.admit(&adm, caller.UserID, actionToken(req.Show, "video_choose", req.RequestID)); err != nil {
			return err
		}
		if p.Draft != nil {
			if now.Before(p.Draft.ExpiresAt) {
				return fmt.Errorf("%w: one video question at a time", ErrVideoLimit)
			}
			replaced = p.Draft
		}
		if waitingVideo(p) {
			return fmt.Errorf("%w: one video question at a time", ErrVideoLimit)
		}
		if p.Recordings >= dbo4askstage.RecordingsPerPerson {
			return fmt.Errorf("%w: %d recordings per show", ErrVideoLimit, dbo4askstage.RecordingsPerPerson)
		}
		id, err := f.randomString(base62, 20)
		if err != nil {
			return err
		}
		draft = dbo4askstage.ClipDraft{UploadID: "up_" + id, RequestID: req.RequestID, State: dbo4askstage.DraftUploading,
			ExpiresAt: now.Add(dbo4askstage.DraftLifetime)}
		p.Draft = &draft
		p.Recordings++
		recordings = p.Recordings
		if err := p.Validate(); err != nil {
			return err
		}
		if !found {
			return tx.Set(ctx, pRec)
		}
		return write(ctx, tx, pRec.Key(), set(p.Draft, dbo4askstage.FieldDraft), set(p.Recordings, dbo4askstage.FieldRecordings))
	})
	if err != nil {
		return nil, err
	}
	if replaced != nil {
		_ = f.deleteDraftFiles(ctx, stampID, replaced) // best effort: the sweep finds what is left
	}
	links, err := beginUploads(ctx, f.video.Store, stampID, draft.UploadID, f.clock().Add(dbo4askstage.UploadLinkLifetime))
	if err != nil {
		return nil, err
	}
	return &ChooseResult{UploadID: draft.UploadID, ExpiresAt: draft.ExpiresAt, Recordings: recordings,
		Clip: links.Clip, Still: links.Still}, nil
}

// waitingVideo reports whether the person has a video question waiting.
func waitingVideo(p *dbo4askstage.PersonDbo) bool {
	for id, pending := range p.Pending {
		if pending.V && p.Mine[id] == dbo4askstage.QuestionPending {
			return true
		}
	}
	return false
}

// clipKey is HMAC-SHA256 of the upload ID and the attempt under the server
// secret, as "k_" and 32 base62 characters (Sheet V2).
func (f *Facade) clipKey(uploadID, attempt string) string {
	mac := hmac.New(sha256.New, f.video.ClipKeySecret)
	mac.Write([]byte(uploadID + "\x00" + attempt))
	sum := mac.Sum(nil)
	out := make([]byte, 0, 34)
	out = append(out, 'k', '_')
	for _, b := range sum[:32] {
		out = append(out, base62[int(b)%len(base62)])
	}
	return string(out)
}

// deleteDraftFiles deletes a draft's quarantine files and, once claimed, its
// attempt's clip files.
func (f *Facade) deleteDraftFiles(ctx context.Context, stampID string, d *dbo4askstage.ClipDraft) error {
	clip, still := draftKeys(stampID, d.UploadID)
	keys := []string{clip, still}
	if d.Attempt != "" {
		c, s := clipKeys(stampID, f.clipKey(d.UploadID, d.Attempt))
		keys = append(keys, c, s)
	}
	return deleteFiles(ctx, f.video.Store, keys...)
}

// VideoDiscard is V1b: the viewer clears their draft; recordings keeps its
// count. Then its files are deleted. With no draft it changes nothing.
func (f *Facade) VideoDiscard(ctx context.Context, caller Caller, req VideoRequest) error {
	if err := f.videoOn(caller); err != nil {
		return err
	}
	if err := req.validate(false); err != nil {
		return err
	}
	if err := validateTakeID(req.UploadID, "up_"); err != nil {
		return err
	}
	var discarded *dbo4askstage.ClipDraft
	var stampID string
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		discarded = nil
		s, err := getShow(ctx, tx, req.Show)
		if err != nil {
			return err
		}
		stampID = s.StampID
		p, pRec, found, err := getPerson(ctx, tx, req.Show, caller.UserID, time.Time{})
		if err != nil || !found || p.Draft == nil {
			return err
		}
		if p.Draft.UploadID != req.UploadID {
			return ErrClipChanged
		}
		discarded = p.Draft
		return write(ctx, tx, pRec.Key(), update.DeleteByFieldName(dbo4askstage.FieldDraft))
	})
	if err != nil || discarded == nil {
		return err
	}
	return f.deleteDraftFiles(ctx, stampID, discarded)
}

func getShow(ctx context.Context, tx dal.Getter, show dal4askstage.ShowRef) (*dbo4askstage.ShowDbo, error) {
	s := new(dbo4askstage.ShowDbo)
	return s, mustGet(ctx, tx, record.NewRecordWithData(dal4askstage.NewShowKey(show), s), ErrShowNotFound)
}

// A legacy show without a stored level has the same typed-question policy as a text show.
// Publishing gives the show and its controls the same server-generated file namespace.
// Use only that verified namespace when admitting a recording.
func getVideoShow(ctx context.Context, tx dal.Getter, show dal4askstage.ShowRef, controls *dbo4askstage.ControlsDbo) (*dbo4askstage.ShowDbo, error) {
	s, err := getShow(ctx, tx, show)
	if err != nil {
		return nil, err
	}
	if s.LevelKind() != dbo4askstage.LevelVideo {
		return nil, ErrVideoOff
	}
	if controls == nil {
		controls, _, err = getControls(ctx, tx, show)
		if err != nil {
			return nil, err
		}
	}
	if s.Kind != dbo4askstage.ShowKind || validateTakeID(s.StampID, "st_") != nil || controls.StampID != s.StampID {
		return nil, ErrInvalidState
	}
	return s, nil
}

// CheckResult is V3's answer: the checked draft, and the AI's text when it
// came.
type CheckResult struct {
	UploadID string `json:"uploadID"`
	CheckID  string `json:"checkID"`
	State    string `json:"state"`
	Seconds  int    `json:"seconds"`
	AIText   string `json:"aiText,omitempty"`
}

func checkResult(d *dbo4askstage.ClipDraft) *CheckResult {
	return &CheckResult{UploadID: d.UploadID, CheckID: d.Attempt, State: d.State, Seconds: d.Seconds, AIText: d.AIText}
}

// refusal maps a check failure to the viewer's message.
func refusal(err error) *ClipRefusal {
	switch {
	case errors.Is(err, clipcheck4askstage.ErrTooLong):
		return &ClipRefusal{Reason: RefusedTooLong}
	case errors.Is(err, clipcheck4askstage.ErrTooLarge):
		return &ClipRefusal{Reason: RefusedTooLarge}
	case errors.Is(err, ErrClipMissing):
		return &ClipRefusal{Reason: RefusedNoUpload}
	}
	return &ClipRefusal{Reason: RefusedFormat}
}

// checked is what V3 read and copied.
type checked struct {
	clip                  []byte
	seconds               int
	clipTag, stillTag     string
	clipSha, stillSha     string
	clipName, stillName   string
	draftClip, draftStill string
}

// VideoCheck is V3: claim the draft, read each quarantine file once within
// its cap, check it from those bytes, copy exactly them to create-only clip
// names, delete the quarantine files, and close. A pass may grant AI text
// (2 per person, 400 per show) only while the privacy switch is on; the AI
// step then runs (V4). A refused recording clears the draft and answers a
// ClipRefusal.
func (f *Facade) VideoCheck(ctx context.Context, caller Caller, req VideoRequest) (*CheckResult, error) {
	if err := f.videoOn(caller); err != nil {
		return nil, err
	}
	if err := req.validate(false); err != nil {
		return nil, err
	}
	if err := validateTakeID(req.UploadID, "up_"); err != nil {
		return nil, err
	}
	// Claim.
	var draft dbo4askstage.ClipDraft
	var stampID string
	var done *CheckResult
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		done = nil
		s, err := getVideoShow(ctx, tx, req.Show, nil)
		if err != nil {
			return err
		}
		stampID = s.StampID
		p, pRec, found, err := getPerson(ctx, tx, req.Show, caller.UserID, time.Time{})
		if err != nil {
			return err
		}
		if !found || p.Draft == nil {
			return ErrNoDraft
		}
		now := f.clock()
		d := p.Draft
		if d.UploadID != req.UploadID {
			return ErrClipChanged
		}
		switch {
		case d.State == dbo4askstage.DraftChecked:
			done = checkResult(d)
			return nil
		case d.State == dbo4askstage.DraftChecking && d.ClaimedAt != nil && now.Sub(*d.ClaimedAt) < dbo4askstage.CheckClaimLifetime:
			return ErrStillChecking
		}
		attempt, err := f.randomString(base62, 20)
		if err != nil {
			return err
		}
		d.State, d.Attempt, d.ClaimedAt = dbo4askstage.DraftChecking, "at_"+attempt, &now
		draft = *d
		return write(ctx, tx, pRec.Key(), set(d, dbo4askstage.FieldDraft))
	})
	if err != nil || done != nil {
		return done, err
	}
	// Read, check and copy, once.
	got, checkErr := f.readAndCopy(ctx, stampID, &draft)
	var refused *ClipRefusal
	if checkErr != nil && !errors.As(checkErr, &refused) {
		// A store failure, not a refusal: the claim stays, and is taken over
		// after 60 s by the next check.
		if got != nil {
			_ = deleteFiles(ctx, f.video.Store, got.clipName, got.stillName)
		}
		return nil, checkErr
	}
	// Close.
	var granted bool
	var result *CheckResult
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		granted, result = false, nil
		s, err := getVideoShow(ctx, tx, req.Show, nil)
		if err != nil {
			return err
		}
		if s.StampID != stampID {
			return ErrInvalidState
		}
		p, pRec, _, err := getPerson(ctx, tx, req.Show, caller.UserID, time.Time{})
		if err != nil {
			return err
		}
		if p.Draft == nil || p.Draft.UploadID != draft.UploadID || p.Draft.Attempt != draft.Attempt {
			return ErrNoDraft // discarded or taken over: this attempt changes nothing
		}
		if checkErr != nil {
			return write(ctx, tx, pRec.Key(), update.DeleteByFieldName(dbo4askstage.FieldDraft))
		}
		d := p.Draft
		d.State, d.Seconds, d.Bytes = dbo4askstage.DraftChecked, got.seconds, int64(len(got.clip))
		d.ClipTag, d.StillTag, d.ClipSha, d.StillSha = got.clipTag, got.stillTag, got.clipSha, got.stillSha
		updates := []update.Update{set(d, dbo4askstage.FieldDraft)}
		if f.video.AI.on() && p.AITexts < dbo4askstage.AITextsPerPerson && s.AIRuns < dbo4askstage.AIRunsPerShow {
			granted = true
			p.AITexts++
			s.AIRuns++
			updates = append(updates, set(p.AITexts, dbo4askstage.FieldAITexts))
		}
		if err := p.Validate(); err != nil {
			return err
		}
		if err := s.Validate(); err != nil {
			return err
		}
		result = checkResult(d)
		if granted {
			if err := write(ctx, tx, dal4askstage.NewShowKey(req.Show), set(s.AIRuns, dbo4askstage.FieldAIRuns)); err != nil {
				return err
			}
		}
		return write(ctx, tx, pRec.Key(), updates...)
	})
	if err != nil {
		if got != nil {
			_ = deleteFiles(ctx, f.video.Store, got.clipName, got.stillName) // this attempt's own files
		}
		return nil, err
	}
	if checkErr != nil {
		return nil, checkErr
	}
	if granted || !f.video.AI.on() {
		// While the privacy switch is off this runs the mock, which reads
		// nothing and answers no text; once the AI limits are reached
		// nothing runs and the viewer types.
		result.AIText = f.aiText(ctx, caller, req.Show, &draft, got)
	}
	return result, nil
}

// readAndCopy reads the quarantine files once, checks them, writes the
// checked bytes to create-only clip names and deletes the quarantine files.
func (f *Facade) readAndCopy(ctx context.Context, stampID string, d *dbo4askstage.ClipDraft) (*checked, error) {
	got := &checked{}
	got.draftClip, got.draftStill = draftKeys(stampID, d.UploadID)
	defer func() { _ = deleteFiles(ctx, f.video.Store, got.draftClip, got.draftStill) }()
	clip, _, err := f.video.Files.ReadCapped(ctx, got.draftClip, dbo4askstage.ClipMaxBytes+1)
	if err != nil {
		return nil, refusalOr(err)
	}
	info, err := clipcheck4askstage.CheckClip(clip, dbo4askstage.ClipMaxBytes+1)
	if err != nil {
		return nil, refusal(err)
	}
	stillRaw, _, err := f.video.Files.ReadCapped(ctx, got.draftStill, dbo4askstage.StillMaxBytes+1)
	if err != nil {
		return nil, refusalOr(err)
	}
	still, err := clipcheck4askstage.ReencodeStill(stillRaw, dbo4askstage.StillMaxBytes+1)
	if err != nil {
		return nil, refusal(err)
	}
	got.clip, got.seconds = clip, info.Seconds
	got.clipSha, got.stillSha = sha256Hex(clip), sha256Hex(still)
	got.clipName, got.stillName = clipKeys(stampID, f.clipKey(d.UploadID, d.Attempt))
	if got.clipTag, err = f.video.Files.CreateOnly(ctx, got.clipName, "video/mp4", clip); err != nil {
		return got, err
	}
	if got.stillTag, err = f.video.Files.CreateOnly(ctx, got.stillName, "image/jpeg", still); err != nil {
		return got, err
	}
	return got, nil
}

// refusalOr is a missing file's refusal, or the store's own error.
func refusalOr(err error) error {
	if errors.Is(err, ErrClipMissing) {
		return refusal(err)
	}
	return err
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return fmt.Sprintf("%x", sum)
}

// aiText is V4: the writer gets the checked clip; its question, cut to 300
// characters, is written to the draft only if the draft still has this
// upload and attempt. Any failure, or nothing within 15 s, answers no text:
// the viewer types.
func (f *Facade) aiText(ctx context.Context, caller Caller, show dal4askstage.ShowRef, d *dbo4askstage.ClipDraft, got *checked) string {
	aiCtx, cancel := context.WithTimeout(ctx, dbo4askstage.AITextTimeout)
	defer cancel()
	text, err := f.video.AI.writer().WriteQuestion(aiCtx, QuestionWriterInput{Clip: got.clip, Seconds: got.seconds, UserID: caller.UserID, SpaceID: string(show.SpaceID)})
	text = cutText(text)
	if err != nil || text == "" {
		return ""
	}
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		p, pRec, _, err := getPerson(ctx, tx, show, caller.UserID, time.Time{})
		if err != nil {
			return err
		}
		if p.Draft == nil || p.Draft.UploadID != d.UploadID || p.Draft.Attempt != d.Attempt || p.Draft.State != dbo4askstage.DraftChecked {
			return ErrNoDraft
		}
		p.Draft.AIText = text
		if err := p.Draft.Validate(); err != nil {
			return err
		}
		return write(ctx, tx, pRec.Key(), set(text, dbo4askstage.FieldDraft, dbo4askstage.FieldAIText))
	})
	if err != nil {
		return ""
	}
	return text
}

// SendVideoRequest is V5: the checked draft becomes a waiting question with
// the viewer's final text. A text equal to the AI's is the AI's (source ai).
type SendVideoRequest struct {
	VideoRequest
	CheckID     string
	Text        string
	DisplayName string
}

// VideoSend is V5. q = hash(u, request ID): a retry finds Q(q) and answers
// it. Otherwise: a checked draft, fewer than 3 waiting questions, and the
// show's places (300 held, 30 waiting).
func (f *Facade) VideoSend(ctx context.Context, caller Caller, req SendVideoRequest) (*QuestionResult, error) {
	if err := f.videoOn(caller); err != nil {
		return nil, err
	}
	if err := req.validate(true); err != nil {
		return nil, err
	}
	if err := validateTakeID(req.UploadID, "up_"); err != nil {
		return nil, err
	}
	if err := validateTakeID(req.CheckID, "at_"); err != nil {
		return nil, err
	}
	text, name, err := questionInput(req.Text, req.DisplayName)
	if err != nil {
		return nil, err
	}
	result := &QuestionResult{ID: questionID(caller.UserID, req.RequestID), Question: new(dbo4askstage.QuestionDbo)}
	var sent dbo4askstage.ClipDraft
	var stampID string
	var adm admission
	retried := false
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		qRec := record.NewRecordWithData(dal4askstage.NewQuestionKey(req.Show, result.ID), result.Question)
		var err error
		if retried, err = get(ctx, tx, qRec); err != nil {
			return err
		}
		if retried {
			// The stored key binds both original IDs even after the draft is gone.
			clip := result.Question.Video
			if clip == nil {
				return fmt.Errorf("%w: requestID already identifies a question without this recording", ErrBadRequest)
			}
			if !hmac.Equal([]byte(clip.ClipKey), []byte(f.clipKey(req.UploadID, req.CheckID))) {
				return ErrClipChanged
			}
			return nil
		}
		if err := f.admit(&adm, caller.UserID, actionToken(req.Show, "video_send", result.ID)); err != nil {
			return err
		}
		c, _, err := getRunningControls(ctx, tx, req.Show)
		if err != nil {
			return err
		}
		if c.Submissions != dbo4askstage.SubmissionsOpen {
			return ErrSubmissionsClosed
		}
		stampID = c.StampID
		now := f.clock()
		p, pRec, _, err := getPerson(ctx, tx, req.Show, caller.UserID, now)
		if err != nil {
			return err
		}
		if p.Draft != nil && p.Draft.UploadID != req.UploadID {
			return ErrClipChanged
		}
		if p.Draft == nil || p.Draft.State != dbo4askstage.DraftChecked {
			return ErrNoDraft
		}
		if p.Draft.Attempt != req.CheckID {
			return ErrClipChanged
		}
		if waiting(p) >= const4askstage.WaitingQuestionsPerPerson {
			return ErrTooManyWaiting
		}
		s, err := getVideoShow(ctx, tx, req.Show, c)
		if err != nil {
			return err
		}
		if s.ClipsHeld >= dbo4askstage.ClipsHeldPerShow || s.ClipsWaiting >= dbo4askstage.ClipsWaitingPerShow {
			return fmt.Errorf("%w: the show's video places are full", ErrVideoLimit)
		}
		d := p.Draft
		sent = *d
		q := dbo4askstage.QuestionDbo{Text: text, Author: dbo4askstage.Author{UserID: caller.UserID, DisplayName: name},
			Status: dbo4askstage.QuestionPending, SubmittedAt: now, TextSource: dbo4askstage.TextSourceViewer, AIText: d.AIText,
			Video: &dbo4askstage.QuestionVideo{ClipKey: f.clipKey(d.UploadID, d.Attempt), Seconds: d.Seconds, Bytes: d.Bytes,
				ClipTag: d.ClipTag, StillTag: d.StillTag, ClipSha: d.ClipSha, StillSha: d.StillSha}}
		if d.AIText != "" && d.AIText == text {
			q.TextSource, q.AIText = dbo4askstage.TextSourceAI, ""
		}
		*result.Question = q
		pending := dbo4askstage.PendingText{Text: text, At: now, V: true}
		p.Draft = nil
		p.DisplayName = name
		p.Pending[result.ID] = pending
		pUpdates := append([]update.Update{update.DeleteByFieldName(dbo4askstage.FieldDraft),
			set(name, dbo4askstage.FieldDisplayName), set(pending, dbo4askstage.FieldPending, result.ID)},
			setMine(p, result.ID, dbo4askstage.QuestionPending)...)
		s.ClipsHeld++
		s.ClipsWaiting++
		for _, v := range []interface{ Validate() error }{&q, p, s} {
			if err := v.Validate(); err != nil {
				return err
			}
		}
		if err := tx.Insert(ctx, qRec); err != nil {
			return err
		}
		if err := write(ctx, tx, dal4askstage.NewShowKey(req.Show),
			set(s.ClipsHeld, dbo4askstage.FieldClipsHeld), set(s.ClipsWaiting, dbo4askstage.FieldClipsWaiting)); err != nil {
			return err
		}
		return write(ctx, tx, pRec.Key(), pUpdates...)
	})
	if err != nil {
		return nil, err
	}
	if !retried {
		clip, still := draftKeys(stampID, sent.UploadID)
		_ = deleteFiles(ctx, f.video.Store, clip, still) // again, whatever is there
	}
	return result, nil
}
