package models

import (
	"database/sql"
	"errors"
	"time"
)

var (
	ErrPostNotFound = errors.New("post not found")
)

type Post struct {
	ID        int       `json:"id"`
	User      User      `json:"user"`
	Body      string    `json:"body"`
	File      *string   `json:"file"`
	CreatedAt time.Time `json:"created_at"`
}

type PostStore struct {
	db *sql.DB
}

func NewPostStore(db *sql.DB) *PostStore {
	return &PostStore{db}
}
func (s *PostStore) Create(post *Post) (int, error) {
	query := `INSERT INTO posts (body, file, user_id) VALUES ($1, $2, $3) RETURNING id`
	_, err := s.db.Exec(query, post.Body, post.File, post.User.ID)
	if err != nil {
		return 0, err
	}
	return post.ID, nil
}
func (s *PostStore) FindByID(id int) (*Post, error) {
	query := `SELECT id, body, file, user_id, created_at FROM posts WHERE id = $1`
	row := s.db.QueryRow(query, id)
	post := &Post{}
	err := row.Scan(
		&post.ID,
		&post.Body,
		&post.File,
		&post.User,
		&post.CreatedAt)
	if err != nil {
		if errors.Is(sql.ErrNoRows, err) {
			return nil, ErrPostNotFound
		}
		return nil, err
	}
	return post, nil
}
func (s *PostStore) Update(post *Post) error {
	q := `UPDATE users SET body=$1,file=$2 where id = $5`
	_, err := s.db.Exec(q,
		post.Body,
		post.File,
		post.ID)
	if err != nil {
		return err
	}
	return nil
}
func (s *PostStore) Delete(id int) error {
	query := `DELETE FROM posts WHERE id = $1`
	_, err := s.db.Exec(query, id)
	if err != nil {
		return err
	}
	return nil
}
