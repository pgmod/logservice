package handler

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/pgmod/logservice/internal/store"
	"github.com/pgmod/logservice/internal/telegram"
)

type Server struct {
	store *store.Store
	tg    *telegram.Client
	mux   *http.ServeMux
	index []byte
}

func New(st *store.Store, tg *telegram.Client, indexHTML []byte) *Server {
	s := &Server{store: st, tg: tg, mux: http.NewServeMux(), index: indexHTML}
	s.mux.HandleFunc("GET /health", s.handleHealth)
	s.mux.HandleFunc("GET /api/messages", s.handleListMessages)
	s.mux.HandleFunc("GET /{$}", s.handleViewer)
	s.mux.HandleFunc("POST /{topic}", s.handlePublish)
	return s
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}

func (s *Server) handlePublish(w http.ResponseWriter, r *http.Request) {
	topic := r.PathValue("topic")
	if !validTopic(topic) {
		http.Error(w, "invalid topic", http.StatusBadRequest)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, "read body failed", http.StatusBadRequest)
		return
	}
	text := strings.TrimSpace(string(body))
	if text == "" {
		http.Error(w, "empty message", http.StatusBadRequest)
		return
	}

	priority := parsePriority(r.Header.Get("Priority"))
	markdown := strings.EqualFold(r.Header.Get("Markdown"), "yes")
	tags := parseTags(r.Header.Get("Tags"))

	msg := store.Message{
		ID:       newID(),
		Time:     time.Now().Unix(),
		Topic:    topic,
		Message:  text,
		Title:    r.Header.Get("Title"),
		Priority: priority,
		Tags:     tags,
		Markdown: markdown,
	}

	if err := s.store.Save(r.Context(), msg); err != nil {
		log.Printf("save message error: %v", err)
		http.Error(w, "store failed", http.StatusInternalServerError)
		return
	}

	go s.tg.Send(context.Background(), msg)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id":    msg.ID,
		"time":  msg.Time,
		"event": "message",
		"topic": msg.Topic,
	})
}

func (s *Server) handleListMessages(w http.ResponseWriter, r *http.Request) {
	topic := strings.TrimSpace(r.URL.Query().Get("topic"))
	if !validTopic(topic) {
		http.Error(w, "invalid topic", http.StatusBadRequest)
		return
	}

	msgs, err := s.store.List(r.Context(), topic)
	if err != nil {
		log.Printf("list messages error: %v", err)
		http.Error(w, "store failed", http.StatusInternalServerError)
		return
	}
	if msgs == nil {
		msgs = []store.Message{}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(msgs)
}

func validTopic(topic string) bool {
	if topic == "" || len(topic) > 64 {
		return false
	}
	for _, c := range topic {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			continue
		}
		return false
	}
	return true
}

func parsePriority(raw string) int64 {
	if raw == "" {
		return 3
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 1 || v > 5 {
		return 3
	}
	return v
}

func parseTags(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	tags := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			tags = append(tags, p)
		}
	}
	return tags
}

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
