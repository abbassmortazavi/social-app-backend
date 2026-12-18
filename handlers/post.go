package handlers

import (
	"auth-api/internal/files"
	"auth-api/models"
	"auth-api/pkg/middleware"
	"auth-api/pkg/realtime"
	"auth-api/pkg/utils"
	"errors"
	"log"
	"net/http"
	"os"
	"path"
	"strconv"
)

type PostHandler struct {
	posts *models.PostStore
	users *models.UserStore
	files *files.Service
	hub   *realtime.Hub
}

func NewPostHandler(posts *models.PostStore, users *models.UserStore, files *files.Service, hub *realtime.Hub) *PostHandler {
	return &PostHandler{
		posts: posts,
		users: users,
		files: files,
		hub:   hub,
	}
}

type CreatePostRequest struct {
	Body string `json:"body"`
	File string `json:"file"`
}
type CreatePostResponse struct {
	Post *models.Post `json:"post"`
}
type ListPostsResponse struct {
	Posts []*models.Post `json:"posts"`
}

func (p *PostHandler) Create(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFrom(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, p.files.MaxUploads)
	if err := r.ParseMultipartForm(p.files.MaxUploads); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "file is too large")
		return
	}

	defer r.MultipartForm.RemoveAll()
	body := r.FormValue("body")

	var filePath, fileType string
	file, _, err := r.FormFile("file")
	if file != nil {
		defer file.Close()
		switch {
		case err == nil:
			defer file.Close()
			filePath, fileType, err = p.files.Save(file, "posts")

			if err != nil {
				switch {
				case errors.Is(err, files.ErrUnSupportedType):
					utils.WriteError(w, http.StatusUnsupportedMediaType, "file is not supported")
					return
				case errors.Is(err, files.ErrFileTooLarge):
					utils.WriteError(w, http.StatusBadRequest, "file is too large")
					return
				default:
					utils.WriteError(w, http.StatusInternalServerError, "something went wrong")
					return
				}
				return
			}

		case errors.Is(err, os.ErrNotExist):
			utils.WriteError(w, http.StatusNotFound, "file does not exist")
			return
		default:
			utils.WriteError(w, http.StatusInternalServerError, "server internal error")
			return
		}
		if body == "" {
			utils.WriteError(w, http.StatusBadRequest, "post body is empty")
			return
		}
	}

	post := &models.Post{
		Body:     body,
		File:     filePath,
		FileType: fileType,
		User: models.User{
			ID: user.ID,
		},
	}
	post, err = p.posts.Create(post)
	if err != nil {
		log.Printf("error creating post: %v", err)
		utils.WriteError(w, http.StatusInternalServerError, "something went wrong")
		return
	}

	res := CreatePostResponse{
		Post: post,
	}
	p.hub.Broadcast(realtime.Event{Type: "post", Data: res})
	utils.WriteJson(w, http.StatusCreated, res)
}
func (p *PostHandler) List(w http.ResponseWriter, r *http.Request) {
	_, ok := middleware.UserFrom(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	q := r.URL.Query()
	limit := q.Get("limit")
	if limit == "" {
		limit = "100"
	}
	convLimit, err := strconv.Atoi(limit)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "limit is invalid")
		return
	}
	offset := q.Get("offset")
	if offset == "" {
		offset = "0"
	}
	convOffset, err := strconv.Atoi(offset)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "offset is invalid")
		return
	}
	posts, err := p.posts.GetAll(convLimit, convOffset)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "user has no posts")
		return
	}
	res := &ListPostsResponse{
		Posts: posts,
	}
	utils.WriteJson(w, http.StatusOK, res)
}
func (p *PostHandler) Delete(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFrom(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	postID, err := utils.GetPathParamInt(r, "id")
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	post, err := p.posts.FindByID(int64(postID))

	if post.File != "" {
		err := p.files.FindAndDeleteFile("uploads/posts", path.Base(post.File))
		if err != nil {
			utils.WriteError(w, http.StatusInternalServerError, "file is not found")
			return
		}
	}

	err = p.posts.Delete(postID, user.ID)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "post not found")
		return
	}

	utils.WriteJson(w, http.StatusOK, "post deleted successfully")
}
func (p *PostHandler) Get(w http.ResponseWriter, r *http.Request) {
	_, ok := middleware.UserFrom(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	postID, err := utils.GetPathParamInt(r, "id")
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}

	post, err := p.posts.FindByID(int64(postID))
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "post not found")
		return
	}
	utils.WriteJson(w, http.StatusOK, post)
}
func (p *PostHandler) Update(w http.ResponseWriter, r *http.Request) {
	_, ok := middleware.UserFrom(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	postID, err := utils.GetPathParamInt(r, "id")
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "invalid id")
		return
	}
	body := r.FormValue("body")
	file, _, err := r.FormFile("file")
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "file is required")
		return
	}
	defer file.Close()

	r.Body = http.MaxBytesReader(w, r.Body, p.files.MaxUploads)
	if err := r.ParseMultipartForm(p.files.MaxUploads); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "file is too large")
		return
	}
	defer r.MultipartForm.RemoveAll()

	post, err := p.posts.FindByID(int64(postID))
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "post not found")
		return
	}
	if post.File != "" {
		err := p.files.FindAndDeleteFile("uploads/posts", path.Base(post.File))
		if err != nil {
			utils.WriteError(w, http.StatusInternalServerError, "file is not found")
			return
		}
	}

	fileUrl, fileType, err := p.files.Save(file, "posts")
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "file can't be saved")
		return
	}
	post = &models.Post{
		ID:       int64(postID),
		Body:     body,
		File:     fileUrl,
		FileType: fileType,
	}

	err = p.posts.Update(post)
	if err != nil {
		log.Println("err", err)
		utils.WriteError(w, http.StatusInternalServerError, "post can't be updated")
		return
	}
	fetchPost, err := p.posts.FindByID(int64(postID))
	data := CreatePostResponse{
		Post: fetchPost,
	}

	utils.WriteJson(w, http.StatusOK, data)
}
