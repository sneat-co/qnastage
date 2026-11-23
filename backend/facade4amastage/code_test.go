package facade4amastage

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/amastage/backend/dal4amastage"
	"github.com/sneat-co/sneat-go-core/slugs"
)

func (e *env) claim(code, target string) {
	e.t.Helper()
	if err := e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		_, err := slugs.Claim(ctx, tx, showSlugNamespace(), code, target, "show")
		return err
	}); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) retire(code string) {
	e.t.Helper()
	if err := e.db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return slugs.Release(ctx, tx, showSlugNamespace(), code)
	}); err != nil {
		e.t.Fatal(err)
	}
}

// Appendix D: a found code is kept 60 s, so a code retired meanwhile is
// still answered until then; an unknown code is not remembered.
func TestResolveCode_KeepsAFoundCodeFor60Seconds(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	show := e.createShow()
	if got, err := e.f.ResolveCode(ctx, show.Code); err != nil || got != testShow {
		t.Fatalf("resolve = %+v, %v", got, err)
	}
	e.retire(show.Code)
	e.clock.t = e.clock.t.Add(codeMemoryTTL - time.Millisecond)
	if got, err := e.f.ResolveCode(ctx, show.Code); err != nil || got != testShow {
		t.Fatalf("within 60 s = %+v, %v", got, err)
	}
	e.clock.t = e.clock.t.Add(time.Millisecond)
	_, err := e.f.ResolveCode(ctx, show.Code)
	wantErr(t, err, ErrShowNotFound)

	_, err = e.f.ResolveCode(ctx, "bbbbbb")
	wantErr(t, err, ErrShowNotFound)
	later, _ := e.createShowWith(otherRequestID)
	e.claim("bbbbbb", "space1/"+later.ShowID)
	if got, err := e.f.ResolveCode(ctx, "bbbbbb"); err != nil || got != later {
		t.Fatalf("an unknown code was remembered: %+v, %v", got, err)
	}
}

// Astra's review: the 60 s run from when the read began. A read that found
// the code claimed and was answered late, after the code was retired, keeps
// it only until 60 s after the read began; a read that took 60 s keeps
// nothing; an older read finishing last does not move the start back.
func TestResolveCode_TheMemoryStartsWhenTheReadBegins(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	show := e.createShow()
	slow := func(d time.Duration) *Facade {
		db := &afterReadDB{inner: e.db, after: func() { e.retire(show.Code); e.clock.t = e.clock.t.Add(d) }}
		return e.facade(db)
	}
	f := slow(50 * time.Second) // the read ends 50 s after it began
	if got, err := f.ResolveCode(ctx, show.Code); err != nil || got != testShow {
		t.Fatalf("resolve = %+v, %v", got, err)
	}
	e.clock.t = e.clock.t.Add(10*time.Second - time.Millisecond)
	if _, err := f.ResolveCode(ctx, show.Code); err != nil {
		t.Fatalf("59.999 s after the read began: %v", err)
	}
	e.clock.t = e.clock.t.Add(time.Millisecond)
	_, err := f.ResolveCode(ctx, show.Code)
	wantErr(t, err, ErrShowNotFound) // not 60 s after the late answer

	e = newEnv(t)
	show = e.createShow()
	f = slow(codeMemoryTTL)
	if _, err := f.ResolveCode(ctx, show.Code); err != nil {
		t.Fatal(err)
	}
	if len(f.codes.codes) != 0 {
		t.Fatalf("a read that took 60 s was kept: %v", f.codes.codes)
	}

	m := newCodeMemory()
	now := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	m.put("aaaaaa", testShow, now.Add(10*time.Second), now.Add(11*time.Second))
	m.put("aaaaaa", testShow, now, now.Add(12*time.Second)) // began earlier, answered later
	if m.codes["aaaaaa"].at != now.Add(10*time.Second) {
		t.Fatalf("an older read moved the start: %v", m.codes)
	}
	m.put("aaaaaa", testShow, now.Add(20*time.Second), now.Add(21*time.Second))
	if m.codes["aaaaaa"].at != now.Add(20*time.Second) {
		t.Fatalf("a newer read did not renew: %v", m.codes)
	}
}

func TestCodeMemory_Bounded(t *testing.T) {
	m := newCodeMemory()
	m.max = 2
	now := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	a, b, c := dal4amastage.ShowRef{SpaceID: "s", ShowID: "a"}, dal4amastage.ShowRef{SpaceID: "s", ShowID: "b"}, dal4amastage.ShowRef{SpaceID: "s", ShowID: "c"}
	at := func(d time.Duration) time.Time { return now.Add(d) }
	m.put("aaaaaa", a, now, now)
	m.put("bbbbbb", b, at(30*time.Second), at(30*time.Second))
	m.put("cccccc", c, at(40*time.Second), at(40*time.Second)) // full, nothing expired: not kept
	if _, ok := m.get("cccccc", now.Add(40*time.Second)); ok || len(m.codes) != 2 {
		t.Fatalf("a full memory grew: %v", m.codes)
	}
	m.put("cccccc", c, at(61*time.Second), at(61*time.Second)) // "aaaaaa" expired: dropped, "cccccc" kept
	if got, ok := m.get("cccccc", now.Add(61*time.Second)); !ok || got != c || len(m.codes) != 2 {
		t.Fatalf("memory = %v", m.codes)
	}
	if _, ok := m.get("aaaaaa", now.Add(61*time.Second)); ok {
		t.Fatal("an expired code was answered")
	}
}

func TestReadsByCode(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	show := e.createShow()
	e.approvedQuestions(101)
	live, err := e.f.LiveByCode(ctx, show.Code)
	want, _ := e.f.Live(ctx, testShow)
	if err != nil || !reflect.DeepEqual(live, want) {
		t.Fatalf("live by code = %+v, %v; want %+v", live, err, want)
	}
	list, err := e.f.ListByCode(ctx, show.Code, 101)
	wantList, _ := e.f.List(ctx, testShow, 101)
	if err != nil || !reflect.DeepEqual(list, wantList) || list.NotYet {
		t.Fatalf("list by code = %+v, %v", list, err)
	}
	page, err := e.f.PageByCode(ctx, show.Code, 0, 101)
	wantPage, _ := e.f.Page(ctx, testShow, 0, 101)
	if err != nil || !reflect.DeepEqual(page, wantPage) || len(page.Entries) != 100 {
		t.Fatalf("page by code = %+v, %v", page, err)
	}
	for name, read := range map[string]func() error{
		"live": func() error { _, err := e.f.LiveByCode(ctx, "999999"); return err },
		"list": func() error { _, err := e.f.ListByCode(ctx, "999999", 0); return err },
		"page": func() error { _, err := e.f.PageByCode(ctx, "999999", 0, 0); return err },
	} {
		if err := read(); err != ErrShowNotFound {
			t.Fatalf("%s for an unknown code: %v", name, err)
		}
	}
}
