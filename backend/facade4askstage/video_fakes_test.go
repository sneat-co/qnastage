package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sneat-co/sneat-core-modules/aigateway"
	"github.com/sneat-co/sneat-images/backend/blob4media"
)

// TestMain is the network guard: no test of this package may reach any
// network, so no real AI, speech or media API can be called. Every HTTP
// request and every dial fails the run.
func TestMain(m *testing.M) {
	guard := &netGuard{}
	http.DefaultTransport = guard
	http.DefaultClient.Transport = guard
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(context.Context, string, string) (net.Conn, error) {
		guard.hit("dns")
		return nil, errNetwork
	}}
	code := m.Run()
	if guard.calls > 0 {
		fmt.Fprintf(os.Stderr, "network guard: %d network calls were attempted\n", guard.calls)
		code = 1
	}
	os.Exit(code)
}

var errNetwork = errors.New("network guard: no network in tests")

type netGuard struct {
	mu    sync.Mutex
	calls int
}

func (g *netGuard) hit(string) {
	g.mu.Lock()
	g.calls++
	g.mu.Unlock()
}

func (g *netGuard) RoundTrip(r *http.Request) (*http.Response, error) {
	g.hit(r.URL.String())
	return nil, errNetwork
}

func TestNetGuard_RefusesHTTP(t *testing.T) {
	g := &netGuard{}
	if _, err := (&http.Client{Transport: g}).Get("https://eu-speech.googleapis.com/"); !errors.Is(err, errNetwork) || g.calls != 1 {
		t.Fatalf("guard let a request through: %v", err)
	}
	if http.DefaultTransport == nil {
		t.Fatal("no guard")
	}
	if _, ok := http.DefaultTransport.(*netGuard); !ok {
		t.Fatal("the default transport is not the guard")
	}
	pg := http.DefaultTransport.(*netGuard)
	pg.mu.Lock()
	before := pg.calls
	pg.mu.Unlock()
	if _, err := net.DefaultResolver.LookupHost(context.Background(), "example.invalid"); err == nil {
		t.Fatal("a lookup passed the guard")
	}
	pg.mu.Lock()
	if pg.calls == before {
		t.Error("the lookup was not counted")
	}
	pg.calls = before // this test's own attempt is not a leak
	pg.mu.Unlock()
}

// fakeStore is blob4media.Store in memory: it hands out links and records
// deletes; files is the bytes store it deletes from.
type fakeStore struct {
	mu       sync.Mutex
	files    *fakeFiles
	uploads  []string
	deleted  []string
	failLink int // fail the n-th link (1-based)
	failDel  bool
	reads    int
	inspects int
}

func (s *fakeStore) BeginResumableUpload(_ context.Context, key, contentType string, expires time.Time) (blob4media.UploadCapability, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.uploads = append(s.uploads, key)
	if s.failLink == len(s.uploads) {
		return blob4media.UploadCapability{}, errFault
	}
	return blob4media.UploadCapability{URL: "https://r2.test/" + key, Method: http.MethodPut, Headers: map[string]string{"Content-Type": contentType}, ExpiresAt: expires}, nil
}

func (s *fakeStore) BeginRead(context.Context, string, int64, time.Time) (blob4media.ReadCapability, error) {
	s.reads++
	return blob4media.ReadCapability{}, errors.New("no read links: the gate reads")
}

func (s *fakeStore) InspectImage(context.Context, string, int64) (blob4media.ImageInfo, error) {
	s.inspects++
	return blob4media.ImageInfo{}, errors.New("not used")
}

func (s *fakeStore) Delete(_ context.Context, key string, _ int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failDel {
		return errFault
	}
	s.deleted = append(s.deleted, key)
	s.files.remove(key)
	return nil
}

func (s *fakeStore) wasDeleted(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range s.deleted {
		if k == key {
			return true
		}
	}
	return false
}

// fakeFiles is ClipFiles in memory, with store tags.
type fakeFiles struct {
	mu        sync.Mutex
	b         map[string][]byte
	tag       map[string]string
	n         int
	failRead  string // a key whose read fails
	failWrite string // a key prefix whose create fails
	writes    []string
}

func newFakeFiles() *fakeFiles {
	return &fakeFiles{b: map[string][]byte{}, tag: map[string]string{}}
}

func (f *fakeFiles) put(key string, b []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	f.b[key], f.tag[key] = b, fmt.Sprintf(`"tag%d"`, f.n)
}

func (f *fakeFiles) remove(key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.b, key)
	delete(f.tag, key)
}

func (f *fakeFiles) has(key string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.b[key]
	return ok
}

func (f *fakeFiles) ReadCapped(_ context.Context, key string, max int64) ([]byte, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failRead != "" && strings.HasSuffix(key, f.failRead) {
		return nil, "", errFault
	}
	b, ok := f.b[key]
	if !ok {
		return nil, "", ErrClipMissing
	}
	return b[:min(int64(len(b)), max)], f.tag[key], nil
}

func (f *fakeFiles) CreateOnly(_ context.Context, key, _ string, b []byte) (string, error) {
	if f.failWrite != "" && strings.HasSuffix(key, f.failWrite) {
		return "", errFault
	}
	f.mu.Lock()
	_, exists := f.b[key]
	f.writes = append(f.writes, key)
	f.mu.Unlock()
	if exists {
		return "", errors.New("exists")
	}
	f.put(key, b)
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tag[key], nil
}

// spyWriter is a QuestionWriter that records each call: a stand-in for a
// real AI provider, so a test can prove whether a clip reached it.
type spyWriter struct {
	mu    sync.Mutex
	calls []QuestionWriterInput
	text  string
	err   error
	wait  bool // block until the context ends
}

func (w *spyWriter) WriteQuestion(ctx context.Context, in QuestionWriterInput) (string, error) {
	w.mu.Lock()
	w.calls = append(w.calls, in)
	w.mu.Unlock()
	if w.wait {
		<-ctx.Done()
		return "", ctx.Err()
	}
	return w.text, w.err
}

func (w *spyWriter) n() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.calls)
}

// spySpeech and spyGateway stand in for the speech service and the AI
// gateway behind GatewayQuestionWriter.
type spySpeech struct {
	endpoint string
	words    string
	err      error
	calls    int
}

func (s *spySpeech) Endpoint() string { return s.endpoint }

func (s *spySpeech) Transcribe(context.Context, []byte, int) (string, error) {
	s.calls++
	return s.words, s.err
}

type spyGateway struct {
	req   []aigateway.Request
	text  string
	err   error
	calls int
}

func (g *spyGateway) Complete(_ context.Context, req aigateway.Request) (aigateway.Response, error) {
	g.calls++
	g.req = append(g.req, req)
	return aigateway.Response{Text: g.text}, g.err
}
