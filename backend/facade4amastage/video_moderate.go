package facade4amastage

// The staff side of video questions (VIDEO_QUESTIONS_SHEET.md, Appendix VT;
// approved 2026-11-16): the video parts of approve (V7), reject (V9), hide
// (V10) and removal (V11), reject all from one person (V9b), the purge of
// private files, the 30-day deletion (V13) and the clip gate's reads (G1,
// G4, G5).

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
)

// approveVideo is V7's part: the tags the card loaded must be the record's;
// the question gets its public name, the entry its clip, seconds, source and
// AI text, and the show frees a waiting place. A typed question is unchanged.
func (f *Facade) approveVideo(ctx context.Context, tx dal.ReadwriteTransaction, req QuestionRequest, q *dbo4amastage.QuestionDbo, e *dbo4amastage.Entry) ([]update.Update, error) {
	v := q.Video
	if v == nil {
		return nil, nil
	}
	if req.ClipTag != v.ClipTag || req.StillTag != v.StillTag {
		return nil, ErrClipChanged
	}
	pub, err := f.randomString(base62, dbo4amastage.ClipPubChars)
	if err != nil {
		return nil, err
	}
	v.Pub = pub
	e.Src, e.AI, e.Clip, e.Sec = q.TextSource, q.AIText, pub, v.Seconds
	s, err := getShow(ctx, tx, req.Show)
	if err != nil {
		return nil, err
	}
	s.ClipsWaiting = max(s.ClipsWaiting-1, 0)
	if err := write(ctx, tx, dal4amastage.NewShowKey(req.Show), set(s.ClipsWaiting, dbo4amastage.FieldClipsWaiting)); err != nil {
		return nil, err
	}
	return []update.Update{set(pub, dbo4amastage.FieldVideo, dbo4amastage.FieldPub)}, nil
}

// videoFree says what a step frees of a video question: its held place, its
// waiting place, its files (purge) and, on the author's removal, the AI's
// text.
type videoFree struct {
	held, waiting, purge, dropAI bool
}

// freeVideo is the video part of reject, hide and removal: the public name
// dies in the step's transaction, the show's places are freed, and purge
// marks the private files for deletion. A typed question is unchanged.
// s is the show record, read with videoShowOf before the step's first write
// (Firestore reads come before writes); nil when nothing held is freed.
func (f *Facade) freeVideo(ctx context.Context, tx dal.ReadwriteTransaction, show dal4amastage.ShowRef, q *dbo4amastage.QuestionDbo, s *dbo4amastage.ShowDbo, free videoFree) ([]update.Update, error) {
	v := q.Video
	if v == nil {
		return nil, nil
	}
	var updates []update.Update
	if v.Pub != "" {
		v.Pub = ""
		updates = append(updates, update.DeleteByFieldPath(dbo4amastage.FieldVideo, dbo4amastage.FieldPub))
	}
	if free.purge && !v.Purge {
		v.Purge = true
		updates = append(updates, set(true, dbo4amastage.FieldVideo, dbo4amastage.FieldPurge))
	}
	if free.dropAI && (q.AIText != "" || q.TextSource != dbo4amastage.TextSourceViewer) {
		q.AIText, q.TextSource = "", dbo4amastage.TextSourceViewer
		updates = append(updates, update.DeleteByFieldName(dbo4amastage.FieldAIText),
			set(q.TextSource, dbo4amastage.FieldTextSource))
	}
	if free.held && s != nil {
		s.ClipsHeld = max(s.ClipsHeld-1, 0)
		sUpdates := []update.Update{set(s.ClipsHeld, dbo4amastage.FieldClipsHeld)}
		if free.waiting {
			s.ClipsWaiting = max(s.ClipsWaiting-1, 0)
			sUpdates = append(sUpdates, set(s.ClipsWaiting, dbo4amastage.FieldClipsWaiting))
		}
		if err := write(ctx, tx, dal4amastage.NewShowKey(show), sUpdates...); err != nil {
			return nil, err
		}
	}
	return updates, nil
}

