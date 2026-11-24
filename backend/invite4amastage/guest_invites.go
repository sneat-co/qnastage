// Copyright 2026 Sneat.co
// Package invite4amastage implements facade4amastage.GuestInvites over Invitus.
package invite4amastage

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	f "github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/sneat-co/sneat-core-modules/invitus/dbo4invitus"
	"github.com/sneat-co/sneat-core-modules/invitus/facade4invitus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

// AMAStage guest invite links over Invitus
// (backstage docs/amastage R7.1a; founder approval of storage S1–S4,
// 2026-11-19). Every guest invite is a spaceless, single-use (Limit 1)
// Invitus MASS invite of target type amastage_guest, TargetIDs
// [spaceID, showID, inviterUserID], minted only here through the in-process
// CreateMassInviteWithID (Invitus refuses the type on its public routes).
// The ID is a hash of (show, inviter, client request), so a retry replays the
// same invite; the PIN is random. AMAStage stores nothing.
//
// GuestInvites is the host-wired facade4amastage.GuestInvites.
type GuestInvites struct{}

var _ f.GuestInvites = GuestInvites{}

// Seams over Invitus (tests replace them).
var (
	guestCreateInvite              = facade4invitus.CreateMassInviteWithID
	guestListInvites               = facade4invitus.ListInvitesByTargetID
	guestSetInviteStatus           = facade4invitus.SetInviteStatus
	guestClaimInvite               = facade4invitus.ClaimInvite
	guestPinEntropy      io.Reader = rand.Reader
	guestGetInvite                 = func(ctx context.Context, id string) (*dbo4invitus.InviteDbo, error) {
		db, err := facade.GetSneatDB(ctx)
		if err != nil {
			return nil, err
		}
		inv, _, err := facade4invitus.GetInviteByID(ctx, db, id)
		return inv, err
	}
)

// guestListLimit is generous: other target types sharing a show ID count too.
const guestListLimit = 100

const guestPinAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

func newGuestPin() (string, error) {
	var buf [10]byte
	if _, err := io.ReadFull(guestPinEntropy, buf[:]); err != nil {
		return "", err
	}
	for i, b := range buf {
		buf[i] = guestPinAlphabet[int(b)%len(guestPinAlphabet)]
	}
	return string(buf[:]), nil
}

// guestInviteID is "mi_" + 24 bytes of SHA-256 over length-prefixed fields.
func guestInviteID(fields ...string) string {
	h := sha256.New()
	for _, s := range append([]string{dbo4invitus.TargetTypeAMAStageGuest}, fields...) {
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], uint64(len(s)))
		h.Write(n[:])
		h.Write([]byte(s))
	}
	return "mi_" + base64.RawURLEncoding.EncodeToString(h.Sum(nil)[:24])
}

func guestClientInfo() dbmodels.RemoteClientInfo {
	return dbmodels.RemoteClientInfo{HostOrApp: "amastage", RemoteAddr: "server"}
}

// guestGenuine: a well-formed AMAStage guest invite (type, shape, inviter).
func guestGenuine(inv *dbo4invitus.InviteDbo) bool {
	return inv != nil && inv.TargetType == dbo4invitus.TargetTypeAMAStageGuest && inv.Type == dbo4invitus.InviteTypeMass &&
		inv.Limit == 1 && len(inv.TargetIDs) == dbo4invitus.AMAStageGuestTargetIDsCount &&
		inv.FromUserID != "" && inv.TargetIDs[2] == inv.FromUserID
}

func guestStatus(inv *dbo4invitus.InviteDbo) string {
	switch inv.Status {
	case dbo4invitus.InviteStatusRevoked, dbo4invitus.InviteStatusExpired:
		return string(inv.Status)
	}
	if !inv.Expires.IsZero() && !time.Now().Before(inv.Expires) {
		return f.GuestInviteExpired
	}
	// Accepted wins: someone holds the guest seat even if another declined.
	if inv.AcceptedCount > 0 || len(inv.AcceptedByUserIDs) > 0 {
		return f.GuestInviteAccepted
	}
	if len(inv.DeclinedByUserIDs) > 0 {
		return f.GuestInviteDeclined
	}
	return f.GuestInvitePending
}

