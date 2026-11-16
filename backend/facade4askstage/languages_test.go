package facade4askstage

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/askstage/backend/dal4askstage"
	"github.com/sneat-co/askstage/backend/dbo4askstage"
)

// Every languages rule through the request DTOs' Validate, called directly.
func TestRequests_ValidateLanguages(t *testing.T) {
	edit := EditShowRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: testShow.ShowID}}
	for name, tc := range map[string]struct {
		langs []string
		ok    bool
	}{
		"one":          {[]string{"en"}, true},
		"five":         {[]string{"en", "de", "fr", "es", "it"}, true},
		"empty":        {[]string{}, false},
		"too many":     {[]string{"en", "de", "fr", "es", "it", "pt"}, false},
		"unknown code": {[]string{"en", "xx"}, false},
		"upper case":   {[]string{"EN"}, false},
		"region":       {[]string{"en-US"}, false},
		"duplicates":   {[]string{"de", "en", "de"}, false},
	} {
		create := createReq(rid(0))
		create.Languages = tc.langs
		edit.Languages = tc.langs
		for which, err := range map[string]error{"create": create.Validate(), "edit": edit.Validate()} {
			if tc.ok != (err == nil) || (err != nil && (!errors.Is(err, ErrBadRequest) || !errors.Is(err, dbo4askstage.ErrInvalidLanguages))) {
				t.Fatalf("%s %s: Validate = %v", which, name, err)
			}
		}
	}
	// Create needs languages (CreateShow fills ["en"] first); an edit that
	// gives none keeps the plan's.
	if err := createReq(rid(0)).Validate(); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("create without languages: %v", err)
	}
	if err := createReq(rid(0)).normalized().Validate(); err != nil {
		t.Fatalf("create normalised: %v", err)
	}
	edit.Languages = nil
	if err := edit.Validate(); err != nil {
		t.Fatalf("edit without languages: %v", err)
	}
	for name, bad := range map[string]EditShowRequest{"title": {Title: strp("")}, "level": {Level: strp("audio")}} {
		if err := bad.Validate(); !errors.Is(err, ErrBadRequest) {
			t.Fatalf("edit %s: %v", name, err)
		}
	}
}

// The record's own Validate runs before every write of its languages, even
// when a request was not checked (dalgo2memory never calls Validate, so
// the writers call it themselves; this calls them with a bad record).
func TestShowWrites_ValidateTheRecord(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	bad := &dbo4askstage.ShowDbo{Kind: dbo4askstage.ShowKind, Languages: []string{"EN", "EN"}}
	err := e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return insertShow(ctx, tx, testShow, bad)
	})
	if !errors.Is(err, ErrBadRequest) || !errors.Is(err, dbo4askstage.ErrInvalidLanguages) || exists(t, e.db, dal4askstage.NewShowKey(testShow)) {
		t.Fatalf("insert of a bad record: %v", err)
	}
	e.plan(testRequestID)
	err = e.db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return writeShow(ctx, tx, testShow, bad, set(bad.Languages, dbo4askstage.FieldLanguages))
	})
	if !errors.Is(err, dbo4askstage.ErrInvalidLanguages) {
		t.Fatalf("write of a bad record: %v", err)
	}
	if s := readRecord[dbo4askstage.ShowDbo](t, e.db, dal4askstage.NewShowKey(testShow)); !reflect.DeepEqual(s.Languages, []string{"en"}) {
		t.Fatalf("stored = %v", s.Languages)
	}
}

