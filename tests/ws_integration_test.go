package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
	"github.com/jackc/pgx/v5/pgxpool"

	api "github.com/mtrun175/chat-api/internal/api"
	"github.com/mtrun175/chat-api/internal/migrate"
	"github.com/mtrun175/chat-api/internal/repo"
	"github.com/mtrun175/chat-api/internal/ws"
)

// testDB helper
func testDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := "postgres://chatuser:123456@localhost:5432/chatdb?sslmode=disable"
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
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

func withUserMiddleware(uid int64) func(next http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := api.WithUserID(r.Context(), uid)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// readerToChan: wrap một websocket.Conn thành channel out
func readerToChan(t *testing.T, conn *websocket.Conn) <-chan map[string]any {
	ch := make(chan map[string]any, 10)
	go func() {
		defer close(ch)
		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				return // connection closed
			}
			var m map[string]any
			if err := json.Unmarshal(raw, &m); err == nil {
				ch <- m
			} else {
				t.Logf("unmarshal err: %v", err)
			}
		}
	}()
	return ch
}

func TestWS_BroadcastTwoClients(t *testing.T) {
	db := testDB(t)
	rp := repo.NewPGRepo(db)

	// --- setup users + room ---
	userA, _ := rp.CreateUser(context.Background(), "a@ex.com", "h")
	userB, _ := rp.CreateUser(context.Background(), "b@ex.com", "h")
	room, _ := rp.CreateRoom(context.Background(), "r", true, userA.ID)
	if err := rp.AddMember(context.Background(), room.ID, userB.ID); err != nil {
		t.Fatalf("add member: %v", err)
	}

	hub := ws.NewHub()
	wsHandler := api.NewWSHandler(hub, rp)

	r := chi.NewRouter()
	r.With(withUserMiddleware(userA.ID)).Get("/wsA", wsHandler.ServeHTTP)
	r.With(withUserMiddleware(userB.ID)).Get("/wsB", wsHandler.ServeHTTP)

	srv := httptest.NewServer(r)
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http")
	dialer := websocket.DefaultDialer

	// --- connect A ---
	connA, _, err := dialer.Dial(wsURL+"/wsA?room_id="+strconv.FormatInt(room.ID, 10), nil)
	if err != nil {
		t.Fatalf("dial A: %v", err)
	}
	t.Cleanup(func() { connA.Close() })
	chA := readerToChan(t, connA)

	// --- connect B ---
	connB, _, err := dialer.Dial(wsURL+"/wsB?room_id="+strconv.FormatInt(room.ID, 10), nil)
	if err != nil {
		t.Fatalf("dial B: %v", err)
	}
	t.Cleanup(func() { connB.Close() })
	chB := readerToChan(t, connB)

	// --- helper: đợi đúng message ---
	waitMessage := func(ch <-chan map[string]any, expectType, expectContent, who string) {
		deadline := time.After(3 * time.Second)
		for {
			select {
			case msg := <-ch:
				if msg == nil {
					t.Fatalf("%s connection closed before receiving %q", who, expectContent)
				}
				if msg["type"] == expectType {
					if expectContent == "" || msg["content"] == expectContent {
						return // ✅ đúng như mong đợi
					}
					// bỏ qua nếu type đúng nhưng content khác
					t.Logf("%s got unexpected content: %+v", who, msg)
				} else {
					// bỏ qua các message khác (vd: joined, echo…)
					t.Logf("%s got extra message: %+v", who, msg)
				}
			case <-deadline:
				t.Fatalf("timeout waiting for %q on %s", expectContent, who)
			}
		}
	}

	// --- A & B đều phải nhận "joined" ---
	waitMessage(chA, "joined", "", "A")
	waitMessage(chB, "joined", "", "B")

	// --- A gửi chat_message ---
	incA := map[string]any{"type": "chat_message", "content": "hello-from-A"}
	rawA, _ := json.Marshal(incA)
	if err := connA.WriteMessage(websocket.TextMessage, rawA); err != nil {
		t.Fatalf("write A: %v", err)
	}
	waitMessage(chB, "message", "hello-from-A", "B")

	// --- B gửi chat_message ---
	incB := map[string]any{"type": "chat_message", "content": "reply-from-B"}
	rawB, _ := json.Marshal(incB)
	if err := connB.WriteMessage(websocket.TextMessage, rawB); err != nil {
		t.Fatalf("write B: %v", err)
	}
	waitMessage(chA, "message", "reply-from-B", "A")

	// --- verify DB có 2 messages ---
	msgs, err := rp.ListMessages(context.Background(), room.ID, 10, nil)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("expected 2 messages in DB, got %d", len(msgs))
	}

	foundA, foundB := false, false
	for _, m := range msgs {
		switch m.Content {
		case "hello-from-A":
			foundA = true
		case "reply-from-B":
			foundB = true
		}
	}
	if !foundA || !foundB {
		t.Fatalf("DB missing expected messages, got: %+v", msgs)
	}
}
