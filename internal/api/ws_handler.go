package api

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strconv"

	"github.com/gorilla/websocket"
	"github.com/mtrun175/chat-api/internal/model"
	"github.com/mtrun175/chat-api/internal/repo"
	"github.com/mtrun175/chat-api/internal/ws"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type WSHandler struct {
	hub *ws.Hub
	rp  repo.Repo
}

func NewWSHandler(hub *ws.Hub, rp repo.Repo) *WSHandler {
	return &WSHandler{hub: hub, rp: rp}
}

func (h *WSHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// --- xác thực user từ context ---
	uid, err := UserIDFromContext(r.Context())
	if err != nil {
		WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}

	// --- parse room_id ---
	roomIDStr := r.URL.Query().Get("room_id")
	roomID, _ := strconv.ParseInt(roomIDStr, 10, 64)
	if roomID == 0 {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "missing room_id"})
		return
	}

	// --- kiểm tra quyền tham gia (có thể dùng request context ở bước này) ---
	ok, err := h.rp.IsMember(r.Context(), roomID, uid)
	if err != nil {
		WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "db error"})
		return
	}
	if !ok {
		WriteJSON(w, http.StatusForbidden, map[string]string{"error": "not a member"})
		return
	}

	// --- nâng cấp lên websocket ---
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("❌ WS upgrade error: %v", err)
		return
	}

	// --- khởi tạo client & room ---
	client := ws.NewClient(conn, uid, roomID)
	room := h.hub.GetRoom(roomID)
	room.RegisterClient(client)

	// --- start reader + writer ---
	client.Start(func(msg []byte) error {
		var inc struct {
			Type    string `json:"type"`
			Content string `json:"content"`
		}
		if err := json.Unmarshal(msg, &inc); err != nil {
			log.Printf("❌ WS unmarshal error: %v", err)
			return err
		}

		if inc.Type == "chat_message" {
			// lưu message vào DB bằng context mới
			m, err := h.rp.SaveMessage(context.Background(), model.Message{
				RoomID:  roomID,
				UserID:  uid,
				Content: inc.Content,
			})
			if err != nil {
				log.Printf("❌ DB save message error: %v", err)
				return err
			}

			// broadcast ra room
			out, _ := json.Marshal(map[string]any{
				"type":       "message",
				"id":         m.ID,
				"room_id":    m.RoomID,
				"user_id":    m.UserID,
				"content":    m.Content,
				"created_at": m.CreatedAt,
			})
			room.Broadcast(out)
		}
		return nil
	}, func() {
		room.UnregisterClient(client)
	})

	// --- gửi handshake sau khi writer sẵn sàng ---
	joinedMsg, _ := json.Marshal(map[string]any{
		"type":    "joined",
		"room_id": roomID,
		"user_id": uid,
	})
	client.Send(joinedMsg)
}
