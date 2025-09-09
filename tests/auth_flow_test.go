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

	"github.com/mtrun175/chat-api/internal/config"
	"github.com/mtrun175/chat-api/internal/api"
	"github.com/mtrun175/chat-api/internal/migrate"
	"github.com/mtrun175/chat-api/internal/repo"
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

	// Clean DB trước khi test
	if _, err := db.Exec(context.Background(),
		`TRUNCATE messages, room_members, rooms, users RESTART IDENTITY CASCADE`); err != nil {
		t.Fatal(err)
	}

	r := repo.NewPGRepo(db)
	authH := api.NewAuthHandler(r, []byte(cfg.JWTSecret), cfg.JWTTTL)

	// Chi router
	rtr := chi.NewRouter()

	// Public routes
	rtr.Post("/api/auth/register", authH.Register)
	rtr.Post("/api/auth/login", authH.Login)

	// Protected routes
	rtr.Group(func(protected chi.Router) {
		protected.Use(api.AuthMiddleware([]byte(cfg.JWTSecret)))
		protected.Get("/api/me", authH.Me)
	})

	return httptest.NewServer(rtr)
}

func TestAuthFlow(t *testing.T) {
	srv := setupServer(t)
	defer srv.Close()

	// 1) Register
	res, err := http.Post(srv.URL+"/api/auth/register", "application/json",
		strings.NewReader(`{"email":"t@e.com","password":"123456"}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("register failed: status=%d body=%s", res.StatusCode, string(body))
	}
	_ = res.Body.Close()

	// 2) Login
	res, err = http.Post(srv.URL+"/api/auth/login", "application/json",
		strings.NewReader(`{"email":"t@e.com","password":"123456"}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("login failed: status=%d body=%s", res.StatusCode, string(body))
	}
	data, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()

	var loginResp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(data, &loginResp); err != nil {
		t.Fatal(err)
	}
	if loginResp.Token == "" {
		t.Fatal("token is empty")
	}

	// 3) Call protected /me
	req, _ := http.NewRequest("GET", srv.URL+"/api/me", nil)
	req.Header.Set("Authorization", "Bearer "+loginResp.Token)

	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("/me failed: status=%d body=%s", res.StatusCode, string(body))
	}
	data, _ = io.ReadAll(res.Body)
	_ = res.Body.Close()

	var meResp struct {
		UserID int64 `json:"user_id"`
	}
	if err := json.Unmarshal(data, &meResp); err != nil {
		t.Fatal(err)
	}
	if meResp.UserID == 0 {
		t.Fatal("me endpoint returned empty user_id")
	}
}