// videoShowOf reads the show record for a video question's step, before any
// write; a typed question reads nothing.
func videoShowOf(ctx context.Context, tx dal.Getter, show dal4amastage.ShowRef, q *dbo4amastage.QuestionDbo) (*dbo4amastage.ShowDbo, error) {
	if q.Video == nil {
		return nil, nil
	}
	return getShow(ctx, tx, show)
}

// purgeAfter deletes a purged question's files after its step committed.
func (f *Facade) purgeAfter(ctx context.Context, show dal4amastage.ShowRef, questionID string, q *dbo4amastage.QuestionDbo) error {
	if q == nil || q.Video == nil || !q.Video.Purge || f.video == nil {
		return nil
	}
	return f.purgeClip(ctx, show, questionID)
}

// purgeClip deletes a question's private files, then clears purge. A crash
// in between leaves purge set; the sweep (SweepPurgedClips) finds it.
func (f *Facade) purgeClip(ctx context.Context, show dal4amastage.ShowRef, questionID string) error {
	var clipKey, stampID string
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		clipKey, stampID = "", ""
		q, _, err := getQuestion(ctx, tx, QuestionRequest{Show: show, QuestionID: questionID})
		if err != nil {
			return err
		}
		s, err := getShow(ctx, tx, show)
		if err != nil {
			return err
		}
		if q.Video != nil && q.Video.Purge {
			if s.Kind != dbo4amastage.ShowKind || validateTakeID(s.StampID, "st_") != nil ||
				len(q.Video.ClipKey) != 34 || !strings.HasPrefix(q.Video.ClipKey, "k_") || strings.Trim(q.Video.ClipKey[2:], base62) != "" {
				return ErrInvalidState
			}
			clipKey, stampID = q.Video.ClipKey, s.StampID
		}
		return nil
	})
	if err != nil || clipKey == "" {
		return err
	}
	clip, still := clipKeys(stampID, clipKey)
	if err := deleteFiles(ctx, f.video.Store, clip, still); err != nil {
		return err
	}
	return f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		q, qRec, err := getQuestion(ctx, tx, QuestionRequest{Show: show, QuestionID: questionID})
		if err != nil {
			return err
		}
		if q.Video == nil || !q.Video.Purge || q.Video.ClipKey != clipKey {
			return nil
		}
		return write(ctx, tx, qRec.Key(), set(false, dbo4amastage.FieldVideo, dbo4amastage.FieldPurge))
	})
}

