package facade4qnastage

import (
	"context"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/qnastage/backend/const4qnastage"
	"github.com/sneat-co/qnastage/backend/dal4qnastage"
	"github.com/sneat-co/qnastage/backend/dbo4qnastage"
	"github.com/sneat-co/sneat-core-modules/spaceus/dal4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/slugs"
)

const (
	teamAskHandle          = "qnastage"
	canonicalTeamAskHandle = "askstage"
	minAskHandleBytes      = 2
	maxAskHandleBytes      = 60
)

// ClaimAskPageRequest claims or renames a Space's public Ask page handle.
type ClaimAskPageRequest struct {
	SpaceID coretypes.SpaceID `json:"spaceID"`
	Handle  string            `json:"handle"`
}

func isTeamAskHandle(handle string) bool {
	return handle == teamAskHandle || handle == canonicalTeamAskHandle
}

func askNamespace() slugs.Namespace {
	return slugs.Namespace{ExtensionID: const4qnastage.ExtensionID, Kind: "askPage"}
}

func mapAskClaimError(err error) error {
	if slugs.IsSlugTaken(err) || slugs.IsSlugReserved(err) {
		return ErrAskHandleTaken
	}
	return err
}

// ReadSpaceAskPage returns the Space's currently claimed Ask page, if any.
func (f *Facade) ReadSpaceAskPage(ctx context.Context, caller Caller, spaceID coretypes.SpaceID) (*dbo4qnastage.AskPage, error) {
	if !caller.FullSignIn || caller.UserID == "" {
		return nil, ErrUnauthenticated
	}
	if err := checkSpaceID(spaceID); err != nil {
		return nil, err
	}
	var askPage *dbo4qnastage.AskPage
	err := f.db.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		if err := askPageManager(ctx, tx, spaceID, caller.UserID); err != nil {
			return err
		}
		space, _, _, err := readSpaceRecord(ctx, tx, spaceID)
		if err != nil {
			return err
		}
		askPage = space.AskPage
		return nil
	})
	return askPage, err
}

// ClaimAskPage reserves or renames a Space's permanent Ask page handle.
func (f *Facade) ClaimAskPage(ctx context.Context, caller Caller, spaceID coretypes.SpaceID, rawHandle string) (*dbo4qnastage.AskPage, error) {
	if !caller.FullSignIn || caller.UserID == "" {
		return nil, ErrUnauthenticated
	}
	if err := checkSpaceID(spaceID); err != nil {
		return nil, err
	}
	handle := slugs.Normalize(rawHandle)
	if len(handle) < minAskHandleBytes || len(handle) > maxAskHandleBytes {
		return nil, ErrBadRequest
	}
	var askPage *dbo4qnastage.AskPage
	err := f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := askPageManager(ctx, tx, spaceID, caller.UserID); err != nil {
			return err
		}
		if spaceID == teamAskHandle {
			return ErrAskHandleTaken
		}
		space, rec, exists, err := readSpaceRecord(ctx, tx, spaceID)
		if err != nil {
			return err
		}
		if space.AskPage != nil && space.AskPage.Handle == handle {
			askPage = space.AskPage
			return nil
		}
		opts := []slugs.Option{
			slugs.WithClaimedBy(caller.UserID),
			slugs.WithReservedWords(teamAskHandle, canonicalTeamAskHandle),
		}
		if space.AskPage == nil {
			claimed, err := slugs.Claim(ctx, tx, askNamespace(), handle, string(spaceID), "space", opts...)
			if err != nil {
				return mapAskClaimError(err)
			}
			space.AskPage = &dbo4qnastage.AskPage{Handle: string(claimed), PublishedAt: f.clock().UTC()}
		} else {
			renamed, err := slugs.Rename(ctx, tx, askNamespace(), space.AskPage.Handle, handle, string(spaceID), "space", opts...)
			if err != nil {
				return mapAskClaimError(err)
			}
			space.AskPage.Handle = string(renamed)
		}
		askPage = space.AskPage
		if !exists {
			return tx.Insert(ctx, rec)
		}
		return write(ctx, tx, rec.Key(), set(space.AskPage, "askPage"))
	})
	return askPage, err
}