func guestRecord(id string, inv *dbo4invitus.InviteDbo) f.GuestInviteRecord {
	r := f.GuestInviteRecord{
		InviteID: id, Pin: inv.Pin, InviterUID: inv.FromUserID, Status: guestStatus(inv), Created: inv.CreatedAt,
		Show: dal4amastage.ShowRef{SpaceID: coretypes.SpaceID(inv.TargetIDs[0]), ShowID: inv.TargetIDs[1]},
	}
	switch {
	case len(inv.AcceptedByUserIDs) > 0:
		r.ClaimedBy = inv.AcceptedByUserIDs[0]
	case len(inv.DeclinedByUserIDs) > 0:
		r.ClaimedBy = inv.DeclinedByUserIDs[0]
	}
	return r
}

// Mint implements facade4amastage.GuestInvites.
func (GuestInvites) Mint(ctx context.Context, show dal4amastage.ShowRef, inviterUID, requestID string) (f.GuestInviteRecord, error) {
	if inviterUID == "" || requestID == "" {
		return f.GuestInviteRecord{}, f.ErrBadRequest
	}
	pin, err := newGuestPin()
	if err != nil {
		return f.GuestInviteRecord{}, err
	}
	id := guestInviteID(string(show.SpaceID), show.ShowID, inviterUID, requestID)
	invite := dbo4invitus.InviteDbo{
		InviteBase: dbo4invitus.InviteBase{
			Type: dbo4invitus.InviteTypeMass, Channel: "link",
			From: dbo4invitus.InviteFrom{InviteContact: dbo4invitus.InviteContact{UserID: inviterUID}},
		},
		FromUserID: inviterUID,
		Status:     dbo4invitus.InviteStatusPending,
		Pin:        pin,
		Limit:      1,
		TargetType: dbo4invitus.TargetTypeAMAStageGuest,
		TargetIDs:  []string{string(show.SpaceID), show.ShowID, inviterUID},
		CreatedAt:  time.Now().UTC().Truncate(time.Microsecond),
		Created:    dbmodels.CreatedInfo{Client: guestClientInfo()},
	}
	resp, err := guestCreateInvite(facade.NewContextWithUserID(ctx, inviterUID), id, facade4invitus.CreateMassInviteRequest{Invite: invite}, guestClientInfo)
	if err != nil {
		return f.GuestInviteRecord{}, fmt.Errorf("amastage guest invite: mint: %w", err)
	}
	return guestRecord(id, resp.Invite.Data), nil
}

// List implements facade4amastage.GuestInvites: the show's genuine invites.
func (GuestInvites) List(ctx context.Context, show dal4amastage.ShowRef) ([]f.GuestInviteRecord, error) {
	entries, err := guestListInvites(ctx, dbo4invitus.TargetTypeAMAStageGuest, show.ShowID, guestListLimit)
	if err != nil {
		return nil, fmt.Errorf("amastage guest invite: list: %w", err)
	}
	out := make([]f.GuestInviteRecord, 0, len(entries))
	for _, e := range entries {
		if guestGenuine(e.Data) && e.Data.TargetIDs[0] == string(show.SpaceID) && e.Data.TargetIDs[1] == show.ShowID {
			out = append(out, guestRecord(e.ID, e.Data))
		}
	}
	return out, nil
}

func load(ctx context.Context, inviteID string) (*dbo4invitus.InviteDbo, error) {
	if !strings.HasPrefix(inviteID, "mi_") {
		return nil, f.ErrGuestInviteInvalid
	}
	inv, err := guestGetInvite(ctx, inviteID)
	if record.IsNotFound(err) {
		return nil, f.ErrGuestInviteInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("amastage guest invite: load: %w", err)
	}
	if !guestGenuine(inv) {
		return nil, f.ErrGuestInviteInvalid
	}
	return inv, nil
}

// Revoke implements facade4amastage.GuestInvites: only this show's invite.
func (GuestInvites) Revoke(ctx context.Context, show dal4amastage.ShowRef, inviteID string) error {
	inv, err := load(ctx, inviteID)
	if err != nil {
		return err
	}
	if inv.TargetIDs[0] != string(show.SpaceID) || inv.TargetIDs[1] != show.ShowID {
		return f.ErrGuestInviteInvalid
	}
	if inv.Status == dbo4invitus.InviteStatusRevoked {
		return nil
	}
	//firestore:path ext/invitus/invites/{id} -- Invitus SetInviteStatus updates its own invite record (seam for tests)
	if _, err = guestSetInviteStatus(ctx, inviteID, "", dbo4invitus.InviteStatusRevoked); err != nil {
		return fmt.Errorf("amastage guest invite: revoke: %w", err)
	}
	return nil
}