// SweepPurgedClips is the sweep's per-show pass (Appendix VT, "The sweep"):
// it finds the show's questions with video.purge = true (the single-field
// index on video.purge) and purges each. It answers how many it purged.
func (f *Facade) SweepPurgedClips(ctx context.Context, show dal4amastage.ShowRef) (int, error) {
	if f.video == nil {
		return 0, ErrVideoOff
	}
	var ids []string
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		query := dal.NewQueryBuilder(dal.From(dal4amastage.NewQuestionsRef(show))).
			WhereField(dbo4amastage.FieldVideo+"."+dbo4amastage.FieldPurge, dal.Equal, true).
			Limit(SweepBatch).
			SelectKeysOnly(reflect.String)
		records, err := dal.ExecuteQueryAndReadAllToRecords(ctx, query, tx)
		if err != nil {
			return err
		}
		ids = ids[:0]
		for _, rec := range records {
			ids = append(ids, fmt.Sprint(rec.Key().ID))
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	var completed int
	var failures []error
	for _, id := range ids {
		if err := f.purgeClip(ctx, show, id); err != nil {
			failures = append(failures, err)
		} else {
			completed++
		}
	}
	return completed, errors.Join(failures...)
}

// SweepBatch is how many purged questions one sweep pass takes.
const SweepBatch = 100

// RejectAllFromPerson is V9b (roles: moderator or above), named by one of
// the person's questions: every question that person has waiting is
// rejected as V9 rejects it, typed or video, their places are freed, their
// draft is cleared, and they record no more video in this show (noVideo).
// Typed questions still work. It answers how many it rejected.
func (f *Facade) RejectAllFromPerson(ctx context.Context, caller Caller, req QuestionRequest) (int, error) {
	if err := f.videoOn(caller); err != nil {
		return 0, err
	}
	call, err := f.staffPreamble(ctx, caller, req, levelModerator)
	if err != nil {
		return 0, err
	}
	var rejected []string
	var purged []string
	var draft *dbo4amastage.ClipDraft
	var stampID string
	err = f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		rejected, purged, draft = nil, nil, nil
		if err := call.recheck(); err != nil {
			return err
		}
		named, _, err := getQuestion(ctx, tx, req)
		if err != nil {
			return err
		}
		if err := call.admit(actionToken(req.Show, "reject_all", named.Author.UserID)); err != nil {
			return err
		}
		c, _, err := getRunningControls(ctx, tx, req.Show)
		if err != nil {
			return err
		}
		stampID = c.StampID
		author, pRec, err := getAuthor(ctx, tx, req.Show, named.Author.UserID)
		if err != nil {
			return err
		}
		s, err := getShow(ctx, tx, req.Show)
		if err != nil {
			return err
		}
		now := f.clock()
		type rejection struct {
			rec     record.Record
			updates []update.Update
		}
		var writes []rejection
		var pUpdates []update.Update
		for id := range author.Pending {
			if author.Mine[id] != dbo4amastage.QuestionPending {
				continue
			}
			q, qRec, err := getQuestion(ctx, tx, QuestionRequest{Show: req.Show, QuestionID: id})
			if err != nil {
				return err
			}
			if q.Status != dbo4amastage.QuestionPending {
				continue
			}
			q.Status = dbo4amastage.QuestionRejected
			q.Decided = &dbo4amastage.Decided{By: caller.UserID, At: now, Action: dbo4amastage.ActionReject}
			updates := []update.Update{set(q.Status, dbo4amastage.FieldStatus), set(q.Decided, dbo4amastage.FieldDecided)}
			if q.Video != nil {
				q.Video.Purge = true
				updates = append(updates, set(true, dbo4amastage.FieldVideo, dbo4amastage.FieldPurge))
				s.ClipsHeld, s.ClipsWaiting = max(s.ClipsHeld-1, 0), max(s.ClipsWaiting-1, 0)
				purged = append(purged, id)
			}
			writes = append(writes, rejection{rec: qRec, updates: updates})
			rejected = append(rejected, id)
		}
		for _, id := range rejected {
			delete(author.Pending, id)
			pUpdates = append(pUpdates, update.DeleteByFieldPath(dbo4amastage.FieldPending, id))
			pUpdates = append(pUpdates, setMine(author, id, dbo4amastage.QuestionRejected)...)
		}
		if author.Draft != nil {
			draft = author.Draft
			author.Draft = nil
			pUpdates = append(pUpdates, update.DeleteByFieldName(dbo4amastage.FieldDraft))
		}
		author.NoVideo = true
		pUpdates = append(pUpdates, set(true, dbo4amastage.FieldNoVideo))
		for _, w := range writes {
			if err := write(ctx, tx, w.rec.Key(), w.updates...); err != nil {
				return err
			}
		}
		if len(purged) > 0 {
			if err := write(ctx, tx, dal4amastage.NewShowKey(req.Show),
				set(s.ClipsHeld, dbo4amastage.FieldClipsHeld), set(s.ClipsWaiting, dbo4amastage.FieldClipsWaiting)); err != nil {
				return err
			}
		}
		return write(ctx, tx, pRec.Key(), pUpdates...)
	})
	if err != nil {
		return 0, err
	}
	if draft != nil {
		_ = f.deleteDraftFiles(ctx, stampID, draft) // the sweep finds what is left
	}
	for _, id := range purged {
		if err := f.purgeClip(ctx, req.Show, id); err != nil {
			return len(rejected), err
		}
	}
	return len(rejected), nil
}

