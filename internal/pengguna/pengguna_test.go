package pengguna

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"path-api/internal/db"
	"path-api/internal/utils"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"
	"github.com/pashagolub/pgxmock/v6"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

func setAuthContext(c *echo.Context, userID int32, admin bool) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &utils.JWTCustomClaims{
		UserID:           userID,
		Admin:            admin,
		RegisteredClaims: jwt.RegisteredClaims{IssuedAt: jwt.NewNumericDate(time.Now())},
	})
	c.Set("user", token)
}

func TestGetPengguna(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockPool.Close()

	queries := db.New(mockPool)
	h := New(queries)

	e := echo.New()
	e.Validator = utils.NewValidator()

	t.Run("successful get with password", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/pengguna", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 1, false)

		rows := pgxmock.NewRows([]string{"id", "nama", "email", "phone", "profile_picture", "role", "admin", "has_password"}).
			AddRow(int32(1), "John Doe", "john@example.com", pgtype.Text{String: "", Valid: false}, pgtype.Text{String: "", Valid: false}, "murid", false, true)

		mockPool.ExpectQuery("SELECT").WithArgs(int32(1)).WillReturnRows(rows)

		err := h.Get(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, true, resp["has_password"])
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("successful get OAuth user without password", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/pengguna", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 2, false)

		rows := pgxmock.NewRows([]string{"id", "nama", "email", "phone", "profile_picture", "role", "admin", "has_password"}).
			AddRow(int32(2), "OAuth User", "oauth@example.com", pgtype.Text{String: "", Valid: false}, pgtype.Text{String: "", Valid: false}, "murid", false, false)

		mockPool.ExpectQuery("SELECT").WithArgs(int32(2)).WillReturnRows(rows)

		err := h.Get(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, false, resp["has_password"])
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})
}

