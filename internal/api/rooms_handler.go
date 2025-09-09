package api

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/mtrun175/chat-api/internal/repo"
)

type RoomsHandler struct {
	repo    repo.Repo
	timeout time.Duration
}

func NewRoomsHandler(r repo.Repo, timeout time.Duration) *RoomsHandler {
	return &RoomsHandler{repo: r, timeout: timeout}
}

type createRoomReq struct {
	Name     string `json:"name"`
	IsPublic *bool  `json:"is_public"` // pointer để biết có gửi hay ko
}

func (h *RoomsHandler) CreateRoom(w http.ResponseWriter, r *http.Request) {
	var in createRoomReq
	if !ReadJSON(w, r, &in) { return }

	if in.Name == "" {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "name required"})
		return
	}
	isPublic := true
	if in.IsPublic != nil { isPublic = *in.IsPublic }

	uid, err := UserIDFromContext(r.Context())
	if err != nil {
		WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
	defer cancel()

	room, err := h.repo.CreateRoom(ctx, in.Name, isPublic, uid)
	if err != nil {
		WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "db error"})
		return
	}
	WriteJSON(w, http.StatusCreated, room)
}

func (h *RoomsHandler) ListRooms(w http.ResponseWriter, r *http.Request) {
	uid, err := UserIDFromContext(r.Context())
	if err != nil { WriteJSON(w, http.StatusUnauthorized, map[string]string{"error":"unauthorized"}); return }

	ctx, cancel := context.WithTimeout(r.Context(), h.timeout); defer cancel()
	rooms, err := h.repo.ListRooms(ctx, uid)
	if err != nil { WriteJSON(w, http.StatusInternalServerError, map[string]string{"error":"db error"}); return }
	WriteJSON(w, http.StatusOK, rooms)
}

func (h *RoomsHandler) JoinRoom(w http.ResponseWriter, r *http.Request) {
	idStr := chi.URLParam(r, "id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil { WriteJSON(w, http.StatusBadRequest, map[string]string{"error":"invalid room id"}); return }

	uid, err := UserIDFromContext(r.Context()); if err != nil { WriteJSON(w,http.StatusUnauthorized,map[string]string{"error":"unauthorized"}); return }

	ctx, cancel := context.WithTimeout(r.Context(), h.timeout); defer cancel()
	if err := h.repo.AddMember(ctx, id, uid); err != nil {
		WriteJSON(w, http.StatusInternalServerError, map[string]string{"error":"db error"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
