package facade4qnastage

import (
	"context"
	"sync"
	"time"

	"github.com/sneat-co/qnastage/backend/dal4qnastage"
)

const (
	// codeMemoryTTL is how long an instance keeps a found code (Appendix D:
	// "A found code is kept in the instance's memory for 60 s").
	codeMemoryTTL = 60 * time.Second
	// codeMemoryMax bounds the codes one instance keeps.
	codeMemoryMax = 10000
)

// codeMemory keeps found codes for 60 s in this instance's memory; nothing
// is stored. Unknown codes are not remembered (Appendix D). When it is full
// it drops expired codes, and if it is still full a code is answered without
// being kept.
type codeMemory struct {
	mu    sync.Mutex
	codes map[string]codeEntry
	max   int
}

type codeEntry struct {
	show dal4qnastage.ShowRef
	at   time.Time
}

func newCodeMemory() *codeMemory {
	return &codeMemory{codes: map[string]codeEntry{}, max: codeMemoryMax}
}

func (m *codeMemory) get(code string, now time.Time) (dal4qnastage.ShowRef, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.codes[code]
	if !ok || now.Sub(e.at) >= codeMemoryTTL {
		return dal4qnastage.ShowRef{}, false
	}
	return e.show, true
}

// put keeps a code found by a read that began at readAt, until readAt+60 s.
// A read that took 60 s or more keeps nothing, and a slower read never
// moves an entry's start back to before a later one's.
func (m *codeMemory) put(code string, show dal4qnastage.ShowRef, readAt, now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if now.Sub(readAt) >= codeMemoryTTL {
		return
	}
	if e, ok := m.codes[code]; ok && !e.at.Before(readAt) {
		return
	}
	if len(m.codes) >= m.max {
		for c, e := range m.codes {
			if now.Sub(e.at) >= codeMemoryTTL {
				delete(m.codes, c)
			}
		}
		if len(m.codes) >= m.max {
			return
		}
	}
	m.codes[code] = codeEntry{show: show, at: readAt}
}

// LiveByCode answers the route board/{code}/live (Appendix P): the show
// code is resolved (Sheet D), then T6. An unknown or retired code answers
// ErrShowNotFound.
func (f *Facade) LiveByCode(ctx context.Context, code string) (*LiveAnswer, error) {
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return nil, err
	}
	return f.Live(ctx, show)
}

// ListByCode answers the route board/{code}/list/{V} (Appendix P, rule
// S2): the show code is resolved, then T6b.
func (f *Facade) ListByCode(ctx context.Context, code string, version int) (*ListAnswer, error) {
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return nil, err
	}
	return f.List(ctx, show, version)
}

// PageByCode answers the route board/{code}/page/{k}/{V} (Appendix P, rule
// S3): the show code is resolved, then T6c.
func (f *Facade) PageByCode(ctx context.Context, code string, k, version int) (*PageAnswer, error) {
	show, err := f.ResolveCode(ctx, code)
	if err != nil {
		return nil, err
	}
	return f.Page(ctx, show, k, version)
}
