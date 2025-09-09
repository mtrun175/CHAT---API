package ws

import "sync"

type Hub struct {
	mu    sync.RWMutex
	rooms map[int64]*Room
}

func NewHub() *Hub {
	return &Hub{
		rooms: make(map[int64]*Room),
	}
}

// GetRoom trả về room theo id, nếu chưa có thì tạo mới.
// Thread-safe nhờ dùng mutex.
func (h *Hub) GetRoom(id int64) *Room {
	h.mu.RLock()
	r, ok := h.rooms[id]
	h.mu.RUnlock()
	if ok {
		return r
	}

	// chưa có → tạo mới
	h.mu.Lock()
	defer h.mu.Unlock()

	// check lần nữa để tránh race (double-check locking)
	if r, ok := h.rooms[id]; ok {
		return r
	}
	r = NewRoom(id) // NewRoom đã tự chạy loop
	h.rooms[id] = r
	return r
}

// Rooms trả về tất cả room (optional)
func (h *Hub) Rooms() []*Room {
	h.mu.RLock()
	defer h.mu.RUnlock()

	out := make([]*Room, 0, len(h.rooms))
	for _, r := range h.rooms {
		out = append(out, r)
	}
	return out
}
