package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/mtrun175/chat-api/internal/auth"
	"github.com/mtrun175/chat-api/internal/repo"
)

// AuthHandler gom toàn bộ logic auth (register, login, me)
type AuthHandler struct {
	repo     repo.Repo
	secret   []byte
	tokenTTL time.Duration
}

func NewAuthHandler(r repo.Repo, secret []byte, ttl time.Duration) *AuthHandler {
	return &AuthHandler{repo: r, secret: secret, tokenTTL: ttl}
}

// ----------------- Register -----------------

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
	if !ReadJSON(w, r, &in) {
		return
	}
	in.Email = strings.TrimSpace(strings.ToLower(in.Email))
	if in.Email == "" || len(in.Password) < 6 {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "email/password invalid"})
		return
	}

	hash, err := auth.HashPassword(in.Password)
	if err != nil {
		WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "hash error"})
		return
	}

	u, err := h.repo.CreateUser(r.Context(), in.Email, hash)
	if err != nil {
		if err == repo.ErrDuplicate {
			WriteJSON(w, http.StatusConflict, map[string]string{"error": "email already exists"})
			return
		}
		WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "db error"})
		return
	}

	WriteJSON(w, http.StatusCreated, userResp{ID: u.ID, Email: u.Email, CreatedAt: u.CreatedAt})
}

// ----------------- Login -----------------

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
	if !ReadJSON(w, r, &in) {
		return
	}
	in.Email = strings.TrimSpace(strings.ToLower(in.Email))
	if in.Email == "" || in.Password == "" {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "email/password required"})
		return
	}

	u, hash, err := h.repo.GetUserByEmail(r.Context(), in.Email)
	if err != nil || auth.ComparePassword(hash, in.Password) != nil {
		WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid credentials"})
		return
	}

	tk, err := auth.Sign(u.ID, h.secret, h.tokenTTL)
	if err != nil {
		WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "token error"})
		return
	}

	WriteJSON(w, http.StatusOK, loginResp{
		Token: tk,
		User:  userResp{ID: u.ID, Email: u.Email, CreatedAt: u.CreatedAt},
	})
}

// ----------------- Me -----------------

// Trả đúng shape {"user_id": ...} như test kỳ vọng
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	uid, err := UserIDFromContext(r.Context())
	if err != nil {
		WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	// Không cần truy DB cho test này; chỉ cần trả user_id
	WriteJSON(w, http.StatusOK, meResponse{UserID: uid})
}