// Resolve implements facade4amastage.GuestInvites (read-only).
func (GuestInvites) Resolve(ctx context.Context, inviteID, pin string) (f.GuestInviteRecord, error) {
	inv, err := load(ctx, inviteID)
	if err != nil {
		return f.GuestInviteRecord{}, err
	}
	if subtle.ConstantTimeCompare([]byte(inv.Pin), []byte(pin)) != 1 {
		return f.GuestInviteRecord{}, f.ErrGuestInviteInvalid
	}
	return guestRecord(inviteID, inv), nil
}

// Claim implements facade4amastage.GuestInvites through Invitus ClaimInvite,
// whose transaction checks the PIN, revocation, expiry and the single use.
func (GuestInvites) Claim(ctx context.Context, inviteID, pin, userID string, accept bool) (f.GuestInviteRecord, error) {
	if userID == "" {
		return f.GuestInviteRecord{}, f.ErrUnauthenticated
	}
	if _, err := load(ctx, inviteID); err != nil {
		return f.GuestInviteRecord{}, err
	}
	op := facade4invitus.InviteClaimOperationDecline
	if accept {
		op = facade4invitus.InviteClaimOperationAccept
	}
	//firestore:path ext/invitus/invites/{id} -- Invitus ClaimInvite reads and updates its own invite record (seam for tests)
	entry, err := guestClaimInvite(facade.NewContextWithUserID(ctx, userID), facade4invitus.ClaimInviteRequest{
		InviteRequest: facade4invitus.InviteRequest{InviteID: inviteID, Pin: pin},
		Operation:     op,
		RemoteClient:  guestClientInfo(),
	})
	switch {
	case err == nil:
		return guestRecord(inviteID, entry.Data), nil
	case errors.Is(err, facade4invitus.ErrInvitePinDoesNotMatch), record.IsNotFound(err):
		return f.GuestInviteRecord{}, f.ErrGuestInviteInvalid
	case errors.Is(err, facade4invitus.ErrInviteLimitReached), errors.Is(err, facade4invitus.ErrInviteIsRevoked),
		errors.Is(err, facade4invitus.ErrInviteExpired), errors.Is(err, facade4invitus.ErrInviteClaimedByAnother),
		errors.Is(err, facade4invitus.ErrInviteAlreadyAccepted):
		return f.GuestInviteRecord{}, f.ErrGuestInviteClosed
	}
	return f.GuestInviteRecord{}, fmt.Errorf("amastage guest invite: claim: %w", err)
}

var _ f.GuestInviteTxReader = GuestInvites{}

// guestGetInviteInTx reads an invite through the caller's session (a seam).
var guestGetInviteInTx = func(ctx context.Context, tx dal.ReadSession, id string) (*dbo4invitus.InviteDbo, error) {
	inv, _, err := facade4invitus.GetInviteByID(ctx, tx, id)
	return inv, err
}

// AcceptedInTx implements facade4amastage.GuestInviteTxReader: the invite,
// read through tx, is the show's genuine guest invite and still accepted by
// userID. Anything else is ErrGuestInviteClosed; read faults stay errors.
func (GuestInvites) AcceptedInTx(ctx context.Context, tx dal.ReadSession, show dal4amastage.ShowRef, inviteID, userID string) error {
	if userID == "" || !strings.HasPrefix(inviteID, "mi_") {
		return f.ErrGuestInviteClosed
	}
	//firestore:path ext/invitus/invites/{id} -- Invitus GetInviteByID reads its own invite record (seam for tests)
	inv, err := guestGetInviteInTx(ctx, tx, inviteID)
	if record.IsNotFound(err) {
		return f.ErrGuestInviteClosed
	}
	if err != nil {
		return fmt.Errorf("amastage guest invite: re-read: %w", err)
	}
	if !guestGenuine(inv) || inv.TargetIDs[0] != string(show.SpaceID) || inv.TargetIDs[1] != show.ShowID ||
		guestStatus(inv) != f.GuestInviteAccepted || !slices.Contains(inv.AcceptedByUserIDs, userID) {
		return f.ErrGuestInviteClosed
	}
	return nil
}
