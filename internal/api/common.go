package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
)

type ctxKey string

const ctxKeyUserID ctxKey = "uid"

type meResponse struct {
	UserID int64 `json:"user_id"`
}

// WriteJSON trả response JSON + status code
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// ReadJSON đọc body JSON vào struct, trả false nếu lỗi
func ReadJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	const maxBytes = 1 << 20 // 1MB
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		WriteJSON(w, http.StatusBadRequest, map[string]any{
			"error":  "invalid json",
			"detail": err.Error(),
		})
		return false
	}
	return true
}

// WithUserID thêm userID vào context
func WithUserID(ctx context.Context, uid int64) context.Context {
	return context.WithValue(ctx, ctxKeyUserID, uid)
}

// UserIDFromContext lấy userID từ context
func UserIDFromContext(ctx context.Context) (int64, error) {
	v := ctx.Value(ctxKeyUserID)
	if v == nil {
		return 0, errors.New("user id not found in context")
	}
	uid, ok := v.(int64)
	if !ok {
		return 0, errors.New("invalid user id type in context")
	}
	return uid, nil
}

// Me endpoint test lấy user hiện tại
func Me(w http.ResponseWriter, r *http.Request) {
	uid, err := UserIDFromContext(r.Context())
	if err != nil {
		WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	WriteJSON(w, http.StatusOK, meResponse{UserID: uid})
}
