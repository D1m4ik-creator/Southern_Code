package workflow

import (
	"errors"
	"time"

	"github.com/D1m4ik-creator/Southern_Code/backend/internal/mentor"
)

var ErrLogin = errors.New("неверный логин или пароль")
var ErrLoginTaken = errors.New("логин уже используется")

type Session struct {
	User      mentor.User `json:"user"`
	Token     string      `json:"token"`
	ExpiresAt time.Time   `json:"expires_at"`
}

type Message struct {
	ID        int64     `json:"id"`
	From      string    `json:"from"`
	To        string    `json:"to"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}