func TestCreateShow_Languages(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	// Left out (an old client): English.
	p := e.plan(rid(0))
	if !reflect.DeepEqual(p.Languages, []string{"en"}) {
		t.Fatalf("default languages = %v", p.Languages)
	}
	// Given: normalised, stored and answered in its order.
	req := createReq(rid(1))
	req.Languages = []string{"PT", "en", "pt"}
	e.clock.tick()
	p, created, err := e.f.CreateShow(ctx, organiser, req)
	if err != nil || !created || !reflect.DeepEqual(p.Languages, []string{"pt", "en"}) {
		t.Fatalf("create = %+v, %v, %v", p, created, err)
	}
	s := readRecord[dbo4askstage.ShowDbo](t, e.db, dal4askstage.NewShowKey(dal4askstage.ShowRef{SpaceID: p.SpaceID, ShowID: p.ID}))
	if !reflect.DeepEqual(s.Languages, []string{"pt", "en"}) {
		t.Fatalf("stored languages = %v", s.Languages)
	}
	// Refused, nothing made.
	for name, langs := range map[string][]string{"empty": {}, "unknown": {"zz"}, "too many": {"en", "de", "fr", "es", "it", "nl"}} {
		req := createReq(rid(2))
		req.Languages = langs
		e.clock.tick()
		if _, _, err := e.f.CreateShow(ctx, organiser, req); !errors.Is(err, ErrBadRequest) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	// A repeat returns the first show whatever it carries.
	req.Languages = []string{"zz"}
	again, created, err := e.f.CreateShow(ctx, organiser, req)
	if err != nil || created || !reflect.DeepEqual(again.Languages, []string{"pt", "en"}) {
		t.Fatalf("repeat = %+v, %v, %v", again, created, err)
	}
}

func TestEditShow_Languages(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	p := e.plan(testRequestID)
	req := ShowRequest{SpaceID: testShow.SpaceID, ShowID: p.ID}
	edited, err := e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: req, Languages: []string{"DE", "fr"}})
	if err != nil || !reflect.DeepEqual(edited.Languages, []string{"de", "fr"}) || edited.Title != p.Title {
		t.Fatalf("edit = %+v, %v", edited, err)
	}
	if s := readRecord[dbo4askstage.ShowDbo](t, e.db, dal4askstage.NewShowKey(testShow)); !reflect.DeepEqual(s.Languages, []string{"de", "fr"}) {
		t.Fatalf("stored = %v", s.Languages)
	}
	// Left out: kept. The same list (after normalising) writes nothing.
	if edited, err = e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: req, Title: strp("New title")}); err != nil || !reflect.DeepEqual(edited.Languages, []string{"de", "fr"}) {
		t.Fatalf("edit = %+v, %v", edited, err)
	}
	counted := &faultyDB{inner: e.db}
	if _, err = e.facade(counted).EditShow(ctx, organiser, EditShowRequest{ShowRequest: req, Languages: []string{"de", "FR", "de"}}); err != nil || counted.ops != 1 {
		t.Fatalf("an unchanged edit: %v, %d storage operations, want the 1 read", err, counted.ops)
	}
	for name, langs := range map[string][]string{"empty": {}, "unknown": {"xx"}, "too many": {"en", "de", "fr", "es", "it", "nl"}} {
		_, err := e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: req, Languages: langs})
		if !errors.Is(err, ErrBadRequest) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	// A published show is not a plan: the languages are fixed with the level.
	e.publishPlan(testShow)
	_, err = e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: req, Languages: []string{"en"}})
	wantErr(t, err, ErrShowNotFound)
}

// A show stored before languages existed has none: every answer carries an
// empty list (not set), and an edit sets one.
func TestLanguages_OldRecordReadsAsNotSet(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	p := e.plan(testRequestID)
	e.dropLanguages()
	if strings.Contains(raw(t, e.db, dal4askstage.NewShowKey(testShow)), "languages") {
		t.Fatalf("the old record still holds languages: %s", raw(t, e.db, dal4askstage.NewShowKey(testShow)))
	}
	byCode, err := e.f.ShowByCode(ctx, organiser, p.Code)
	if err != nil || byCode.Languages == nil || len(byCode.Languages) != 0 {
		t.Fatalf("show_by_code languages = %#v, %v", byCode, err)
	}
	shows, err := e.f.PlanningShows(ctx, organiser, testShow.SpaceID)
	if err != nil || len(shows) != 1 || shows[0].Languages == nil || len(shows[0].Languages) != 0 {
		t.Fatalf("planning_shows = %v, %v", shows, err)
	}
	if shows, err := e.f.PlanningShowsInLanguage(ctx, organiser, testShow.SpaceID, "en"); err != nil || len(shows) != 0 {
		t.Fatalf("an old show matched a language: %v, %v", shows, err)
	}
	// An edit that leaves the languages keeps them unset.
	if edited, err := e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: p.ID}, Title: strp("Renamed")}); err != nil || len(edited.Languages) != 0 {
		t.Fatalf("title edit of an old show = %+v, %v", edited, err)
	}
	edited, err := e.f.EditShow(ctx, organiser, EditShowRequest{ShowRequest: ShowRequest{SpaceID: testShow.SpaceID, ShowID: p.ID}, Languages: []string{"en"}})
	if err != nil || !reflect.DeepEqual(edited.Languages, []string{"en"}) {
		t.Fatalf("edit = %+v, %v", edited, err)
	}
	// The public header too.
	e.publishPlan(testShow)
	e.dropLanguages()
	live, err := e.f.LiveByCode(ctx, p.Code)
	if err != nil || live.Header.Languages == nil || len(live.Header.Languages) != 0 {
		t.Fatalf("live header = %#v, %v", live, err)
	}
}

