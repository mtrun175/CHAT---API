package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/mtrun175/chat-api/internal/model"
	"github.com/mtrun175/chat-api/internal/repo"
)

type MessagesHandler struct {
	repo    repo.Repo
	timeout time.Duration
}

func NewMessagesHandler(r repo.Repo, timeout time.Duration) *MessagesHandler {
	return &MessagesHandler{repo: r, timeout: timeout}
}

type sendReq struct {
	Content string `json:"content"`
}

type errorResp struct {
	Error string `json:"error"`
}

// GET /api/rooms/{id}/messages?limit=50&before_id=123
func (h *MessagesHandler) ListMessages(w http.ResponseWriter, r *http.Request) {
	roomIDStr := chi.URLParam(r, "id")
	roomID, err := strconv.ParseInt(roomIDStr, 10, 64)
	if err != nil {
		WriteJSON(w, http.StatusBadRequest, errorResp{"invalid room id"})
		return
	}

	uid, err := UserIDFromContext(r.Context())
	if err != nil {
		WriteJSON(w, http.StatusUnauthorized, errorResp{"unauthorized"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
	defer cancel()

	// kiểm tra user có phải member không
	ok, err := h.repo.IsMember(ctx, roomID, uid)
	if err != nil {
		WriteJSON(w, http.StatusInternalServerError, errorResp{"db error"})
		return
	}
	if !ok {
		WriteJSON(w, http.StatusForbidden, errorResp{"not a member"})
		return
	}

	// phân trang
	limit := 50
	if l := r.URL.Query().Get("limit"); l != "" {
		if v, err := strconv.Atoi(l); err == nil && v > 0 && v <= 200 {
			limit = v
		}
	}
	var beforeID *int64
	if b := r.URL.Query().Get("before_id"); b != "" {
		if v, err := strconv.ParseInt(b, 10, 64); err == nil {
			beforeID = &v
		}
	}

	msgs, err := h.repo.ListMessages(ctx, roomID, limit, beforeID)
	if err != nil {
		WriteJSON(w, http.StatusInternalServerError, errorResp{"db error"})
		return
	}
	WriteJSON(w, http.StatusOK, msgs)
}

// POST /api/rooms/{id}/messages
func (h *MessagesHandler) PostMessage(w http.ResponseWriter, r *http.Request) {
	roomIDStr := chi.URLParam(r, "id")
	roomID, err := strconv.ParseInt(roomIDStr, 10, 64)
	if err != nil {
		WriteJSON(w, http.StatusBadRequest, errorResp{"invalid room id"})
		return
	}

	var in sendReq
	if !ReadJSON(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Content) == "" {
		WriteJSON(w, http.StatusBadRequest, errorResp{"content required"})
		return
	}

	uid, err := UserIDFromContext(r.Context())
	if err != nil {
		WriteJSON(w, http.StatusUnauthorized, errorResp{"unauthorized"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
	defer cancel()

	// kiểm tra user có phải member không
	ok, err := h.repo.IsMember(ctx, roomID, uid)
	if err != nil {
		WriteJSON(w, http.StatusInternalServerError, errorResp{"db error"})
		return
	}
	if !ok {
		WriteJSON(w, http.StatusForbidden, errorResp{"not a member"})
		return
	}

	msg := model.Message{
		RoomID:  roomID,
		UserID:  uid,
		Content: in.Content,
	}

	saved, err := h.repo.SaveMessage(ctx, msg)
	if err != nil {
		WriteJSON(w, http.StatusInternalServerError, errorResp{"db error"})
		return
	}
	WriteJSON(w, http.StatusCreated, saved)
}
