package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mtrun175/chat-api/internal/api"
	"github.com/mtrun175/chat-api/internal/migrate"
	"github.com/mtrun175/chat-api/internal/repo"
)

// --- helper: tạo test DB pool ---
func testDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://chatuser:123456@localhost:5432/chatdb?sslmode=disable"
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	if err := migrate.RunMigrations(pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := pool.Exec(context.Background(),
		`TRUNCATE messages, room_members, rooms, users RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	return pool
}

// --- fake middleware: inject user id vào context ---
func withUser(next http.Handler, uid int64) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := api.WithUserID(r.Context(), uid) // ✅ dùng WithUserID chứ không phải ContextWithUserID
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// --- test case ---
func TestRoomsAPI_EndToEnd(t *testing.T) {
	db := testDB(t)
	rp := repo.NewPGRepo(db)

	// tạo user
	user, _ := rp.CreateUser(context.Background(), "apiuser@ex.com", "h")

	// setup router với handler
	roomsHandler := api.NewRoomsHandler(rp, 2*time.Second)
	messagesHandler := api.NewMessagesHandler(rp, 2*time.Second)

	r := chi.NewRouter()
	// routes
	r.Route("/api", func(r chi.Router) {
		r.With(func(next http.Handler) http.Handler { return withUser(next, user.ID) }).Route("/rooms", func(r chi.Router) {
			r.Post("/", roomsHandler.CreateRoom)
			r.Get("/", roomsHandler.ListRooms)
			r.Post("/{id}/join", roomsHandler.JoinRoom)
			r.Get("/{id}/messages", messagesHandler.ListMessages)
			r.Post("/{id}/messages", messagesHandler.PostMessage)
		})
	})

	// --- 1. create room ---
	body := []byte(`{"name":"general","is_public":true}`)
	req := httptest.NewRequest("POST", "/api/rooms", bytes.NewReader(body))
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("expect 201, got %d: %s", w.Code, w.Body.String())
	}

	var created map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("bad json: %v", err)
	}
	roomID := int(created["id"].(float64))

	// --- 2. list rooms ---
	req2 := httptest.NewRequest("GET", "/api/rooms", nil)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusOK {
		t.Fatalf("list rooms code=%d body=%s", w2.Code, w2.Body.String())
	}

	// --- 3. post message ---
	body3 := []byte(`{"content":"hello"}`)
	req3 := httptest.NewRequest("POST", "/api/rooms/"+strconv.Itoa(roomID)+"/messages", bytes.NewReader(body3))
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)
	if w3.Code != http.StatusCreated {
		t.Fatalf("post msg code=%d body=%s", w3.Code, w3.Body.String())
	}

	// --- 4. list messages ---
	req4 := httptest.NewRequest("GET", "/api/rooms/"+strconv.Itoa(roomID)+"/messages?limit=10", nil)
	w4 := httptest.NewRecorder()
	r.ServeHTTP(w4, req4)
	if w4.Code != http.StatusOK {
		t.Fatalf("list msgs code=%d body=%s", w4.Code, w4.Body.String())
	}
}
