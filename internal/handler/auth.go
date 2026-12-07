package handler

import (
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/alexedwards/scs/v2"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"

	"publikasi-ai/internal/models"
	"publikasi-ai/internal/repository"
)

type AuthHandler struct {
	Users    *repository.UserRepository
	Sessions *scs.SessionManager
}

type registerRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// Register implements POST /api/auth/register.
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := decodeJSON(r, &req); err != nil {
		badRequest(w, "Payload registrasi tidak valid.", err.Error())
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	name := strings.TrimSpace(req.Name)
	password := req.Password

	if email == "" || len(email) > 255 || !validEmail(email) {
		badRequest(w, "Alamat email tidak valid.", "email")
		return
	}
	if name == "" || utf8.RuneCountInString(name) > 150 {
		badRequest(w, "Nama wajib diisi dan maksimal 150 karakter.", "name")
		return
	}
	if len(password) < 8 {
		badRequest(w, "Kata sandi minimal 8 karakter.", "password")
		return
	}
	if len(password) > 72 {
		badRequest(w, "Kata sandi maksimal 72 karakter.", "password")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		internalError(w)
		return
	}

	user := models.User{
		ID:           uuid.NewString(),
		Email:        email,
		Name:         name,
		PasswordHash: string(hash),
	}
	if err := h.Users.Create(r.Context(), user); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			writeError(w, http.StatusConflict, "EMAIL_EXISTS", "Email sudah terdaftar. Silakan masuk atau gunakan email lain.", "email")
			return
		}
		internalError(w)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"user_id": user.ID,
		"message": "Akun berhasil dibuat. Silakan masuk untuk melanjutkan.",
	})
}

// Login implements POST /api/auth/login.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(r, &req); err != nil {
		badRequest(w, "Payload login tidak valid.", err.Error())
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	password := req.Password
	if email == "" || password == "" {
		badRequest(w, "Email dan kata sandi wajib diisi.")
		return
	}

	user, err := h.Users.ByEmail(r.Context(), email)
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Email atau kata sandi salah.")
		return
	}
	if err != nil {
		internalError(w)
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		writeError(w, http.StatusUnauthorized, "INVALID_CREDENTIALS", "Email atau kata sandi salah.")
		return
	}

	if err := h.Sessions.RenewToken(r.Context()); err != nil {
		internalError(w)
		return
	}
	h.Sessions.Put(r.Context(), "user_id", user.ID)
	h.Sessions.Put(r.Context(), "email", user.Email)
	h.Sessions.Put(r.Context(), "name", user.Name)

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"user_id": user.ID,
		"email":   user.Email,
		"name":    user.Name,
	})
}

// Logout implements POST /api/auth/logout.
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if err := h.Sessions.Destroy(r.Context()); err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"message": "Anda telah keluar dari sesi ini.",
	})
}

// Me implements GET /api/auth/me and is used by the SPA to bootstrap state.
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	userID := userIDFrom(r)
	user, err := h.Users.ByID(r.Context(), userID)
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid atau telah kadaluarsa.")
		return
	}
	if err != nil {
		internalError(w)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"user_id":    user.ID,
		"email":      user.Email,
		"name":       user.Name,
		"created_at": user.CreatedAt,
	})
}

func validEmail(email string) bool {
	addr, err := mail.ParseAddress(email)
	if err != nil {
		return false
	}
	return strings.EqualFold(addr.Address, email) && strings.Contains(email, "@")
}
