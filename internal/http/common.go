package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	
)

type meResponse struct {
	UserID int64 `json:"user_id"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	const max = 1 << 20 // 1MB
	r.Body = http.MaxBytesReader(w, r.Body, max)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json", "detail": err.Error()})
		return false
	}
	return true
}

type ctxKey string

const ctxKeyUserID ctxKey = "uid"

func withUserID(ctx context.Context, uid int64) context.Context {
	return context.WithValue(ctx, ctxKeyUserID, uid)
}

func UserIDFromContext(ctx context.Context) (int64, error) {
	v := ctx.Value(ctxKeyUserID)
	if v == nil {
		return 0, errors.New("no user in context")
	}
	id, ok := v.(int64)
	if !ok {
		return 0, errors.New("bad user in context")
	}
	return id, nil
}


func Me(w http.ResponseWriter, r *http.Request) {
	uid, err := UserIDFromContext(r.Context())
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, meResponse{UserID: uid})
}