func TestLive_HeaderCarriesLanguages(t *testing.T) {
	e := planEnv(t)
	req := createReq(testRequestID)
	req.Languages = []string{"de", "en"}
	show, _ := e.createShowFrom(req)
	live, err := e.f.Live(context.Background(), show)
	if err != nil || !reflect.DeepEqual(live.Header.Languages, []string{"de", "en"}) {
		t.Fatalf("live header = %+v, %v", live, err)
	}
}

func TestPlanningShowsInLanguage(t *testing.T) {
	ctx := context.Background()
	e := planEnv(t)
	mk := func(n int, langs ...string) *PlannedShow {
		req := createReq(rid(n))
		req.Languages = langs
		e.clock.tick()
		p, _, err := e.f.CreateShow(ctx, organiser, req)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	en := mk(0, "en")
	deEn := mk(1, "de", "en")
	pt := mk(2, "pt")
	e.publishPlan(dal4askstage.ShowRef{SpaceID: deEn.SpaceID, ShowID: deEn.ID}) // a scheduled show is filtered too
	ids := func(lang string) []string {
		t.Helper()
		shows, err := e.f.PlanningShowsInLanguage(ctx, organiser, testShow.SpaceID, lang)
		if err != nil || shows == nil {
			t.Fatalf("language %q: %v, %v", lang, shows, err)
		}
		var got []string
		for _, s := range shows {
			got = append(got, s.ID)
		}
		return got
	}
	for lang, want := range map[string][]string{
		"":   {pt.ID, deEn.ID, en.ID},
		"en": {deEn.ID, en.ID},
		"EN": {deEn.ID, en.ID},
		"de": {deEn.ID},
		"pt": {pt.ID},
		"fr": nil, // no match: an empty list
	} {
		if got := ids(lang); !reflect.DeepEqual(got, want) {
			t.Fatalf("language %q: %v, want %v", lang, got, want)
		}
	}
	for _, bad := range []string{"xx", "en-US", "english", " en"} {
		_, err := e.f.PlanningShowsInLanguage(ctx, organiser, testShow.SpaceID, bad)
		wantErr(t, err, ErrBadRequest)
		if strings.Contains(err.Error(), bad) {
			t.Fatalf("the error %q echoes %q", err, bad)
		}
	}
	// The filter is checked after the caller: a stranger learns nothing from it.
	if _, err := e.f.PlanningShowsInLanguage(ctx, Caller{UserID: "u_stranger"}, testShow.SpaceID, "xx"); !errors.Is(err, ErrShowNotFound) {
		t.Fatalf("stranger: %v", err)
	}
	// A filtered-out show costs no calendar read.
	counted := &countingHappenings{inner: newFakeCalendar(e.db)}
	f := newFacade(e.db, Options{Now: e.clock.now, SpaceRoles: defaultSpaceRoles(), Happenings: counted})
	if shows, err := f.PlanningShowsInLanguage(ctx, organiser, testShow.SpaceID, "pt"); err != nil || len(shows) != 1 || !reflect.DeepEqual(counted.asked, []string{pt.ID}) {
		t.Fatalf("filtered list: %v, %v, calendar reads %v", shows, err, counted.asked)
	}
}

// dropLanguages rewrites testShow as a record stored before languages
// existed. The memory store runs a record's Validate on writes (as
// dalgo2firestore does on inserts), and the record refuses no languages, so
// the old record is written as a plain map without the field.
func (e *env) dropLanguages() {
	e.t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(raw(e.t, e.db, dal4askstage.NewShowKey(testShow))), &m); err != nil {
		e.t.Fatal(err)
	}
	delete(m, "languages")
	e.setRecord(dal4askstage.NewShowKey(testShow), m)
}
