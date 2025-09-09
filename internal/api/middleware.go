package api

import (
	"net/http"
	"strings"

	"github.com/mtrun175/chat-api/internal/auth"
)

func AuthMiddleware(secret []byte) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// 1) Header Authorization: Bearer <token>
			var token string
			h := r.Header.Get("Authorization")
			if strings.HasPrefix(strings.ToLower(h), "bearer ") {
				token = strings.TrimSpace(h[7:])
			}

			// 2) Fallback query ?token=
			if token == "" {
				token = r.URL.Query().Get("token")
			}

			// 3) Fallback Sec-WebSocket-Protocol: bearer,<token>
			if token == "" {
				if p := r.Header.Get("Sec-WebSocket-Protocol"); p != "" {
					parts := strings.Split(p, ",")
					if len(parts) == 2 && strings.TrimSpace(strings.ToLower(parts[0])) == "bearer" {
						token = strings.TrimSpace(parts[1])
					}
				}
			}

			if token == "" {
				WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing token"})
				return
			}

			claims, err := auth.Parse(token, secret)
			if err != nil {
				WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid token"})
				return
			}

			if claims == nil || claims.UserID == 0 {
				WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid claims"})
				return
			}

			// ✅ fix: dùng WithUserID chứ không phải withUserID
			ctx := WithUserID(r.Context(), claims.UserID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
