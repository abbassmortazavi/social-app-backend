package models

import (
	"database/sql"
	"errors"
	"log"
	"time"
)

var (
	ErrPostNotFound = errors.New("post not found")
)

type Post struct {
	ID        int64     `json:"id"`
	User      User      `json:"user"`
	Body      string    `json:"body"`
	File      string    `json:"file"`
	FileType  string    `json:"file_type"`
	CreatedAt time.Time `json:"created_at"`
}

type PostStore struct {
	db *sql.DB
}

func NewPostStore(db *sql.DB) *PostStore {
	return &PostStore{db}
}
func (s *PostStore) Create(post *Post) (*Post, error) {
	query := `INSERT INTO posts (body, file, user_id, file_type) VALUES ($1, $2, $3, $4) RETURNING id`
	var id int64
	err := s.db.QueryRow(query, post.Body, post.File, post.User.ID, post.FileType).Scan(&id)
	post, err = s.FindByID(id)
	if err != nil {
		return nil, err
	}
	return post, nil
}
func (s *PostStore) FindByID(id int64) (*Post, error) {
	query := `SELECT p.id, p.body, p.file, p.file_type, p.created_at,
    	u.id as user_idd, u.email, u.name, COALESCE(u.image, '')
		FROM posts as p 
		JOIN users as u ON p.user_id = u.id
		 WHERE p.id = $1`
	row := s.db.QueryRow(query, id)
	post := &Post{}
	err := row.Scan(
		&post.ID,
		&post.Body,
		&post.File,
		&post.FileType,
		&post.CreatedAt,
		&post.User.ID,
		&post.User.Email,
		&post.User.Name,
		&post.User.Image,
	)
	if err != nil {
		if errors.Is(sql.ErrNoRows, err) {
			return nil, ErrPostNotFound
		}
		return nil, err
	}
	return post, nil
}
func (s *PostStore) Update(post *Post) error {
	q := `UPDATE posts SET body=$1,file=$2 where id = $3`
	_, err := s.db.Exec(q,
		post.Body,
		post.File,
		post.ID)
	if err != nil {
		return err
	}

	return nil
}
func (s *PostStore) Delete(postID, userID int) error {
	query := `DELETE FROM posts WHERE id = $1 and user_id = $2`
	_, err := s.db.Exec(query, postID, userID)
	if err != nil {
		return err
	}
	return nil
}
func (s *PostStore) GetAll(limit, offset int) ([]*Post, error) {
	query := `SELECT p.id, p.body, p.file, p.file_type, p.created_at,
       u.id AS user_id, u.name, u.email, COALESCE(u.image, '')
		FROM posts as p
		JOIN users as u ON p.user_id = u.id
   		ORDER BY created_at DESC
   		LIMIT $1 OFFSET $2`
	rows, err := s.db.Query(query, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var posts []*Post
	for rows.Next() {
		post := Post{}
		err := rows.Scan(
			&post.ID,
			&post.Body,
			&post.File,
			&post.FileType,
			&post.CreatedAt,
			&post.User.ID,
			&post.User.Name,
			&post.User.Email,
			&post.User.Image,
		)
		if err != nil {
			log.Println(err)
			return nil, err
		}
		posts = append(posts, &post)
	}
	return posts, nil
}
