package facade4askstage

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/sneat-co/sneat-core-modules/aigateway"
)

// fakeStore is ClipUploadStore in memory: it hands out links and records
// deletes; files is the bytes store it deletes from.
type fakeStore struct {
	mu       sync.Mutex
	files    *fakeFiles
	uploads  []string
	deleted  []string
	failLink int // fail the n-th link (1-based)
	failDel  bool
}

func (s *fakeStore) BeginResumableUpload(_ context.Context, key, contentType string, expires time.Time) (UploadLink, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.uploads = append(s.uploads, key)
	if s.failLink == len(s.uploads) {
		return UploadLink{}, errFault
	}
	return UploadLink{URL: "https://r2.test/" + key, Method: http.MethodPut, Headers: map[string]string{"Content-Type": contentType}, ExpiresAt: expires}, nil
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
