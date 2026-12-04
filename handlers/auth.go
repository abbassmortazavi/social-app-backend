package handlers

import (
	"auth-api/models"
	"auth-api/pkg/auth"
	"auth-api/pkg/middleware"
	"auth-api/pkg/utils"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	_ "golang.org/x/crypto/bcrypt"
)

type AuthHandler struct {
	users      *models.UserStore
	tokens     *auth.TokenManager
	tokenStore *models.TokenStore
}
type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

type UserResponse struct {
	Token *TokenResponse `json:"token,omitempty"`
	User  interface{}    `json:"user"`
}

type refreshTokenRequest struct {
	RefreshToken string `json:"refresh_token"`
}

func NewAuthHandler(users *models.UserStore, tokens *auth.TokenManager, tokenStore *models.TokenStore) *AuthHandler {
	return &AuthHandler{
		users:      users,
		tokens:     tokens,
		tokenStore: tokenStore,
	}
}

type CredentialsRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name"`
	Bio      string `json:"bio"`
}
type UpdateProfileRequest struct {
	Name        string `json:"name"`
	Bio         string `json:"bio"`
	Address     string `json:"address"`
	PhoneNumber string `json:"phone_number"`
	Image       string `json:"image"`
}

func (h *AuthHandler) issueTokens(user *models.User) (*TokenResponse, error) {
	access, eccessEx, err := h.tokens.GenerateAccessToken(user.ID, user.Email, user.Name)
	if err != nil {
		return nil, err
	}
	refresh, refreshEx, err := h.tokens.GenerateRefreshToken()
	if err != nil {
		return nil, err
	}
	err = h.tokenStore.ReplaceForUser(user.ID,
		models.NewToken{Type: auth.Access, Hash: auth.HashToken(access), ExpiresAt: eccessEx},
		models.NewToken{Type: auth.Refresh, Hash: auth.HashToken(refresh), ExpiresAt: refreshEx},
	)
	if err != nil {
		return nil, err
	}
	return &TokenResponse{
		AccessToken:  access,
		RefreshToken: refresh,
		ExpiresIn:    int64(h.tokens.AccessTTL),
	}, nil
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var c CredentialsRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1048576)).Decode(&c); err != nil {
		utils.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if c.Email == "" || c.Password == "" {
		utils.WriteError(w, http.StatusBadRequest, "Missing email or password")
		return
	}
	c.Email = strings.TrimSpace(strings.ToLower(c.Email))
	user, err := h.users.FindByEmail(c.Email)
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(c.Password)); err != nil {
		utils.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	token, err := h.issueTokens(user)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	tk := &TokenResponse{
		AccessToken:  token.AccessToken,
		RefreshToken: token.RefreshToken,
		ExpiresIn:    int64(h.tokens.AccessTTL),
	}
	userResponse := UserResponse{
		Token: tk,
		User:  user,
	}
	utils.WriteJson(w, http.StatusOK, userResponse)
}
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var c CredentialsRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1048576)).Decode(&c); err != nil {
		utils.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	c.Email = strings.TrimSpace(strings.ToLower(c.Email))
	if c.Email == "" || len(c.Password) < 6 {
		utils.WriteError(w, http.StatusBadRequest, "email required and password must be at least 6 chars")
		return
	}
	user := &models.User{}
	hash, err := bcrypt.GenerateFromPassword([]byte(c.Password), bcrypt.DefaultCost)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	user.Password = string(hash)
	user.Email = c.Email
	user.Name = c.Name
	user.Bio = c.Bio
	err = h.users.Create(user)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	getUser, err := h.users.FindByEmail(c.Email)
	token, err := h.issueTokens(getUser)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	tk := &TokenResponse{
		AccessToken:  token.AccessToken,
		RefreshToken: token.RefreshToken,
		ExpiresIn:    int64(h.tokens.AccessTTL),
	}

	userResponse := &UserResponse{
		Token: tk,
		User:  getUser,
	}

	log.Println("Registered user:", user)
	utils.WriteJson(w, http.StatusOK, userResponse)
}
func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req refreshTokenRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil || req.RefreshToken == "" {
		utils.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}

	userID, err := h.tokenStore.FindUserIDByRefresh(auth.HashToken(req.RefreshToken))
	if err != nil {
		if errors.Is(err, models.ErrTokenNotFound) {
			utils.WriteError(w, http.StatusUnauthorized, "invalid refresh token")
			return
		}
		log.Printf("refresh: %v", err)
		utils.WriteError(w, http.StatusInternalServerError, "server error")
		return
	}

	user, err := h.users.FindByID(userID)
	if err != nil {
		utils.WriteError(w, http.StatusUnauthorized, "invalid refresh token")
		return
	}

	pair, err := h.issueTokens(user)
	if err != nil {
		log.Printf("refresh: %v", err)
		utils.WriteError(w, http.StatusInternalServerError, "server error")
		return
	}
	utils.WriteJson(w, http.StatusOK, pair)
}

