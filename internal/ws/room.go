package ws

import "log"

type Room struct {
	id        int64
	register   chan *Client
	unregister chan *Client
	broadcast  chan []byte
	clients    map[*Client]bool
}

func NewRoom(id int64) *Room {
	r := &Room{
		id:         id,
		register:   make(chan *Client),
		unregister: make(chan *Client),
		broadcast:  make(chan []byte, 256),
		clients:    make(map[*Client]bool),
	}
	go r.run()
	return r
}

func (r *Room) run() {
	for {
		select {
		case c := <-r.register:
			r.clients[c] = true
			log.Printf("room %d: client %d joined", r.id, c.userID)

		case c := <-r.unregister:
			if _, ok := r.clients[c]; ok {
				delete(r.clients, c)
				_ = c.conn.Close()
				log.Printf("room %d: client %d left", r.id, c.userID)
			}

		case msg := <-r.broadcast:
			for c := range r.clients {
				select {
				case c.send <- msg:
				default:
					// client chậm → kick
					delete(r.clients, c)
					_ = c.conn.Close()
					log.Printf("room %d: client %d dropped (slow)", r.id, c.userID)
				}
			}
		}
	}
}

// --- Public API ---

func (r *Room) RegisterClient(c *Client) {
	r.register <- c
}

func (r *Room) UnregisterClient(c *Client) {
	r.unregister <- c
}

func (r *Room) Broadcast(msg []byte) {
	select {
	case r.broadcast <- msg:
	default:
		log.Printf("room %d: broadcast channel full, drop message", r.id)
	}
}
