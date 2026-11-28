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

type Store interface {
	Save(ctx context.Context, msg store.Message) error
	List(ctx context.Context, topic string) ([]store.Message, error)
	Init(ctx context.Context, topic string) error
	IsInitialized(ctx context.Context, topic string) (bool, error)
}

type Server struct {
	store Store
	tg    *telegram.Client
	mux   *http.ServeMux
	index []byte
}

func New(st Store, tg *telegram.Client, indexHTML []byte) *Server {
	s := &Server{store: st, tg: tg, mux: http.NewServeMux(), index: indexHTML}
	s.mux.HandleFunc("GET /health", s.handleHealth)
	s.mux.HandleFunc("GET /api/messages", s.handleListMessages)
	s.mux.HandleFunc("GET /{$}", s.handleViewer)
	s.mux.HandleFunc("POST /{topic}", s.handlePublish)
	s.mux.HandleFunc("PUT /{topic}", s.handlePublish)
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

	trimmedBody := strings.TrimSpace(string(body))
	if r.Method == http.MethodPost && (trimmedBody == "init" || trimmedBody == `"init"`) {
		if err := s.store.Init(r.Context(), topic); err != nil {
			log.Printf("init topic error: %v", err)
			http.Error(w, "store failed", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "ok",
			"topic":  topic,
		})
		return
	}

	initialized, err := s.store.IsInitialized(r.Context(), topic)
	if err != nil {
		log.Printf("check topic initialized error: %v", err)
		http.Error(w, "store failed", http.StatusInternalServerError)
		return
	}
	if !initialized {
		http.Error(w, "repository not initialized", http.StatusNotFound)
		return
	}

	msg := store.Message{
		ID:    newID(),
		Time:  time.Now().Unix(),
		Topic: topic,
	}

	ct := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]))
	if ct == "application/json" && len(body) > 0 {
		if err := applyJSONBody(&msg, body); err != nil {
			http.Error(w, "invalid json body", http.StatusBadRequest)
			return
		}
	} else {
		msg.Message = strings.TrimSpace(string(body))
	}

	if v := firstValue(r, "X-Message", "Message", "m"); v != "" {
		msg.Message = v
	}
	if v := firstValue(r, "X-Title", "Title", "ti", "t"); v != "" {
		msg.Title = v
	}
	if v := firstValue(r, "X-Priority", "Priority", "prio", "p"); v != "" {
		msg.Priority = parsePriority(v)
	} else if msg.Priority == 0 {
		msg.Priority = 3
	}
	if v := firstValue(r, "X-Tags", "Tags", "Tag", "ta"); v != "" {
		msg.Tags = parseTags(v)
	}
	if v := firstValue(r, "X-Click", "Click"); v != "" {
		msg.Click = v
	}
	if v := firstValue(r, "X-Attach", "Attach", "a"); v != "" {
		msg.Attach = v
	}
	msg.Markdown = parseMarkdown(r, ct)

	msg.Message = strings.TrimSpace(msg.Message)
	if msg.Message == "" && msg.Attach == "" {
		http.Error(w, "empty message", http.StatusBadRequest)
		return
	}
	if msg.Message == "" {
		msg.Message = msg.Attach
	}

	if err := s.store.Save(r.Context(), msg); err != nil {
		log.Printf("save message error: %v", err)
		http.Error(w, "store failed", http.StatusInternalServerError)
		return
	}

	if s.tg != nil {
		go s.tg.Send(context.Background(), msg)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id":       msg.ID,
		"time":     msg.Time,
		"event":    "message",
		"topic":    msg.Topic,
		"message":  msg.Message,
		"title":    msg.Title,
		"priority": msg.Priority,
		"tags":     msg.Tags,
	})
}

func (s *Server) handleListMessages(w http.ResponseWriter, r *http.Request) {
	topic := strings.TrimSpace(r.URL.Query().Get("topic"))
	if !validTopic(topic) {
		http.Error(w, "invalid topic", http.StatusBadRequest)
		return
	}

	initialized, err := s.store.IsInitialized(r.Context(), topic)
	if err != nil {
		log.Printf("check topic initialized error: %v", err)
		http.Error(w, "store failed", http.StatusInternalServerError)
		return
	}
	if !initialized {
		http.Error(w, "repository not initialized", http.StatusNotFound)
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

type jsonPublish struct {
	Message  string   `json:"message"`
	Title    string   `json:"title"`
	Priority any      `json:"priority"`
	Tags     any      `json:"tags"`
	Click    string   `json:"click"`
	Attach   string   `json:"attach"`
	Markdown any      `json:"markdown"`
}

func applyJSONBody(msg *store.Message, body []byte) error {
	var payload jsonPublish
	if err := json.Unmarshal(body, &payload); err != nil {
		return err
	}
	msg.Message = strings.TrimSpace(payload.Message)
	msg.Title = strings.TrimSpace(payload.Title)
	msg.Click = strings.TrimSpace(payload.Click)
	msg.Attach = strings.TrimSpace(payload.Attach)
	msg.Priority = parsePriorityAny(payload.Priority)
	msg.Tags = parseTagsAny(payload.Tags)
	msg.Markdown = parseTruthy(payload.Markdown)
	return nil
}

func firstValue(r *http.Request, names ...string) string {
	for _, name := range names {
		if v := strings.TrimSpace(r.Header.Get(name)); v != "" {
			return v
		}
	}
	q := r.URL.Query()
	for _, name := range names {
		key := strings.ToLower(name)
		if strings.HasPrefix(key, "x-") {
			key = key[2:]
		}
		if v := strings.TrimSpace(q.Get(key)); v != "" {
			return v
		}
	}
	return ""
}

func parseMarkdown(r *http.Request, contentType string) bool {
	if contentType == "text/markdown" {
		return true
	}
	v := strings.ToLower(strings.TrimSpace(firstValue(r, "X-Markdown", "Markdown", "md")))
	return v == "yes" || v == "true" || v == "1" || v == "on"
}

func parsePriority(raw string) int64 {
	raw = strings.TrimSpace(strings.ToLower(raw))
	switch raw {
	case "", "default":
		return 3
	case "min":
		return 1
	case "low":
		return 2
	case "high":
		return 4
	case "max", "urgent":
		return 5
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 1 || v > 5 {
		return 3
	}
	return v
}

func parsePriorityAny(v any) int64 {
	switch x := v.(type) {
	case nil:
		return 3
	case float64:
		return parsePriority(strconv.FormatInt(int64(x), 10))
	case string:
		return parsePriority(x)
	case json.Number:
		return parsePriority(x.String())
	default:
		return 3
	}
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

func parseTagsAny(v any) []string {
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		return parseTags(x)
	case []any:
		tags := make([]string, 0, len(x))
		for _, item := range x {
			s, ok := item.(string)
			if !ok {
				continue
			}
			s = strings.TrimSpace(s)
			if s != "" {
				tags = append(tags, s)
			}
		}
		return tags
	default:
		return nil
	}
}

func parseTruthy(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		x = strings.ToLower(strings.TrimSpace(x))
		return x == "yes" || x == "true" || x == "1" || x == "on"
	case float64:
		return x != 0
	default:
		return false
	}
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

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
