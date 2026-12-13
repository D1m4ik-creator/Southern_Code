package workflow

import (
	"errors"
	"time"
)

var ErrLogin = errors.New("неверный логин или пароль")
var ErrLoginTaken = errors.New("логин уже используется")
var ErrSession = errors.New("сессия недействительна или истекла")

type Session struct {
	ID        string    `json:"id"`
	Login     string    `json:"-"`
	UserAgent string    `json:"user_agent"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Current   bool      `json:"current"`
}

type Message struct {
	ID        int64     `json:"id"`
	From      string    `json:"from"`
	To        string    `json:"to"`
	Text      string    `json:"text"`
	CreatedAt time.Time `json:"created_at"`
}