// ExpireShowClips is V13, 30 days after the show ended: one transaction per
// page of entries (the open page included), written like a hide: each
// approved clip's public name cleared and purge set, the entries lose clip
// and seconds, the version and removedAt go up, a closed page's changedAt
// and pageChangedAt[k] too, and the stamp. Then the files are deleted. It
// answers how many clips it expired.
func (f *Facade) ExpireShowClips(ctx context.Context, show dal4amastage.ShowRef) (int, error) {
	if f.video == nil {
		return 0, ErrVideoOff
	}
	var pages int
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		s, err := getShow(ctx, tx, show)
		if err != nil {
			return err
		}
		if !approvedClipsExpired(s, f.clock()) {
			return fmt.Errorf("%w: clips are deleted %d days after the show", ErrInvalidState, dbo4amastage.ClipRetentionDays)
		}
		o, _, err := getOpen(ctx, tx, show)
		if err != nil {
			return err
		}
		pages = o.Page
		return nil
	})
	if err != nil {
		return 0, err
	}
	total := 0
	for k := 0; k <= pages; k++ { // k == pages is the open page
		var expired []string
		err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			expired = nil
			o, oRec, err := getOpen(ctx, tx, show)
			if err != nil {
				return err
			}
			entries := o.Entries
			var page *dbo4amastage.PageDbo
			var pageRec record.Record
			if k < o.Page {
				page = new(dbo4amastage.PageDbo)
				pageRec = record.NewRecordWithData(dal4amastage.NewPageKey(show, k), page)
				if err := tx.Get(ctx, pageRec); err != nil {
					return err
				}
				entries = page.Entries
			}
			type expiry struct {
				rec     record.Record
				updates []update.Update
			}
			var writes []expiry
			for i := range entries {
				if entries[i].Clip == "" {
					continue
				}
				q, qRec, err := getQuestion(ctx, tx, QuestionRequest{Show: show, QuestionID: entries[i].ID})
				if err != nil {
					return err
				}
				if q.Video == nil {
					return fmt.Errorf("amastage: entry %s has a clip, its question none", entries[i].ID)
				}
				entries[i].Clip, entries[i].Sec = "", 0
				updates, _ := f.freeVideo(ctx, tx, show, q, nil, videoFree{purge: true}) // frees nothing held: no write, no error
				expired = append(expired, entries[i].ID)
				writes = append(writes, expiry{rec: qRec, updates: updates})
			}
			if len(writes) == 0 {
				return nil
			}
			now := f.clock()
			openUpdates, err := bump(ctx, tx, o, now, true)
			if err != nil {
				return err
			}
			if page != nil {
				page.ChangedAt = o.V
				o.SetPageChangedAt(fmt.Sprint(k), o.V)
				openUpdates = append(openUpdates, set(o.V, dbo4amastage.FieldPageChangedAt, fmt.Sprint(k)))
				if err := write(ctx, tx, pageRec.Key(), set(page.Entries, dbo4amastage.FieldEntries), set(page.ChangedAt, dbo4amastage.FieldChangedAt)); err != nil {
					return err
				}
			} else {
				openUpdates = append(openUpdates, set(o.Entries, dbo4amastage.FieldEntries))
			}
			if err := write(ctx, tx, oRec.Key(), openUpdates...); err != nil {
				return err
			}
			for _, w := range writes {
				if err := write(ctx, tx, w.rec.Key(), w.updates...); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return total, err
		}
		for _, id := range expired {
			if err := f.purgeClip(ctx, show, id); err != nil {
				return total, err
			}
			total++
		}
	}
	return total, nil
}

func approvedClipsExpired(s *dbo4amastage.ShowDbo, now time.Time) bool {
	return s.State == dbo4amastage.ShowStateEnded && s.EndedAt != nil && !s.EndedAt.IsZero() &&
		!now.Before(s.EndedAt.Add(dbo4amastage.ClipRetentionDays*24*time.Hour))
}

// Clip files the gate serves.
const (
	ClipFileVideo = "mp4"
	ClipFileStill = "jpg"
)

// ClipFile is the gate's answer: the checked bytes and their store tag.
type ClipFile struct {
	Bytes       []byte
	Tag         string
	ContentType string
}

// readClip reads one checked file only if its tag is still the record's
// (G4).
func (f *Facade) readClip(ctx context.Context, stampID string, v *dbo4amastage.QuestionVideo, file string) (*ClipFile, error) {
	clip, still := clipKeys(stampID, v.ClipKey)
	key, tag, capBytes, ct := clip, v.ClipTag, int64(dbo4amastage.ClipMaxBytes), "video/mp4"
	if file == ClipFileStill {
		key, tag, capBytes, ct = still, v.StillTag, int64(dbo4amastage.StillMaxBytes), "image/jpeg"
	}
	b, got, err := f.video.Files.ReadCapped(ctx, key, capBytes)
	if err != nil {
		return nil, err
	}
	if got != tag {
		return nil, ErrQuestionNotFound
	}
	return &ClipFile{Bytes: b, Tag: tag, ContentType: ct}, nil
}