type UserMeData struct {
	User models.User `json:"user"`
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFrom(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	userMe := UserMeData{
		User: models.User{
			Email: user.Email,
			Name:  user.Name,
			ID:    user.ID,
		},
	}
	utils.WriteJson(w, http.StatusOK, userMe)
}
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFrom(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if err := h.tokenStore.DeleteAllForUser(user.ID); err != nil {
		log.Printf("logout: %v", err)
		utils.WriteError(w, http.StatusInternalServerError, "server error")
		return
	}
	utils.WriteJson(w, http.StatusOK, map[string]string{"message": "logged out"})
}

func (h *AuthHandler) Update(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFrom(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req UpdateProfileRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		utils.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	userData := models.User{
		Name:        req.Name,
		Address:     req.Address,
		Bio:         req.Bio,
		PhoneNumber: req.PhoneNumber,
		ID:          user.ID,
	}
	err := h.users.Update(&userData)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	res, err := h.users.FindByID(user.ID)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}

	utils.WriteJson(w, http.StatusOK, &UserResponse{
		User: res,
	})
}

const maxUploads = 5 << 20 //5MB
var allowedTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

func (h *AuthHandler) Upload(w http.ResponseWriter, r *http.Request) {
	user, ok := middleware.UserFrom(r.Context())
	if !ok {
		utils.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploads)
	if err := r.ParseMultipartForm(maxUploads); err != nil {
		utils.WriteError(w, http.StatusBadRequest, "file is too large")
		return
	}
	file, _, err := r.FormFile("image")
	if err != nil {
		utils.WriteError(w, http.StatusBadRequest, "image field is required")
		return
	}
	defer file.Close()

	buf := make([]byte, 512)
	n, err := file.Read(buf)
	if err != nil && err != io.EOF {
		utils.WriteError(w, http.StatusInternalServerError, "cannot read file")
		return
	}
	contentType := http.DetectContentType(buf[:n])
	ext, ok := allowedTypes[contentType]
	if !ok {
		utils.WriteError(w, http.StatusUnsupportedMediaType, "unsupported media type")
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "cannot seek file")
		return
	}
	name := uuid.NewString() + ext
	if err := os.MkdirAll("uploads", 0o755); err != nil {
		utils.WriteError(w, http.StatusInternalServerError, "cannot create directory")
		return
	}
	dst, err := os.Create(filepath.Join("uploads", name))
	if err != nil {
		log.Printf("upload: %v", err)
		utils.WriteError(w, http.StatusInternalServerError, "cannot save file")
		return
	}
	defer dst.Close()
	if _, err := io.Copy(dst, file); err != nil {
		log.Printf("upload: %v", err)
		utils.WriteError(w, http.StatusInternalServerError, "cannot save file")
		return
	}

	res, err := h.users.FindByID(user.ID)
	if err != nil {
		utils.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if res.Image != "" {
		//ex := strings.Split(res.Image, "/uploads/")
		err := findAndDeleteFile("uploads", path.Base(res.Image))
		if err != nil {
			log.Printf("upload: %v", err)
			utils.WriteError(w, http.StatusInternalServerError, "cannot delete file")
			return
		}
	}

	imageUrl := fmt.Sprintf("/uploads/%s", name)
	if err := h.users.Upload(user.ID, imageUrl); err != nil {
		os.Remove(dst.Name())
		utils.WriteError(w, http.StatusInternalServerError, "cannot upload file")
		return
	}

	utils.WriteJson(w, http.StatusOK, &UserResponse{
		User: res,
	})

}
func findAndDeleteFile(dir, name string) error {
	return filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && d.Name() == name {
			if err := os.Remove(path); err != nil {
				return err
			}
		}
		return nil
	})
}
