package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/pgmod/logservice/internal/store"
)

type mockStore struct {
	mu          sync.Mutex
	initialized map[string]bool
	messages    map[string][]store.Message
}

func newMockStore() *mockStore {
	return &mockStore{
		initialized: make(map[string]bool),
		messages:    make(map[string][]store.Message),
	}
}

func (m *mockStore) Save(_ context.Context, msg store.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.messages[msg.Topic] = append([]store.Message{msg}, m.messages[msg.Topic]...)
	return nil
}

func (m *mockStore) List(_ context.Context, topic string) ([]store.Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.messages[topic], nil
}

func (m *mockStore) Init(_ context.Context, topic string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.initialized[topic] = true
	return nil
}

func (m *mockStore) IsInitialized(_ context.Context, topic string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.initialized[topic], nil
}

func TestUninitializedEndpointReturns404(t *testing.T) {
	st := newMockStore()
	srv := New(st, nil, []byte("<html></html>"))

	// POST to uninitialized topic
	req := httptest.NewRequest(http.MethodPost, "/repo1", bytes.NewBufferString("hello world"))
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected status 404 for uninitialized topic, got %d", w.Code)
	}

	// PUT to uninitialized topic
	req = httptest.NewRequest(http.MethodPut, "/repo1", bytes.NewBufferString("hello world"))
	w = httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected status 404 for uninitialized topic on PUT, got %d", w.Code)
	}

	// GET /api/messages for uninitialized topic
	req = httptest.NewRequest(http.MethodGet, "/api/messages?topic=repo1", nil)
	w = httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected status 404 for GET uninitialized topic, got %d", w.Code)
	}
}

func TestInitializeEndpointWithPostInit(t *testing.T) {
	st := newMockStore()
	srv := New(st, nil, []byte("<html></html>"))

	// POST "init"
	req := httptest.NewRequest(http.MethodPost, "/my-repo", bytes.NewBufferString("init\n"))
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200 on init, got %d (body: %s)", w.Code, w.Body.String())
	}

	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to parse init response: %v", err)
	}
	if resp["status"] != "ok" || resp["topic"] != "my-repo" {
		t.Fatalf("unexpected init response: %v", resp)
	}

	// Verify topic is initialized
	isInit, _ := st.IsInitialized(context.Background(), "my-repo")
	if !isInit {
		t.Fatalf("expected topic to be initialized in store")
	}

	// No message should be saved from init request
	msgs, _ := st.List(context.Background(), "my-repo")
	if len(msgs) != 0 {
		t.Fatalf("expected no messages saved for init request, got %d", len(msgs))
	}

	// Now send actual message to initialized topic
	req = httptest.NewRequest(http.MethodPost, "/my-repo", bytes.NewBufferString("build passed"))
	w = httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200 on message publish, got %d", w.Code)
	}

	// Verify message was stored
	msgs, _ = st.List(context.Background(), "my-repo")
	if len(msgs) != 1 || msgs[0].Message != "build passed" {
		t.Fatalf("expected 1 message stored, got %+v", msgs)
	}

	// GET /api/messages for initialized topic should return 200
	req = httptest.NewRequest(http.MethodGet, "/api/messages?topic=my-repo", nil)
	w = httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200 on GET messages, got %d", w.Code)
	}
}

func TestInvalidTopic(t *testing.T) {
	st := newMockStore()
	srv := New(st, nil, []byte("<html></html>"))

	req := httptest.NewRequest(http.MethodPost, "/invalid!topic", bytes.NewBufferString("init"))
	w := httptest.NewRecorder()
	srv.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400 for invalid topic, got %d", w.Code)
	}
}
