// internal/repo/repo.go
package repo

import (
	"context"

	"github.com/mtrun175/chat-api/internal/model"
)

type Repo interface {
	CreateUser(ctx context.Context, email, passHash string) (model.User, error)
	GetUserByEmail(ctx context.Context, email string) (model.User, string /*hash*/, error)
	GetUserByID(ctx context.Context, id int64) (model.User, error) // ✅ mới

	CreateRoom(ctx context.Context, name string, isPublic bool, ownerID int64) (model.Room, error)
	AddMember(ctx context.Context, roomID, userID int64) error
	ListRooms(ctx context.Context, userID int64) ([]model.Room, error)
	IsMember(ctx context.Context, roomID, userID int64) (bool, error)

	SaveMessage(ctx context.Context, m model.Message) (model.Message, error)
	ListMessages(ctx context.Context, roomID int64, limit int, beforeID *int64) ([]model.Message, error)
}
