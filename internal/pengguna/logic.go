package pengguna

import (
	"errors"
	"log"
	"net/http"
	"path-api/internal/db"
	"path-api/internal/files"
	"path-api/internal/utils"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"
	"golang.org/x/crypto/bcrypt"
)

// Get godoc
//
//	@Summary		Mendapatkan informasi pengguna
//	@Description	Mendapatkan informasi pengguna dengan parsing ID pengguna dari token
//	@Tags			Pengguna
//	@Produce		json
//	@Param			Authorization	header		string	true	"Token"
//	@Success		200				{object}	GetPenggunaSuccessResponse
//	@Failure		401				{object}	GetPenggunaFailure401Response
//	@Failure		400				{object}	GetPenggunaFailure400Response
//	@Router			/pengguna [get]
func (h *Handler) Get(c *echo.Context) error {
	claims, err := utils.GetClaims(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Tidak dapat mengakses data klaim")
	}

	pengguna, err := h.db.GetPengguna(c.Request().Context(), claims.UserID)
	if err != nil {
		log.Println(err)
		return echo.NewHTTPError(http.StatusNotFound, "Data pengguna tidak ditemukan")
	}

	return c.JSON(http.StatusOK, pengguna)
}

// UpdateEmail godoc
//
//	@Summary		Update Email Pengguna
//	@Description	Memperbarui email pengguna yang sedang login
//	@Tags			Pengguna
//	@Accept			json
//	@Produce		json
//	@Param			request		body		UpdateEmailRequest	true	"Update Email Request Payload"
//	@Success		200			{object}	UpdatePenggunaResponse
//	@Failure		400,401,500	{object}	utils.HTTPResponse
//	@Router			/pengguna/email [patch]
func (h *Handler) UpdateEmail(c *echo.Context) error {
	claims, err := utils.GetClaims(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Tidak dapat mengakses data klaim")
	}

	req := new(UpdateEmailRequest)
	if err := c.Bind(req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	if err := c.Validate(req); err != nil {
		return utils.ValidationErrorHandler(c, err)
	}

	_, err = h.db.GetPasswordPenggunaByEmail(c.Request().Context(), req.Email)
	if err == nil {
		log.Println("email sudah terdaftarkan")
		return echo.NewHTTPError(http.StatusBadRequest, "email sudah terdaftarkan!")
	}

	updatedUser, err := h.db.UpdateEmailPengguna(c.Request().Context(), db.UpdateEmailPenggunaParams{
		ID:    claims.UserID,
		Email: req.Email,
	})
	if err != nil {
		log.Println(err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Gagal memperbarui email")
	}

	return c.JSON(http.StatusOK, map[string]interface{}{
		"message": "Email berhasil diperbarui",
		"data":    updatedUser,
	})
}

// UpdatePhone godoc
//
//	@Summary		Update Nomor HP Pengguna
//	@Description	Memperbarui nomor handphone pengguna yang sedang login
//	@Tags			Pengguna
//	@Accept			json
//	@Produce		json
//	@Param			request		body		UpdatePhoneRequest	true	"Update Phone Request Payload"
//	@Success		200			{object}	UpdatePenggunaResponse
//	@Failure		400,401,500	{object}	utils.HTTPResponse
//	@Router			/pengguna/phone [patch]
func (h *Handler) UpdatePhone(c *echo.Context) error {
	claims, err := utils.GetClaims(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Tidak dapat mengakses data klaim")
	}

	req := new(UpdatePhoneRequest)
	if err := c.Bind(req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	if err := c.Validate(req); err != nil {
		return utils.ValidationErrorHandler(c, err)
	}

	phonePg := pgtype.Text{String: req.Phone, Valid: true}

	updatedUser, err := h.db.UpdatePhonePengguna(c.Request().Context(), db.UpdatePhonePenggunaParams{
		ID:    claims.UserID,
		Phone: phonePg,
	})
	if err != nil {
		log.Println(err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Gagal memperbarui nomor HP")
	}

	return c.JSON(http.StatusOK, map[string]interface{}{
		"message": "Nomor HP berhasil diperbarui",
		"data":    updatedUser,
	})
}

// UpdateProfilePicture godoc
//
//	@Summary		Update Foto Profil Pengguna
//	@Description	Memperbarui foto profil pengguna (PNG/JPG, maks 5MB, rasio 1:1)
//	@Tags			Pengguna
//	@Accept			multipart/form-data
//	@Produce		json
//	@Param			profile_picture	formData	file	true	"File foto profil"
//	@Success		200				{object}	UpdatePenggunaResponse
//	@Failure		400,401,500		{object}	utils.HTTPResponse
//	@Router			/pengguna/profile-picture [patch]
func (h *Handler) UpdateProfilePicture(c *echo.Context) error {
	claims, err := utils.GetClaims(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Tidak dapat mengakses data klaim")
	}

	req := new(UpdateProfilePictureRequest)
	if err := c.Bind(req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "request tidak sesuai")
	}
	if err := c.Validate(req); err != nil {
		return utils.ValidationErrorHandler(c, err)
	}

	path, err := files.SaveProfilePicture(claims.UserID, req.ProfilePicture)
	if err != nil {
		var valErr *files.ProfilePictureValidationError
		if errors.As(err, &valErr) {
			return echo.NewHTTPError(http.StatusBadRequest, valErr.Message)
		}
		log.Println(err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Gagal memperbarui foto profil")
	}

	updatedPengguna, err := h.db.UpdateProfilePicturePengguna(c.Request().Context(), db.UpdateProfilePicturePenggunaParams{
		ID:             claims.UserID,
		ProfilePicture: pgtype.Text{String: path, Valid: true},
	})
	if err != nil {
		log.Println(err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Gagal memperbarui foto profil")
	}

	return c.JSON(http.StatusOK, map[string]interface{}{
		"message": "Foto profil berhasil diperbarui",
		"data":    updatedPengguna,
	})
}

// ResetPassword godoc
//
//	@Summary		Reset Password Pengguna
//	@Description	Mengganti password akun sendiri dalam 10 menit sejak login
//	@Tags			Pengguna
//	@Accept			json
//	@Produce		json
//	@Param			request			body		ResetPasswordRequest	true	"Reset Password Request Payload"
//	@Success		200				{object}	utils.HTTPResponse
//	@Failure		400,401,404,500	{object}	utils.HTTPResponse
//	@Router			/pengguna/reset-password [post]
func (h *Handler) ResetPassword(c *echo.Context) error {
	claims, err := utils.GetClaims(c)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "Tidak dapat mengakses informasi user")
	}

	if claims.IssuedAt == nil || claims.IssuedAt.Time.After(time.Now()) || time.Since(claims.IssuedAt.Time) > 10*time.Minute {
		return echo.NewHTTPError(http.StatusForbidden, "Silakan keluar dan masuk kembali sebelum mengganti password")
	}

	req := new(ResetPasswordRequest)
	if err := c.Bind(req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	if err := c.Validate(req); err != nil {
		return utils.ValidationErrorHandler(c, err)
	}

	password, err := h.db.GetPasswordPenggunaByID(c.Request().Context(), claims.UserID)
	if err != nil {
		log.Println(err)
		return echo.NewHTTPError(http.StatusNotFound, "Pengguna tidak ditemukan")
	}

	if !password.Valid || password.String == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "Akun OAuth tidak memiliki password")
	}

	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		log.Println(err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Gagal memproses password baru")
	}

	err = h.db.UpdatePasswordPengguna(c.Request().Context(), db.UpdatePasswordPenggunaParams{
		ID:       claims.UserID,
		Password: pgtype.Text{String: string(hashedPassword), Valid: true},
	})

	if err != nil {
		log.Println(err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Gagal mereset password")
	}

	return c.JSON(http.StatusOK, map[string]string{
		"message": "Reset password berhasil",
	})
}
