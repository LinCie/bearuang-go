package domain

type Session struct {
	ID     string `db:"id"`
	UserID string `db:"user_id"`
}