func TestUpdateEmail(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockPool.Close()

	queries := db.New(mockPool)
	h := New(queries)

	e := echo.New()
	e.Validator = utils.NewValidator()

	t.Run("successful update email", func(t *testing.T) {
		reqBody := UpdateEmailRequest{
			Email: "newemail@example.com",
		}
		jsonBody, _ := json.Marshal(reqBody)

		req := httptest.NewRequest(http.MethodPatch, "/pengguna/email", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 1, false)

		// Check if email already exists (returns ErrNoRows)
		mockPool.ExpectQuery("SELECT").WithArgs("newemail@example.com").WillReturnError(pgx.ErrNoRows)

		rows := pgxmock.NewRows([]string{"id", "nama", "email", "phone", "profile_picture"}).
			AddRow(int32(1), "John Doe", "newemail@example.com", pgtype.Text{String: "", Valid: false}, pgtype.Text{String: "", Valid: false})

		mockPool.ExpectQuery("UPDATE").WithArgs(int32(1), "newemail@example.com").WillReturnRows(rows)

		err := h.UpdateEmail(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})
}

func TestUpdatePhone(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockPool.Close()

	queries := db.New(mockPool)
	h := New(queries)

	e := echo.New()
	e.Validator = utils.NewValidator()

	t.Run("successful update phone", func(t *testing.T) {
		reqBody := UpdatePhoneRequest{
			Phone: "+6281234567890",
		}
		jsonBody, _ := json.Marshal(reqBody)

		req := httptest.NewRequest(http.MethodPatch, "/pengguna/phone", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 1, false)

		rows := pgxmock.NewRows([]string{"id", "nama", "email", "phone", "profile_picture"}).
			AddRow(int32(1), "John Doe", "john@example.com", pgtype.Text{String: "+6281234567890", Valid: true}, pgtype.Text{String: "", Valid: false})

		mockPool.ExpectQuery("UPDATE").WithArgs(int32(1), pgtype.Text{String: "+6281234567890", Valid: true}).WillReturnRows(rows)

		err := h.UpdatePhone(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})
}

func TestUpdateProfilePicture(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockPool.Close()

	queries := db.New(mockPool)
	h := New(queries)

	e := echo.New()
	e.Validator = utils.NewValidator()

	t.Run("successful update profile picture", func(t *testing.T) {
		defer os.RemoveAll("uploads")

		img := image.NewRGBA(image.Rect(0, 0, 8, 8))
		img.Set(0, 0, color.RGBA{R: 255, A: 255})
		var pngBuf bytes.Buffer
		require.NoError(t, png.Encode(&pngBuf, img))

		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		part, err := w.CreateFormFile("profile_picture", "avatar.png")
		require.NoError(t, err)
		_, err = part.Write(pngBuf.Bytes())
		require.NoError(t, err)
		require.NoError(t, w.Close())

		req := httptest.NewRequest(http.MethodPatch, "/pengguna/profile-picture", &body)
		req.Header.Set(echo.HeaderContentType, w.FormDataContentType())
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 1, false)

		rows := pgxmock.NewRows([]string{"id", "nama", "email", "phone", "profile_picture"}).
			AddRow(int32(1), "John Doe", "john@example.com", pgtype.Text{String: "", Valid: false}, pgtype.Text{String: "uploads/pfp/avatar.png", Valid: true})

		mockPool.ExpectQuery("UPDATE").WithArgs(int32(1), pgxmock.AnyArg()).WillReturnRows(rows)

		err = h.UpdateProfilePicture(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("returns 400 on invalid profile picture file type", func(t *testing.T) {
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		part, err := w.CreateFormFile("profile_picture", "notes.txt")
		require.NoError(t, err)
		_, err = part.Write([]byte("not an image"))
		require.NoError(t, err)
		require.NoError(t, w.Close())

		req := httptest.NewRequest(http.MethodPatch, "/pengguna/profile-picture", &body)
		req.Header.Set(echo.HeaderContentType, w.FormDataContentType())
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 1, false)

		err = h.UpdateProfilePicture(c)
		require.Error(t, err)
		var httpErr *echo.HTTPError
		require.ErrorAs(t, err, &httpErr)
		assert.Equal(t, http.StatusBadRequest, httpErr.Code)
	})
}

type bcryptPassword string

func (password bcryptPassword) Match(value any) bool {
	hash, ok := value.(pgtype.Text)
	return ok && hash.Valid && bcrypt.CompareHashAndPassword([]byte(hash.String), []byte(password)) == nil
}

func TestResetPassword(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockPool.Close()

	queries := db.New(mockPool)
	h := New(queries)

	e := echo.New()
	e.Validator = utils.NewValidator()

	hashedPassword, _ := bcrypt.GenerateFromPassword([]byte("oldpassword123"), bcrypt.DefaultCost)

	t.Run("rejects sessions without a recent login", func(t *testing.T) {
		for _, issued := range []*jwt.NumericDate{nil, jwt.NewNumericDate(time.Now().Add(-11 * time.Minute))} {
			req := httptest.NewRequest(http.MethodPost, "/pengguna/reset-password", nil)
			c := e.NewContext(req, httptest.NewRecorder())
			c.Set("user", jwt.NewWithClaims(jwt.SigningMethodHS256, &utils.JWTCustomClaims{
				UserID:           1,
				RegisteredClaims: jwt.RegisteredClaims{IssuedAt: issued},
			}))
			var httpErr *echo.HTTPError
			require.ErrorAs(t, h.ResetPassword(c), &httpErr)
			assert.Equal(t, http.StatusForbidden, httpErr.Code)
		}
	})

	t.Run("successful reset password", func(t *testing.T) {
		reqBody := ResetPasswordRequest{
			NewPassword: "newpassword123",
		}
		jsonBody, _ := json.Marshal(reqBody)

		req := httptest.NewRequest(http.MethodPost, "/pengguna/reset-password", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 1, false)

		// GetPasswordPenggunaByID
		mockPool.ExpectQuery("SELECT").WithArgs(int32(1)).WillReturnRows(
			pgxmock.NewRows([]string{"password"}).AddRow(pgtype.Text{String: string(hashedPassword), Valid: true}),
		)
		// UpdatePasswordPengguna (Exec)
		mockPool.ExpectExec("UPDATE pengguna SET password = .*password_diubah = CURRENT_TIMESTAMP").WithArgs(int32(1), bcryptPassword(reqBody.NewPassword)).WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		err := h.ResetPassword(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("rejects reset password for OAuth account without password", func(t *testing.T) {
		for _, emptyPwd := range []pgtype.Text{
			{Valid: false},
			{String: "", Valid: true},
		} {
			reqBody := ResetPasswordRequest{
				NewPassword: "newpassword123",
			}
			jsonBody, _ := json.Marshal(reqBody)

			req := httptest.NewRequest(http.MethodPost, "/pengguna/reset-password", bytes.NewReader(jsonBody))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			rec := httptest.NewRecorder()
			c := e.NewContext(req, rec)
			setAuthContext(c, 2, false)

			mockPool.ExpectQuery("SELECT").WithArgs(int32(2)).WillReturnRows(
				pgxmock.NewRows([]string{"password"}).AddRow(emptyPwd),
			)

			err := h.ResetPassword(c)
			var httpErr *echo.HTTPError
			require.ErrorAs(t, err, &httpErr)
			assert.Equal(t, http.StatusBadRequest, httpErr.Code)
			assert.NoError(t, mockPool.ExpectationsWereMet())
		}
	})
}
