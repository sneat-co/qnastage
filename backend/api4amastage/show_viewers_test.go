package api4amastage

import (
	"context"
	"net/http"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/amastage/backend/dbo4amastage"
	f "github.com/sneat-co/amastage/backend/facade4amastage"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/stretchr/testify/require"
)

// viewersHTTPPort lists the show's viewers with their contact names.
type viewersHTTPPort struct{ staffHTTPPort }

func (*viewersHTTPPort) RoleHolderBriefs(context.Context, dal.ReadSession, dal4amastage.ShowRef, string) ([]f.RoleHolderBrief, error) {
	return []f.RoleHolderBrief{{ContactID: "contact1", Name: "Ann Viewer"}}, nil
}

// showViewersScenario: GET show_viewers for the owner, and not found for a
// member who is neither host nor owner/admin.
func showViewersScenario(t *testing.T) []recorded {
	e := newEnv(t)
	o := options(e.clock, 2)
	o.StaffGrants = &viewersHTTPPort{}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	s := e.storedShow(showID)
	s.Level = &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}
	require.NoError(t, e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4amastage.NewShowKey(testShow), s))
	}))
	path := PathShowViewers + "?code=" + e.code
	return []recorded{
		{"show_viewers", e.must(http.MethodGet, path, uidOwner, "")},
		{"show_viewers_not_found", e.do(http.MethodGet, path, uidMember, "")},
	}
}

func TestShowViewersRoute(t *testing.T) {
	r := showViewersScenario(t)
	require.JSONEq(t, `{"viewers":[{"contactID":"contact1","name":"Ann Viewer"}],"limit":20}`, r[0].w.Body.String())
	require.Equal(t, http.StatusNotFound, r[1].w.Code)
}

// contactsHTTPSearch is the host's Contactus search.
type contactsHTTPSearch struct{ f.SpaceContacts }

func (contactsHTTPSearch) SearchContacts(context.Context, coretypes.SpaceID, f.ContactSearchFilter) ([]f.RoleHolderBrief, error) {
	return []f.RoleHolderBrief{{ContactID: "contact2", Name: "Annie Picked"}}, nil
}

// showContactsScenario: the owner searches the Space's people; a short query
// is a bad request; a member who is not host, owner or admin gets not found.
func showContactsScenario(t *testing.T) []recorded {
	e := newEnv(t)
	o := options(e.clock, 2)
	o.StaffGrants, o.Contacts = &viewersHTTPPort{}, contactsHTTPSearch{}
	e.api = New(func(context.Context) (dal.DB, error) { return e.db, nil }, o)
	s := e.storedShow(showID)
	s.Level = &dbo4amastage.ShowLevel{Kind: dbo4amastage.LevelVideo}
	require.NoError(t, e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, record.NewRecordWithData(dal4amastage.NewShowKey(testShow), s))
	}))
	path := PathShowContacts + "?code=" + e.code + "&q="
	return []recorded{
		{"show_contacts", e.must(http.MethodGet, path+"An", uidOwner, "")},
		{"show_contacts_short_query", e.do(http.MethodGet, path+"A", uidOwner, "")},
		{"show_contacts_not_found", e.do(http.MethodGet, path+"An", uidMember, "")},
	}
}

func TestShowContactsRoute(t *testing.T) {
	r := showContactsScenario(t)
	require.JSONEq(t, `{"contacts":[{"contactID":"contact2","name":"Annie Picked"}]}`, r[0].w.Body.String())
	require.Equal(t, http.StatusBadRequest, r[1].w.Code)
	require.Equal(t, http.StatusNotFound, r[2].w.Code)
}
