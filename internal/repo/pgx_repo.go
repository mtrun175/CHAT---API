package repo

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mtrun175/chat-api/internal/model"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrDuplicate = errors.New("duplicate")
)

type PGRepo struct {
	db      *pgxpool.Pool
	timeout time.Duration
}

func NewPGRepo(db *pgxpool.Pool) *PGRepo {
	return &PGRepo{db: db, timeout: 3 * time.Second}
}

func (r *PGRepo) withTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(ctx, r.timeout)
}

// ---------- Users ----------
func (r *PGRepo) CreateUser(ctx context.Context, email, passHash string) (model.User, error) {
	ctx, cancel := r.withTimeout(ctx)
	defer cancel()

	var u model.User
	q := `INSERT INTO users (email, pass_hash) VALUES ($1,$2)
	      RETURNING id, email, created_at`
	if err := r.db.QueryRow(ctx, q, email, passHash).Scan(&u.ID, &u.Email, &u.CreatedAt); err != nil {
		if pgErr, ok := err.(*pgconn.PgError); ok && pgErr.Code == "23505" {
			return model.User{}, ErrDuplicate
		}
		return model.User{}, fmt.Errorf("create user: %w", err)
	}
	return u, nil
}

func (r *PGRepo) GetUserByEmail(ctx context.Context, email string) (model.User, string, error) {
	ctx, cancel := r.withTimeout(ctx)
	defer cancel()

	var u model.User
	var hash string
	q := `SELECT id, email, created_at, pass_hash FROM users WHERE email=$1`
	err := r.db.QueryRow(ctx, q, email).Scan(&u.ID, &u.Email, &u.CreatedAt, &hash)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.User{}, "", ErrNotFound
		}
		return model.User{}, "", fmt.Errorf("get user: %w", err)
	}
	return u, hash, nil
}

func (r *PGRepo) GetUserByID(ctx context.Context, id int64) (model.User, error) {
	ctx, cancel := r.withTimeout(ctx)
	defer cancel()

	var u model.User
	q := `SELECT id, email, created_at FROM users WHERE id=$1`
	err := r.db.QueryRow(ctx, q, id).Scan(&u.ID, &u.Email, &u.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.User{}, ErrNotFound
		}
		return model.User{}, err
	}
	return u, nil
}

// ---------- Rooms ----------
func (r *PGRepo) CreateRoom(ctx context.Context, name string, isPublic bool, ownerID int64) (model.Room, error) {
	ctx, cancel := r.withTimeout(ctx)
	defer cancel()

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return model.Room{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)

	var room model.Room
	qRoom := `INSERT INTO rooms (name, is_public) VALUES ($1,$2)
	          RETURNING id, name, is_public, created_at`
	if err := tx.QueryRow(ctx, qRoom, name, isPublic).Scan(&room.ID, &room.Name, &room.IsPublic, &room.CreatedAt); err != nil {
		return model.Room{}, fmt.Errorf("insert room: %w", err)
	}

	qMember := `INSERT INTO room_members (room_id, user_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`
	if _, err := tx.Exec(ctx, qMember, room.ID, ownerID); err != nil {
		return model.Room{}, fmt.Errorf("owner join room: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return model.Room{}, fmt.Errorf("commit: %w", err)
	}
	return room, nil
}

func (r *PGRepo) AddMember(ctx context.Context, roomID, userID int64) error {
	ctx, cancel := r.withTimeout(ctx)
	defer cancel()

	q := `INSERT INTO room_members (room_id, user_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`
	if _, err := r.db.Exec(ctx, q, roomID, userID); err != nil {
		return fmt.Errorf("add member: %w", err)
	}
	return nil
}

func (r *PGRepo) ListRooms(ctx context.Context, userID int64) ([]model.Room, error) {
	ctx, cancel := r.withTimeout(ctx)
	defer cancel()

	q := `
SELECT DISTINCT r.id, r.name, r.is_public, r.created_at
FROM rooms r
LEFT JOIN room_members m ON m.room_id = r.id AND m.user_id = $1
WHERE r.is_public = TRUE OR m.user_id IS NOT NULL
ORDER BY r.created_at DESC`
	rows, err := r.db.Query(ctx, q, userID)
	if err != nil {
		return nil, fmt.Errorf("list rooms: %w", err)
	}
	defer rows.Close()

	var out []model.Room
	for rows.Next() {
		var r0 model.Room
		if err := rows.Scan(&r0.ID, &r0.Name, &r0.IsPublic, &r0.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan room: %w", err)
		}
		out = append(out, r0)
	}
	return out, nil
}

// ---------- Messages ----------
func (r *PGRepo) SaveMessage(ctx context.Context, m model.Message) (model.Message, error) {
	ctx, cancel := r.withTimeout(ctx)
	defer cancel()

	q := `INSERT INTO messages (room_id, user_id, content)
	      VALUES ($1,$2,$3)
	      RETURNING id, room_id, user_id, content, created_at`
	var out model.Message
	if err := r.db.QueryRow(ctx, q, m.RoomID, m.UserID, m.Content).
		Scan(&out.ID, &out.RoomID, &out.UserID, &out.Content, &out.CreatedAt); err != nil {
		return model.Message{}, fmt.Errorf("save message: %w", err)
	}
	return out, nil
}

func (r *PGRepo) ListMessages(ctx context.Context, roomID int64, limit int, beforeID *int64) ([]model.Message, error) {
	ctx, cancel := r.withTimeout(ctx)
	defer cancel()

	var beforeTs *time.Time
	if beforeID != nil {
		qTs := `SELECT created_at FROM messages WHERE id=$1 AND room_id=$2`
		var ts time.Time
		if err := r.db.QueryRow(ctx, qTs, *beforeID, roomID).Scan(&ts); err == nil {
			beforeTs = &ts
		}
	}

	q := `
SELECT id, room_id, user_id, content, created_at
FROM messages
WHERE room_id = $1 AND ($2::timestamptz IS NULL OR created_at < $2)
ORDER BY created_at DESC
LIMIT $3`
	rows, err := r.db.Query(ctx, q, roomID, beforeTs, limit)
	if err != nil {
		return nil, fmt.Errorf("list messages: %w", err)
	}
	defer rows.Close()

	var out []model.Message
	for rows.Next() {
		var m model.Message
		if err := rows.Scan(&m.ID, &m.RoomID, &m.UserID, &m.Content, &m.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan message: %w", err)
		}
		out = append(out, m)
	}
	return out, nil
}

// ---------- Helpers ----------
func (r *PGRepo) IsMember(ctx context.Context, roomID, userID int64) (bool, error) {
	ctx, cancel := r.withTimeout(ctx)
	defer cancel()

	q := `SELECT 1 FROM room_members WHERE room_id=$1 AND user_id=$2 LIMIT 1`
	var tmp int
	err := r.db.QueryRow(ctx, q, roomID, userID).Scan(&tmp)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("is member: %w", err)
	}
	return true, nil
}