// ProvisionTeamAskPage reserves and publishes the handle for the existing operator Space.
func (f *Facade) ProvisionTeamAskPage(ctx context.Context, operatorUserID string) error {
	if operatorUserID == "" {
		return ErrUnauthenticated
	}
	return f.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		if err := askPageManager(ctx, tx, teamAskHandle, operatorUserID); err != nil {
			return err
		}
		space, rec, exists, err := readSpaceRecord(ctx, tx, teamAskHandle)
		if err != nil {
			return err
		}
		if space.AskPage != nil {
			_, err := f.resolveAskPage(ctx, tx, teamAskHandle, false)
			return err
		}
		if _, err := slugs.Claim(ctx, tx, askNamespace(), teamAskHandle, teamAskHandle, "space", slugs.WithClaimedBy(operatorUserID)); err != nil {
			if slugs.IsSlugTaken(err) {
				return ErrAskHandleTaken
			}
			return err
		}
		space.AskPage = &dbo4qnastage.AskPage{Handle: teamAskHandle, PublishedAt: f.clock().UTC()}
		if !exists {
			return tx.Insert(ctx, rec)
		}
		return write(ctx, tx, rec.Key(), set(space.AskPage, "askPage"))
	})
}

func askPageManager(ctx context.Context, tx dal.ReadTransaction, spaceID coretypes.SpaceID, userID string) error {
	space, _, err := dal4spaceus.ReadSpaceManagerInSession(ctx, tx, spaceID, userID)
	if dal4spaceus.IsNotSpaceManager(err) {
		return ErrAskPageNotFound
	}
	if err != nil {
		return err
	}
	if space.Data.Status != dbmodels.StatusActive {
		return ErrAskPageNotFound
	}
	return nil
}

func (f *Facade) resolveAskPage(ctx context.Context, tx dal.ReadTransaction, handle string, checkPublished bool) (coretypes.SpaceID, error) {
	if handle == "" || slugs.Normalize(handle) != handle {
		return "", ErrAskPageNotFound
	}
	claim, err := slugs.Resolve(ctx, tx, askNamespace(), handle)
	if slugs.IsSlugNotFound(err) && handle == canonicalTeamAskHandle {
		// Allow /ask/askstage to resolve to the existing "qnastage" operator
		// Space without requiring a database slug migration.
		claim, err = slugs.Resolve(ctx, tx, askNamespace(), teamAskHandle)
	}
	if slugs.IsSlugNotFound(err) {
		return "", ErrAskPageNotFound
	}
	if err != nil {
		return "", err
	}
	spaceID := coretypes.SpaceID(claim.TargetID)
	if claim.Tombstoned || claim.TargetKind != "space" || coretypes.ValidateSpaceID(spaceID) != nil ||
		(isTeamAskHandle(handle) != (spaceID == teamAskHandle)) {
		return "", ErrAskPageNotFound
	}
	page := new(dbo4qnastage.SpaceDbo)
	rec := record.NewRecordWithData(dal4qnastage.NewSpaceRecordKey(spaceID), page)
	if err := mustGet(ctx, tx, rec, ErrAskPageNotFound); err != nil {
		return "", err
	}
	handleMatches := page.AskPage != nil && (page.AskPage.Handle == handle || (handle == canonicalTeamAskHandle && page.AskPage.Handle == teamAskHandle))
	if !handleMatches || page.AskPage.PublishedAt.IsZero() {
		return "", ErrAskPageNotFound
	}
	if !checkPublished {
		return spaceID, nil
	}
	space := dbo4spaceus.NewSpaceEntry(spaceID)
	if err := mustGet(ctx, tx, space.Record, ErrAskPageNotFound); err != nil {
		return "", err
	}
	if space.Data.Status != dbmodels.StatusActive {
		return "", ErrAskPageNotFound
	}
	return spaceID, nil
}
