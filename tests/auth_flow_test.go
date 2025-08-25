package tests

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/yourname/chat-api/internal/auth"
	"github.com/yourname/chat-api/internal/config"
	api "github.com/yourname/chat-api/internal/http"
	"github.com/yourname/chat-api/internal/migrate"
	"github.com/yourname/chat-api/internal/repo"
)

func setupServer(t *testing.T) *httptest.Server {
	cfg := config.Load()

	db, err := pgxpool.New(context.Background(), cfg.DBURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	if err := migrate.RunMigrations(db); err != nil {
		t.Fatal(err)
	}

	// Clean DB
	if _, err := db.Exec(context.Background(),
		`TRUNCATE messages, room_members, rooms, users RESTART IDENTITY CASCADE`); err != nil {
		t.Fatal(err)
	}

	r := repo.NewPGRepo(db)
	authH := auth.NewHandler(r, cfg.JWTSecret, cfg.JWTTTL)

	// Chi router
	rtr := chi.NewRouter()

	// Public
	rtr.Post("/api/auth/register", authH.Register)
	rtr.Post("/api/auth/login", authH.Login)

	// Protected
	rtr.Group(func(protected chi.Router) {
		protected.Use(api.AuthMiddleware(cfg.JWTSecret))
		protected.Get("/api/me", authH.Me)
	})

	return httptest.NewServer(rtr)
}

func TestAuthFlow(t *testing.T) {
	srv := setupServer(t)
	defer srv.Close()

	// 1) register
	res, err := http.Post(srv.URL+"/api/auth/register", "application/json",
		strings.NewReader(`{"email":"t@e.com","password":"123456"}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 201 {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("register failed: status=%d body=%s", res.StatusCode, string(body))
	}
	res.Body.Close()

	// 2) login
	res, err = http.Post(srv.URL+"/api/auth/login", "application/json",
		strings.NewReader(`{"email":"t@e.com","password":"123456"}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("login failed: status=%d body=%s", res.StatusCode, string(body))
	}
	data, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}

	var loginResp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(data, &loginResp); err != nil {
		t.Fatal(err)
	}

	token := strings.TrimSpace(loginResp.Token)
	if token == "" {
		t.Fatal("token is empty")
	}

	// 3) call protected endpoint
	req, _ := http.NewRequest("GET", srv.URL+"/api/me", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	if res.StatusCode != 200 {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("me failed: status=%d body=%s", res.StatusCode, string(body))
	}
}
