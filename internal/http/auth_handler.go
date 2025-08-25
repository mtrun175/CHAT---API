package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/yourname/chat-api/internal/auth"
	"github.com/yourname/chat-api/internal/repo"
)

type AuthHandler struct {
	repo     repo.Repo
	secret   []byte
	tokenTTL time.Duration
}

func NewAuthHandler(r repo.Repo, secret []byte, ttl time.Duration) *AuthHandler {
	return &AuthHandler{repo: r, secret: secret, tokenTTL: ttl}
}

type registerReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}
type userResp struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var in registerReq
	if !readJSON(w, r, &in) {
		return
	}
	in.Email = strings.TrimSpace(strings.ToLower(in.Email))
	if in.Email == "" || len(in.Password) < 6 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "email/password invalid"})
		return
	}

	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "hash error"})
		return
	}

	u, err := h.repo.CreateUser(r.Context(), in.Email, hash)
	if err != nil {
		if err == repo.ErrDuplicate {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "email already exists"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db error"})
		return
	}

	writeJSON(w, http.StatusCreated, userResp{ID: u.ID, Email: u.Email, CreatedAt: u.CreatedAt})
}

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}
type loginResp struct {
	Token string   `json:"token"`
	User  userResp `json:"user"`
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var in loginReq
	if !readJSON(w, r, &in) {
		return
	}
	in.Email = strings.TrimSpace(strings.ToLower(in.Email))
	if in.Email == "" || in.Password == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "email/password required"})
		return
	}

	u, hash, err := h.repo.GetUserByEmail(r.Context(), in.Email)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid credentials"})
		return
	}
	if err := auth.ComparePassword(hash, in.Password); err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid credentials"})
		return
	}

	tk, err := auth.Sign(u.ID, h.secret, h.tokenTTL)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "token error"})
		return
	}

	writeJSON(w, http.StatusOK, loginResp{
		Token: tk,
		User:  userResp{ID: u.ID, Email: u.Email, CreatedAt: u.CreatedAt},
	})
}

// ✅ Chỉ giữ duy nhất hàm Me ở đây
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	uid, err := UserIDFromContext(r.Context())
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user_id": uid})
}
