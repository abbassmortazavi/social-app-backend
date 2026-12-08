package handlers

import (
	"auth-api/internal/files"
	"auth-api/models"
	"auth-api/pkg/middleware"
	"auth-api/pkg/utils"
	"errors"
	"log"
	"net/http"
	"os"
)

type PostHandler struct {
	posts *models.PostStore
	users *models.UserStore
	files *files.Service
}

func NewPostHandler(posts *models.PostStore, users *models.UserStore, files *files.Service) *PostHandler {
	return &PostHandler{
		posts: posts,
		users: users,
		files: files,
	}
}

type CreatePostRequest struct {
	Body string `json:"body"`
	File string `json:"file"`
}
type CreatePostResponse struct {
	post *models.Post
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

	var filePath *string
	file, _, err := r.FormFile("file")
	switch {
	case err == nil:
		defer file.Close()
		saved, err := p.files.Save(file, "posts")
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
			}
			return
		}
		filePath = &saved
	case errors.Is(err, os.ErrNotExist):
		utils.WriteError(w, http.StatusNotFound, "file does not exist")
		return
	default:
		utils.WriteError(w, http.StatusInternalServerError, "something went wrong")
		return
	}
	if filePath == nil && body == "" {
		utils.WriteError(w, http.StatusBadRequest, "post body is empty")
		return
	}
	post := &models.Post{
		Body: body,
		File: filePath,
		User: models.User{
			ID: user.ID,
		},
	}
	postID, err := p.posts.Create(post)
	log.Println("postID", postID)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "something went wrong")
		return
	}
	fetchPost, err := p.posts.FindByID(postID)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "post not found")
		return
	}
	res := CreatePostResponse{
		post: fetchPost,
	}
	utils.WriteJson(w, http.StatusCreated, res)
}
func (p *PostHandler) List(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFrom(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	posts, err := p.posts.GetAll(user.ID)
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

	post, err := p.posts.FindByID(postID)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "post not found")
		return
	}
	utils.WriteJson(w, http.StatusOK, post)
}