func checkClipFile(file string) error {
	if file != ClipFileVideo && file != ClipFileStill {
		return fmt.Errorf("%w: a clip file is mp4 or jpg", ErrBadRequest)
	}
	return nil
}

// PublicClipByCode is the public gate (G1): it answers a file if and only if
// the question holds that public name, which only an approved, presenting or
// finished question does. Anyone may call it; nothing is written.
func (f *Facade) PublicClipByCode(ctx context.Context, code, questionID, pub, file string) (*ClipFile, error) {
	if f.video == nil {
		return nil, ErrVideoOff
	}
	if err := checkQuestionID(questionID); err != nil {
		return nil, err
	}
	if err := checkClipFile(file); err != nil {
		return nil, err
	}
	if len(pub) != dbo4amastage.ClipPubChars {
		return nil, ErrQuestionNotFound
	}
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return nil, err
	}
	var v *dbo4amastage.QuestionVideo
	var stampID string
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		q, _, err := getQuestion(ctx, tx, QuestionRequest{Show: show, QuestionID: questionID})
		if err != nil {
			return err
		}
		if !q.HasPublicClip(pub) {
			return ErrQuestionNotFound
		}
		s, err := getShow(ctx, tx, show)
		if err != nil {
			return err
		}
		if approvedClipsExpired(s, f.clock()) {
			return ErrQuestionNotFound
		}
		v, stampID = q.Video, s.StampID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return f.readClip(ctx, stampID, v, file)
}

// DraftClip names the caller's own checked draft on the private gate.
const DraftClip = "draft"

// PrivateClipByCode is the private gate (G5): the author may fetch only
// their own checked draft and their own waiting question; the show's
// moderators any video question whose files are not yet deleted. Everyone
// else is refused. Roles are asked on every request; nothing is cached.
func (f *Facade) PrivateClipByCode(ctx context.Context, caller Caller, code, target, file string) (*ClipFile, error) {
	if err := f.videoOn(caller); err != nil {
		return nil, err
	}
	if target != DraftClip {
		if err := checkQuestionID(target); err != nil {
			return nil, err
		}
	}
	if err := checkClipFile(file); err != nil {
		return nil, err
	}
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return nil, err
	}
	var v *dbo4amastage.QuestionVideo
	var stampID string
	var author string
	err = f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		s, err := getShow(ctx, tx, show)
		if err != nil {
			return err
		}
		stampID = s.StampID
		if target == DraftClip {
			p, _, found, err := getPerson(ctx, tx, show, caller.UserID, time.Time{})
			if err != nil {
				return err
			}
			if !found || p.Draft == nil || p.Draft.State != dbo4amastage.DraftChecked {
				return ErrNoDraft
			}
			d := p.Draft
			v = &dbo4amastage.QuestionVideo{ClipKey: f.clipKey(d.UploadID, d.Attempt), ClipTag: d.ClipTag, StillTag: d.StillTag}
			author = caller.UserID
			return nil
		}
		q, _, err := getQuestion(ctx, tx, QuestionRequest{Show: show, QuestionID: target})
		if err != nil {
			return err
		}
		if q.Video == nil || q.Video.Purge || (s.Usage != nil && s.State == dbo4amastage.ShowStateEnded && terminalPrivateStatus(q.Status)) || (q.Video.Pub != "" && approvedClipsExpired(s, f.clock())) {
			return ErrQuestionNotFound
		}
		v = q.Video
		if q.Author.UserID == caller.UserID && q.Status == dbo4amastage.QuestionPending {
			author = caller.UserID
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if author == "" {
		if err := f.authorize(ctx, show, caller, levelModerator); err != nil {
			return nil, err
		}
	}
	return f.readClip(ctx, stampID, v, file)
}
