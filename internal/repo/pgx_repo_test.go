package repo_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mtrun175/chat-api/internal/migrate"
	"github.com/mtrun175/chat-api/internal/model"
	"github.com/mtrun175/chat-api/internal/repo"
)

func testDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://chatuser:123456@localhost:5432/chatdb?sslmode=disable"
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("new pool: %v", err)
	}
	t.Cleanup(func() { pool.Close() })

	// chạy migration đảm bảo schema
	if err := migrate.RunMigrations(pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	// làm sạch dữ liệu trước mỗi test
	if _, err := pool.Exec(context.Background(), `TRUNCATE messages, room_members, rooms, users RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	return pool
}

func TestUser_Create_And_Get(t *testing.T) {
	db := testDB(t)
	r := repo.NewPGRepo(db)

	email := "u" + time.Now().Format("150405.000") + "@ex.com"
	u, err := r.CreateUser(context.Background(), email, "hash123")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if u.Email != email {
		t.Fatalf("email mismatch got %s", u.Email)
	}

	u2, hash, err := r.GetUserByEmail(context.Background(), email)
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	if u2.ID != u.ID || hash != "hash123" {
		t.Fatalf("get mismatch")
	}

	// duplicate
	if _, err := r.CreateUser(context.Background(), email, "x"); err == nil {
		t.Fatalf("expect duplicate error")
	}
}

func TestRoom_Membership_List(t *testing.T) {
	db := testDB(t)
	r := repo.NewPGRepo(db)

	owner, _ := r.CreateUser(context.Background(), "owner@ex.com", "h")
	guest, _ := r.CreateUser(context.Background(), "guest@ex.com", "h")

	roomPub, err := r.CreateRoom(context.Background(), "general", true, owner.ID)
	if err != nil {
		t.Fatalf("create public room: %v", err)
	}
	roomPriv, err := r.CreateRoom(context.Background(), "secret", false, owner.ID)
	if err != nil {
		t.Fatalf("create private room: %v", err)
	}

	// guest join private
	if err := r.AddMember(context.Background(), roomPriv.ID, guest.ID); err != nil {
		t.Fatalf("add member: %v", err)
	}

	// check guest thấy 2 rooms
	roomsForGuest, err := r.ListRooms(context.Background(), guest.ID)
	if err != nil {
		t.Fatalf("list rooms: %v", err)
	}
	if len(roomsForGuest) < 2 {
		t.Fatalf("expect >=2 rooms, got %d", len(roomsForGuest))
	}

	// check IsMember
	ok, err := r.IsMember(context.Background(), roomPriv.ID, guest.ID)
	if err != nil {
		t.Fatalf("isMember: %v", err)
	}
	if !ok {
		t.Fatalf("expect guest is member of private room")
	}

	ok2, err := r.IsMember(context.Background(), roomPriv.ID, 99999) // user không tồn tại
	if err != nil {
		t.Fatalf("isMember non-exist: %v", err)
	}
	if ok2 {
		t.Fatalf("expect false for non-member")
	}

	_ = roomPub
}

func TestMessage_Save_And_List(t *testing.T) {
	db := testDB(t)
	r := repo.NewPGRepo(db)

	u, _ := r.CreateUser(context.Background(), "m@ex.com", "h")
	room, _ := r.CreateRoom(context.Background(), "r", true, u.ID)

	// save 3 messages
	var ids []int64
	for i := 1; i <= 3; i++ {
		m, err := r.SaveMessage(context.Background(), model.Message{
			RoomID:  room.ID,
			UserID:  u.ID,
			Content: "hello #" + time.Now().Format("15:04:05.000"),
		})
		if err != nil {
			t.Fatalf("save msg: %v", err)
		}
		ids = append(ids, m.ID)
		time.Sleep(5 * time.Millisecond)
	}

	// lấy 2 tin mới nhất
	msgs, err := r.ListMessages(context.Background(), room.ID, 2, nil)
	if err != nil {
		t.Fatalf("list msgs: %v", err)
	}
	if len(msgs) != 2 {
		t.Fatalf("expect 2 msgs, got %d", len(msgs))
	}

	// phân trang: lấy tiếp trước message cuối cùng vừa nhận
	before := msgs[len(msgs)-1].ID
	msgs2, err := r.ListMessages(context.Background(), room.ID, 10, &before)
	if err != nil {
		t.Fatalf("list msgs2: %v", err)
	}
	// tổng phải >= 3
	if len(msgs)+len(msgs2) < 3 {
		t.Fatalf("pagination not working")
	}
}
