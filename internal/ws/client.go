package ws

import (
	"log"
	"time"

	"github.com/gorilla/websocket"
)

const (
	writeWait      = 10 * time.Second
	pongWait       = 60 * time.Second
	pingPeriod     = (pongWait * 9) / 10
	maxMessageSize = 4 << 10 // 4KB
)

type Client struct {
	conn   *websocket.Conn
	send   chan []byte
	userID int64
	roomID int64
}

// NewClient tạo client mới cho user + room
func NewClient(conn *websocket.Conn, userID, roomID int64) *Client {
	return &Client{
		conn:   conn,
		send:   make(chan []byte, 256),
		userID: userID,
		roomID: roomID,
	}
}

// Start khởi chạy writer + reader goroutines.
// onMsg được gọi mỗi khi client gửi message từ socket.
// onClose được gọi khi client đóng.
func (c *Client) Start(onMsg func([]byte) error, onClose func()) {
	go c.writePump()

	go func() {
		c.readPump(onMsg)
		// reader kết thúc → chỉ gọi onClose, KHÔNG đóng c.send
		if onClose != nil {
			onClose()
		}
	}()
}

func (c *Client) readPump(onMsg func([]byte) error) {
	defer func() { _ = c.conn.Close() }()

	c.conn.SetReadLimit(maxMessageSize)
	_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		_ = c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})

	for {
		_, msg, err := c.conn.ReadMessage()
		if err != nil {
			break
		}
		if onMsg != nil {
			if err := onMsg(msg); err != nil {
				log.Printf("client %d readPump onMsg error: %v", c.userID, err)
			}
		}
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		close(c.send) // ✅ chỉ writePump đóng send
		_ = c.conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				// channel đã đóng
				_ = c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}

		case <-ticker.C:
			_ = c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// Send đưa message vào channel send.
// Nếu channel đầy, message bị drop để tránh block.
func (c *Client) Send(msg []byte) {
	select {
	case c.send <- msg:
	default:
		log.Printf("client %d send buffer full, drop message", c.userID)
	}
}
