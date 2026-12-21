package admin

import (
	"bytes"
	"encoding/json"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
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
)

func setAuthContext(c *echo.Context, userID int32, admin bool) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, &utils.JWTCustomClaims{
		UserID: userID,
		Admin:  admin,
	})
	c.Set("user", token)
}

func TestSetArsipKelas(t *testing.T) {
	for _, tt := range []struct {
		name   string
		arsip  string
		admin  bool
		rows   int64
		status int
	}{
		{"archive", "true", true, 1, http.StatusNoContent},
		{"restore", "false", true, 1, http.StatusNoContent},
		{"invalid", "", true, 0, http.StatusBadRequest},
		{"not found", "true", true, 0, http.StatusNotFound},
		{"non-admin", "true", false, 0, http.StatusForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			pool, err := pgxmock.NewPool()
			require.NoError(t, err)
			defer pool.Close()
			c := echo.New().NewContext(httptest.NewRequest(http.MethodPatch, "/admin/kelas/PPLG10/arsip?arsip="+tt.arsip, nil), httptest.NewRecorder())
			c.SetPathValues(echo.PathValues{{Name: "kode_kelas", Value: "PPLG10"}})
			setAuthContext(c, 1, tt.admin)
			if tt.admin && tt.arsip != "" {
				pool.ExpectExec("UPDATE kelas SET diarsipkan").WithArgs("PPLG10", tt.arsip == "true").WillReturnResult(pgxmock.NewResult("UPDATE", tt.rows))
			}
			err = New(db.New(pool)).SetArsipKelas(c)
			if tt.status == http.StatusNoContent {
				require.NoError(t, err)
			} else {
				var httpErr *echo.HTTPError
				require.ErrorAs(t, err, &httpErr)
				assert.Equal(t, tt.status, httpErr.Code)
			}
			require.NoError(t, pool.ExpectationsWereMet())
		})
	}
}

func TestListAdmin(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockPool.Close()

	queries := db.New(mockPool)
	h := New(queries)

	e := echo.New()
	e.Validator = utils.NewValidator()

	t.Run("successful list admin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 1, true)

		rows := pgxmock.NewRows([]string{"id", "nama", "email", "phone", "profile_picture", "password", "id_role_pengguna", "role", "dibuat"}).
			AddRow(int32(1), "Admin", "admin@example.com", pgtype.Text{String: "", Valid: false}, pgtype.Text{String: "", Valid: false}, pgtype.Text{String: "hash", Valid: true}, int32(1), "admin", time.Now())

		mockPool.ExpectQuery("SELECT").WillReturnRows(rows)

		err := h.ListAdmin(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("forbidden for non-admin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 2, false)

		err := h.ListAdmin(c)
		assert.Error(t, err)
		httpErr, ok := err.(*echo.HTTPError)
		assert.True(t, ok)
		assert.Equal(t, http.StatusForbidden, httpErr.Code)
	})
}

func TestListGuru(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockPool.Close()

	queries := db.New(mockPool)
	h := New(queries)

	e := echo.New()
	e.Validator = utils.NewValidator()

	t.Run("successful list guru", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/guru", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 1, true)

		rows := pgxmock.NewRows([]string{"kelas_id", "nama_kelas", "pengguna_id", "nama_pengguna"}).
			AddRow(int32(1), "Matematika", int32(2), "Guru Budi")

		mockPool.ExpectQuery("SELECT").WillReturnRows(rows)

		err := h.ListGuru(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("unauthorized for non-admin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/guru", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 2, false)

		err := h.ListGuru(c)
		assert.Error(t, err)
		httpErr, ok := err.(*echo.HTTPError)
		require.True(t, ok)
		assert.Equal(t, http.StatusUnauthorized, httpErr.Code)
	})
}

func TestUpdateGuru(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockPool.Close()

	queries := db.New(mockPool)
	h := New(queries)

	e := echo.New()
	e.Validator = utils.NewValidator()

	t.Run("successful update guru by admin", func(t *testing.T) {
		reqBody := UpdateGuruRequest{
			KodeKelas: "ABC123",
			RoleGuru:  true,
		}
		jsonBody, _ := json.Marshal(reqBody)

		req := httptest.NewRequest(http.MethodPatch, "/ABC123/guru", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetPathValues(echo.PathValues{
			{Name: "kode_kelas", Value: "ABC123"},
		})
		setAuthContext(c, 1, true)

		mockPool.ExpectExec("UPDATE").WithArgs(int32(1), "ABC123", true).WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		err := h.UpdateGuru(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("successful update guru by existing guru", func(t *testing.T) {
		reqBody := UpdateGuruRequest{
			KodeKelas: "ABC123",
			RoleGuru:  true,
		}
		jsonBody, _ := json.Marshal(reqBody)

		req := httptest.NewRequest(http.MethodPatch, "/ABC123/guru", bytes.NewReader(jsonBody))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetPathValues(echo.PathValues{
			{Name: "kode_kelas", Value: "ABC123"},
		})
		setAuthContext(c, 2, false)

		mockPool.ExpectQuery("SELECT").WithArgs(int32(2)).WillReturnRows(
			pgxmock.NewRows([]string{"exists"}).AddRow(true),
		)
		mockPool.ExpectExec("UPDATE").WithArgs(int32(2), "ABC123", true).WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		err := h.UpdateGuru(c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})
}

func TestUploadKalenderAkademik(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockPool.Close()

	queries := db.New(mockPool)
	h := New(queries)

	e := echo.New()
	e.Validator = utils.NewValidator()

	newCSVRequest := func(t *testing.T, csvContent string) (*echo.Context, *httptest.ResponseRecorder) {
		t.Helper()
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		part, err := w.CreateFormFile("file_csv", "kalender.csv")
		require.NoError(t, err)
		_, err = part.Write([]byte(csvContent))
		require.NoError(t, err)
		require.NoError(t, w.Close())

		req := httptest.NewRequest(http.MethodPost, "/admin/kalender", &body)
		req.Header.Set(echo.HeaderContentType, w.FormDataContentType())
		rec := httptest.NewRecorder()
		return e.NewContext(req, rec), rec
	}

	t.Run("successful upload kalender akademik", func(t *testing.T) {
		csvData := "nama_kegiatan,tanggal_mulai,tanggal_selesai\nUTS Semester Ganjil,2026-10-01,2026-10-07\n"
		c, rec := newCSVRequest(t, csvData)
		setAuthContext(c, 1, true)

		tglMulai, _ := time.Parse("2006-01-02", "2026-10-01")
		tglSelesai, _ := time.Parse("2006-01-02", "2026-10-07")
		now := pgtype.Timestamp{Time: time.Now(), Valid: true}

		mockPool.ExpectExec("DELETE FROM kalender_akademik").
			WillReturnResult(pgxmock.NewResult("DELETE", 1))

		rows := pgxmock.NewRows([]string{"id", "nama_kegiatan", "keterangan", "tanggal_mulai", "tanggal_selesai", "dibuat"}).
			AddRow(int32(1), "UTS Semester Ganjil", "", pgtype.Date{Time: tglMulai, Valid: true}, pgtype.Date{Time: tglSelesai, Valid: true}, now)

		mockPool.ExpectQuery("INSERT INTO kalender_akademik").
			WithArgs("UTS Semester Ganjil", "", pgtype.Date{Time: tglMulai, Valid: true}, pgtype.Date{Time: tglSelesai, Valid: true}).
			WillReturnRows(rows)

		err := h.UploadKalenderAkademik(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusCreated, rec.Code)
		assert.Contains(t, rec.Body.String(), "Berhasil mengunggah 1 kegiatan kalender akademik")
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("forbidden for non-admin", func(t *testing.T) {
		csvData := "nama_kegiatan,tanggal_mulai,tanggal_selesai\nUTS,2026-10-01,2026-10-07\n"
		c, _ := newCSVRequest(t, csvData)
		setAuthContext(c, 2, false)

		err := h.UploadKalenderAkademik(c)
		require.Error(t, err)
		httpErr, ok := err.(*echo.HTTPError)
		require.True(t, ok)
		assert.Equal(t, http.StatusForbidden, httpErr.Code)
	})

	t.Run("empty csv without data rows", func(t *testing.T) {
		csvData := "nama_kegiatan,tanggal_mulai,tanggal_selesai\n"
		c, _ := newCSVRequest(t, csvData)
		setAuthContext(c, 1, true)

		err := h.UploadKalenderAkademik(c)
		require.Error(t, err)
		httpErr, ok := err.(*echo.HTTPError)
		require.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, httpErr.Code)
	})
}

func TestListKalenderAkademik(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockPool.Close()

	queries := db.New(mockPool)
	h := New(queries)

	e := echo.New()
	e.Validator = utils.NewValidator()

	t.Run("successful list kalender akademik", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/kalender", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 1, false)

		tglMulai, _ := time.Parse("2006-01-02", "2026-10-01")
		tglSelesai, _ := time.Parse("2006-01-02", "2026-10-07")
		now := pgtype.Timestamp{Time: time.Now(), Valid: true}

		rows := pgxmock.NewRows([]string{"id", "nama_kegiatan", "keterangan", "tanggal_mulai", "tanggal_selesai", "dibuat"}).
			AddRow(int32(1), "UTS Semester Ganjil", "Pelaksanaan ujian", pgtype.Date{Time: tglMulai, Valid: true}, pgtype.Date{Time: tglSelesai, Valid: true}, now)

		mockPool.ExpectQuery("SELECT").WillReturnRows(rows)

		err := h.ListKalenderAkademik(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("unauthorized without claims", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/kalender", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)

		err := h.ListKalenderAkademik(c)
		require.Error(t, err)
		httpErr, ok := err.(*echo.HTTPError)
		require.True(t, ok)
		assert.Equal(t, http.StatusUnauthorized, httpErr.Code)
	})

	t.Run("database error", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/kalender", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 1, false)

		mockPool.ExpectQuery("SELECT").WillReturnError(errors.New("db error"))

		err := h.ListKalenderAkademik(c)
		require.Error(t, err)
		httpErr, ok := err.(*echo.HTTPError)
		require.True(t, ok)
		assert.Equal(t, http.StatusInternalServerError, httpErr.Code)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})
}

func TestListPenggunaAdmin(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockPool.Close()

	queries := db.New(mockPool)
	h := New(queries)

	e := echo.New()
	e.Validator = utils.NewValidator()

	t.Run("successful list all guru and murid for admin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/pengguna", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 1, true)

		guruRows := pgxmock.NewRows([]string{"id", "nama", "email", "phone", "profile_picture", "kelas", "password_diubah"}).
			AddRow(int32(2), "Eko Kusnandar", "eko@example.com", "08123", "", []string{"Pemrograman Web"}, "2026-01-01T00:00:00Z")
		muridRows := pgxmock.NewRows([]string{"id", "nama", "email", "phone", "profile_picture", "kelas", "password_diubah"}).
			AddRow(int32(3), "Aji Sasongko", "aji@example.com", "", "", []string{"X PPLG 1"}, "")

		mockPool.ExpectQuery("FROM pengguna p").WillReturnRows(guruRows)
		mockPool.ExpectQuery("FROM pengguna p").WillReturnRows(muridRows)

		err := h.ListPengguna(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp ListGuruMuridResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		require.Len(t, resp.Guru, 1)
		assert.Equal(t, "Eko Kusnandar", resp.Guru[0].Nama)
		assert.Equal(t, "guru", resp.Guru[0].Role)
		require.Len(t, resp.Murid, 1)
		assert.Equal(t, "Aji Sasongko", resp.Murid[0].Nama)
		assert.Equal(t, "murid", resp.Murid[0].Role)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("forbidden for non-admin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/pengguna", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 2, false)

		err := h.ListPengguna(c)
		require.Error(t, err)
		httpErr, ok := err.(*echo.HTTPError)
		require.True(t, ok)
		assert.Equal(t, http.StatusForbidden, httpErr.Code)
	})
}

func TestListKelasAdmin(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockPool.Close()

	queries := db.New(mockPool)
	h := New(queries)

	e := echo.New()
	e.Validator = utils.NewValidator()

	t.Run("filters all classes by tahun_ajaran, tingkat, and nama", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/kelas?tahun_ajaran=2026/2027&tingkat=10&nama=PPLG", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 1, true)

		now := pgtype.Timestamp{Time: time.Now(), Valid: true}
		rows := pgxmock.NewRows([]string{"id", "nama", "deskripsi", "tingkat", "tahun_ajaran", "kode_kelas", "dibuat", "pengampu", "nama_pengampu"}).
			AddRow(int32(10), "X PPLG 1", "Kelas pemrograman", int16(10), "2026/2027", "PPLG10", now, pgtype.Int4{Int32: 2, Valid: true}, "Eko Kusnandar")

		mockPool.ExpectQuery("FROM kelas k").
			WithArgs(
				pgtype.Text{String: "2026/2027", Valid: true},
				pgtype.Int2{Int16: 10, Valid: true},
				pgtype.Text{String: "PPLG", Valid: true},
				false,
			).
			WillReturnRows(rows)

		err := h.ListKelas(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)

		var resp []AdminKelasResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		require.Len(t, resp, 1)
		assert.Equal(t, "X PPLG 1", resp[0].Nama)
		assert.Equal(t, "Eko Kusnandar", resp[0].NamaPengampu)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("rejects invalid tingkat filter", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/kelas?tingkat=abc", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 1, true)

		err := h.ListKelas(c)
		require.Error(t, err)
		httpErr, ok := err.(*echo.HTTPError)
		require.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, httpErr.Code)
	})

	t.Run("forbidden for non-admin", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/kelas", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 2, false)

		err := h.ListKelas(c)
		require.Error(t, err)
		httpErr, ok := err.(*echo.HTTPError)
		require.True(t, ok)
		assert.Equal(t, http.StatusForbidden, httpErr.Code)
	})
}

func TestCreateAgendaKalender(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockPool.Close()

	queries := db.New(mockPool)
	h := New(queries)

	e := echo.New()
	e.Validator = utils.NewValidator()

	t.Run("successful create agenda with keterangan", func(t *testing.T) {
		body := `{"nama_kegiatan":"Rapat Orang Tua","keterangan":"Pertemuan semester ganjil","tanggal_mulai":"2026-11-20","tanggal_selesai":"2026-11-21"}`
		req := httptest.NewRequest(http.MethodPost, "/admin/kalender/agenda", bytes.NewBufferString(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 1, true)

		tglMulai, _ := time.Parse("2006-01-02", "2026-11-20")
		tglSelesai, _ := time.Parse("2006-01-02", "2026-11-21")
		now := pgtype.Timestamp{Time: time.Now(), Valid: true}

		rows := pgxmock.NewRows([]string{"id", "nama_kegiatan", "keterangan", "tanggal_mulai", "tanggal_selesai", "dibuat"}).
			AddRow(int32(5), "Rapat Orang Tua", "Pertemuan semester ganjil", pgtype.Date{Time: tglMulai, Valid: true}, pgtype.Date{Time: tglSelesai, Valid: true}, now)

		mockPool.ExpectQuery("INSERT INTO kalender_akademik").
			WithArgs("Rapat Orang Tua", "Pertemuan semester ganjil", pgtype.Date{Time: tglMulai, Valid: true}, pgtype.Date{Time: tglSelesai, Valid: true}).
			WillReturnRows(rows)

		err := h.CreateAgendaKalender(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusCreated, rec.Code)
		assert.Contains(t, rec.Body.String(), "Rapat Orang Tua")
		assert.Contains(t, rec.Body.String(), "Pertemuan semester ganjil")
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("rejects tanggal_selesai before tanggal_mulai", func(t *testing.T) {
		body := `{"nama_kegiatan":"Acara","keterangan":"Info","tanggal_mulai":"2026-11-20","tanggal_selesai":"2026-11-18"}`
		req := httptest.NewRequest(http.MethodPost, "/admin/kalender/agenda", bytes.NewBufferString(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 1, true)

		err := h.CreateAgendaKalender(c)
		require.Error(t, err)
		httpErr, ok := err.(*echo.HTTPError)
		require.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, httpErr.Code)
	})

	t.Run("forbidden for non-admin", func(t *testing.T) {
		body := `{"nama_kegiatan":"Acara","keterangan":"Info","tanggal_mulai":"2026-11-20"}`
		req := httptest.NewRequest(http.MethodPost, "/admin/kalender/agenda", bytes.NewBufferString(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 2, false)

		err := h.CreateAgendaKalender(c)
		require.Error(t, err)
		httpErr, ok := err.(*echo.HTTPError)
		require.True(t, ok)
		assert.Equal(t, http.StatusForbidden, httpErr.Code)
	})
}

func TestUpdateRolePenggunaAdmin(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockPool.Close()

	h := New(db.New(mockPool))
	e := echo.New()
	e.Validator = utils.NewValidator()

	t.Run("updates user role between murid and guru", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPatch, "/admin/pengguna/5/role", bytes.NewBufferString(`{"role":"guru"}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetPathValues(echo.PathValues{{Name: "pengguna_id", Value: "5"}})
		setAuthContext(c, 1, true)

		mockPool.ExpectQuery("SELECT p.id, rp.nama").
			WithArgs(int32(5)).
			WillReturnRows(pgxmock.NewRows([]string{"id", "role"}).AddRow(int32(5), "murid"))
		mockPool.ExpectExec("UPDATE pengguna").
			WithArgs(int32(5), "guru").
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		err := h.UpdateRolePengguna(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("rejects changing admin account role or invalid role name", func(t *testing.T) {
		reqInvalid := httptest.NewRequest(http.MethodPatch, "/admin/pengguna/5/role", bytes.NewBufferString(`{"role":"admin"}`))
		reqInvalid.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		recInvalid := httptest.NewRecorder()
		cInvalid := e.NewContext(reqInvalid, recInvalid)
		cInvalid.SetPathValues(echo.PathValues{{Name: "pengguna_id", Value: "5"}})
		setAuthContext(cInvalid, 1, true)

		err := h.UpdateRolePengguna(cInvalid)
		require.Error(t, err)
		assert.Equal(t, http.StatusBadRequest, err.(*echo.HTTPError).Code)

		reqAdminTarget := httptest.NewRequest(http.MethodPatch, "/admin/pengguna/1/role", bytes.NewBufferString(`{"role":"guru"}`))
		reqAdminTarget.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		recAdminTarget := httptest.NewRecorder()
		cAdminTarget := e.NewContext(reqAdminTarget, recAdminTarget)
		cAdminTarget.SetPathValues(echo.PathValues{{Name: "pengguna_id", Value: "1"}})
		setAuthContext(cAdminTarget, 1, true)

		mockPool.ExpectQuery("SELECT p.id, rp.nama").
			WithArgs(int32(1)).
			WillReturnRows(pgxmock.NewRows([]string{"id", "role"}).AddRow(int32(1), "admin"))

		err = h.UpdateRolePengguna(cAdminTarget)
		require.Error(t, err)
		assert.Equal(t, http.StatusBadRequest, err.(*echo.HTTPError).Code)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})
}

func TestCreateAndUploadKelasCSVAdmin(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockPool.Close()

	h := New(db.New(mockPool))
	e := echo.New()
	e.Validator = utils.NewValidator()

	t.Run("admin creates single class manually with pengampu default null", func(t *testing.T) {
		body := `{"nama":"X PPLG 1","deskripsi":"Pemrograman","tingkat":10,"tahun_ajaran":"2026/2027"}`
		req := httptest.NewRequest(http.MethodPost, "/admin/kelas", bytes.NewBufferString(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 1, true)

		mockPool.ExpectExec("INSERT").
			WithArgs("X PPLG 1", "Pemrograman", int16(10), "2026/2027", pgtype.Int4{Valid: false}, pgxmock.AnyArg()).
			WillReturnResult(pgxmock.NewResult("INSERT", 1))

		err := h.CreateKelas(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusCreated, rec.Code)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("admin creates batch classes via CSV with pengampu null", func(t *testing.T) {
		csvData := "nama,tingkat,tahun_ajaran,deskripsi\nX PPLG 1,10,2026/2027,Pemrograman\nXI RPL 1,XI,2026/2027,Basis Data\n"
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		part, err := w.CreateFormFile("file_csv", "kelas.csv")
		require.NoError(t, err)
		_, err = part.Write([]byte(csvData))
		require.NoError(t, err)
		require.NoError(t, w.Close())

		req := httptest.NewRequest(http.MethodPost, "/admin/kelas/csv", &body)
		req.Header.Set(echo.HeaderContentType, w.FormDataContentType())
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 1, true)

		mockPool.ExpectExec("INSERT").
			WithArgs("X PPLG 1", "Pemrograman", int16(10), "2026/2027", pgtype.Int4{Valid: false}, pgxmock.AnyArg()).
			WillReturnResult(pgxmock.NewResult("INSERT", 1))
		mockPool.ExpectExec("INSERT").
			WithArgs("XI RPL 1", "Basis Data", int16(11), "2026/2027", pgtype.Int4{Valid: false}, pgxmock.AnyArg()).
			WillReturnResult(pgxmock.NewResult("INSERT", 1))

		err = h.UploadKelasCSV(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusCreated, rec.Code)
		assert.Contains(t, rec.Body.String(), "Berhasil membuat 2 kelas dari CSV")
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("admin creates batch classes via semicolon CSV template with pengampu null", func(t *testing.T) {
		csvData := "\xEF\xBB\xBFkelas;tahun ajaran;mata pelajaran;guru\nX;2026/2027;Fiber Optic;Yahya\nXI;2026/2027;Bahasa Indonesia;\n"
		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		part, err := w.CreateFormFile("file_csv", "kelas.csv")
		require.NoError(t, err)
		_, err = part.Write([]byte(csvData))
		require.NoError(t, err)
		require.NoError(t, w.Close())

		req := httptest.NewRequest(http.MethodPost, "/admin/kelas/csv", &body)
		req.Header.Set(echo.HeaderContentType, w.FormDataContentType())
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 1, true)

		mockPool.ExpectExec("INSERT").
			WithArgs("Fiber Optic", "", int16(10), "2026/2027", pgtype.Int4{Valid: false}, pgxmock.AnyArg()).
			WillReturnResult(pgxmock.NewResult("INSERT", 1))
		mockPool.ExpectExec("INSERT").
			WithArgs("Bahasa Indonesia", "", int16(11), "2026/2027", pgtype.Int4{Valid: false}, pgxmock.AnyArg()).
			WillReturnResult(pgxmock.NewResult("INSERT", 1))

		err = h.UploadKelasCSV(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusCreated, rec.Code)
		assert.Contains(t, rec.Body.String(), "Berhasil membuat 2 kelas dari CSV")
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("forbidden when non-admin creates manual or CSV kelas", func(t *testing.T) {
		reqManual := httptest.NewRequest(http.MethodPost, "/admin/kelas", bytes.NewBufferString(`{"nama":"X","tingkat":10,"tahun_ajaran":"2026/2027"}`))
		reqManual.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		recManual := httptest.NewRecorder()
		cManual := e.NewContext(reqManual, recManual)
		cManual.Set("user", jwt.NewWithClaims(jwt.SigningMethodHS256, &utils.JWTCustomClaims{UserID: 2, Role: "guru"}))

		err := h.CreateKelas(cManual)
		require.Error(t, err)
		assert.Equal(t, http.StatusForbidden, err.(*echo.HTTPError).Code)

		var body bytes.Buffer
		w := multipart.NewWriter(&body)
		part, err := w.CreateFormFile("file_csv", "kelas.csv")
		require.NoError(t, err)
		_, err = part.Write([]byte("nama,tingkat,tahun_ajaran\nX,10,2026/2027\n"))
		require.NoError(t, err)
		require.NoError(t, w.Close())

		reqCsv := httptest.NewRequest(http.MethodPost, "/admin/kelas/csv", &body)
		reqCsv.Header.Set(echo.HeaderContentType, w.FormDataContentType())
		recCsv := httptest.NewRecorder()
		cCsv := e.NewContext(reqCsv, recCsv)
		cCsv.Set("user", jwt.NewWithClaims(jwt.SigningMethodHS256, &utils.JWTCustomClaims{UserID: 3, Role: "murid"}))

		err = h.UploadKelasCSV(cCsv)
		require.Error(t, err)
		assert.Equal(t, http.StatusForbidden, err.(*echo.HTTPError).Code)
	})
}

func TestUpdatePengampuKelasAdmin(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockPool.Close()

	h := New(db.New(mockPool))
	e := echo.New()
	e.Validator = utils.NewValidator()

	t.Run("assigns user with guru role as class pengampu", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPatch, "/admin/kelas/PPLG10/pengampu", bytes.NewBufferString(`{"pengampu_id":2}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetPathValues(echo.PathValues{{Name: "kode_kelas", Value: "PPLG10"}})
		setAuthContext(c, 1, true)

		mockPool.ExpectQuery("SELECT id FROM kelas").
			WithArgs("PPLG10").
			WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int32(10)))
		mockPool.ExpectQuery("SELECT p.id, rp.nama").
			WithArgs(int32(2)).
			WillReturnRows(pgxmock.NewRows([]string{"id", "role"}).AddRow(int32(2), "guru"))

		now := pgtype.Timestamp{Time: time.Now(), Valid: true}
		mockPool.ExpectQuery("UPDATE kelas").
			WithArgs("PPLG10", pgtype.Int4{Int32: 2, Valid: true}).
			WillReturnRows(pgxmock.NewRows([]string{"id", "nama", "tingkat", "deskripsi", "tahun_ajaran", "kode_kelas", "dibuat", "pengampu", "diarsipkan"}).
				AddRow(int32(10), "X PPLG 1", int16(10), "Desc", "2026/2027", "PPLG10", now, pgtype.Int4{Int32: 2, Valid: true}, false))

		err := h.UpdatePengampuKelas(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("rejects assigning murid as main pengampu", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPatch, "/admin/kelas/PPLG10/pengampu", bytes.NewBufferString(`{"pengampu_id":5}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetPathValues(echo.PathValues{{Name: "kode_kelas", Value: "PPLG10"}})
		setAuthContext(c, 1, true)

		mockPool.ExpectQuery("SELECT id FROM kelas").
			WithArgs("PPLG10").
			WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int32(10)))
		mockPool.ExpectQuery("SELECT p.id, rp.nama").
			WithArgs(int32(5)).
			WillReturnRows(pgxmock.NewRows([]string{"id", "role"}).AddRow(int32(5), "murid"))

		err := h.UpdatePengampuKelas(c)
		require.Error(t, err)
		httpErr, ok := err.(*echo.HTTPError)
		require.True(t, ok)
		assert.Equal(t, http.StatusBadRequest, httpErr.Code)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("clears pengampu back to null", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPatch, "/admin/kelas/PPLG10/pengampu", bytes.NewBufferString(`{"pengampu_id":null}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetPathValues(echo.PathValues{{Name: "kode_kelas", Value: "PPLG10"}})
		setAuthContext(c, 1, true)

		mockPool.ExpectQuery("SELECT id FROM kelas").
			WithArgs("PPLG10").
			WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int32(10)))

		now := pgtype.Timestamp{Time: time.Now(), Valid: true}
		mockPool.ExpectQuery("UPDATE kelas").
			WithArgs("PPLG10", pgtype.Int4{Valid: false}).
			WillReturnRows(pgxmock.NewRows([]string{"id", "nama", "tingkat", "deskripsi", "tahun_ajaran", "kode_kelas", "dibuat", "pengampu", "diarsipkan"}).
				AddRow(int32(10), "X PPLG 1", int16(10), "Desc", "2026/2027", "PPLG10", now, pgtype.Int4{Valid: false}, false))

		err := h.UpdatePengampuKelas(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})
}

func TestAdminDibuatUsesGMT7(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockPool.Close()

	h := New(db.New(mockPool))
	e := echo.New()
	e.Validator = utils.NewValidator()

	utcTime := time.Date(2026, 11, 18, 2, 16, 0, 0, time.UTC)
	expectedWIB := `"dibuat":"2026-11-18T09:16:00+07:00"`

	req := httptest.NewRequest(http.MethodGet, "/kalender", nil)
	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	setAuthContext(c, 1, true)

	tgl := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	mockPool.ExpectQuery("SELECT").WillReturnRows(
		pgxmock.NewRows([]string{"id", "nama_kegiatan", "keterangan", "tanggal_mulai", "tanggal_selesai", "dibuat"}).
			AddRow(int32(1), "UTS", "Ujian", pgtype.Date{Time: tgl, Valid: true}, pgtype.Date{Time: tgl, Valid: true}, pgtype.Timestamp{Time: utcTime, Valid: true}),
	)

	require.NoError(t, h.ListKalenderAkademik(c))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), expectedWIB)
	assert.NoError(t, mockPool.ExpectationsWereMet())
}

func TestCreatePenggunaAdmin(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockPool.Close()

	h := New(db.New(mockPool))
	e := echo.New()
	e.Validator = utils.NewValidator()

	t.Run("admin creates new user with role guru or murid", func(t *testing.T) {
		body := `{"nama":"Budi Santoso","email":"budi@example.com","password":"password123","role":"guru"}`
		req := httptest.NewRequest(http.MethodPost, "/admin/pengguna", bytes.NewBufferString(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 1, true)

		mockPool.ExpectQuery("SELECT p.id, p.password").
			WithArgs("budi@example.com").
			WillReturnError(pgx.ErrNoRows)
		mockPool.ExpectQuery("INSERT INTO pengguna").
			WithArgs("Budi Santoso", "budi@example.com", pgxmock.AnyArg(), "guru").
			WillReturnRows(pgxmock.NewRows([]string{"id"}).AddRow(int32(15)))

		err := h.CreatePengguna(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusCreated, rec.Code)

		var resp AdminPenggunaItem
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, int32(15), resp.ID)
		assert.Equal(t, "Budi Santoso", resp.Nama)
		assert.Equal(t, "budi@example.com", resp.Email)
		assert.Equal(t, "guru", resp.Role)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("rejects duplicate email or invalid role", func(t *testing.T) {
		reqInvalidRole := httptest.NewRequest(http.MethodPost, "/admin/pengguna", bytes.NewBufferString(`{"nama":"Budi","email":"budi@example.com","password":"password123","role":"admin"}`))
		reqInvalidRole.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		recInvalidRole := httptest.NewRecorder()
		cInvalidRole := e.NewContext(reqInvalidRole, recInvalidRole)
		setAuthContext(cInvalidRole, 1, true)

		err := h.CreatePengguna(cInvalidRole)
		require.Error(t, err)
		assert.Equal(t, http.StatusBadRequest, err.(*echo.HTTPError).Code)

		reqDup := httptest.NewRequest(http.MethodPost, "/admin/pengguna", bytes.NewBufferString(`{"nama":"Budi","email":"budi@example.com","password":"password123","role":"murid"}`))
		reqDup.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		recDup := httptest.NewRecorder()
		cDup := e.NewContext(reqDup, recDup)
		setAuthContext(cDup, 1, true)

		mockPool.ExpectQuery("SELECT p.id, p.password").
			WithArgs("budi@example.com").
			WillReturnRows(pgxmock.NewRows([]string{"id", "password", "role", "aktif"}).AddRow(int32(5), pgtype.Text{String: "hash", Valid: true}, "murid", true))

		err = h.CreatePengguna(cDup)
		require.Error(t, err)
		assert.Equal(t, http.StatusConflict, err.(*echo.HTTPError).Code)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})
}

func TestDeletePenggunaAdmin(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockPool.Close()

	h := New(db.New(mockPool))
	e := echo.New()
	e.Validator = utils.NewValidator()

	t.Run("admin soft-deletes non-admin user by setting aktif=false", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, "/admin/pengguna/5", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetPathValues(echo.PathValues{{Name: "pengguna_id", Value: "5"}})
		setAuthContext(c, 1, true)

		mockPool.ExpectQuery("SELECT p.id, rp.nama").
			WithArgs(int32(5)).
			WillReturnRows(pgxmock.NewRows([]string{"id", "role"}).AddRow(int32(5), "murid"))
		mockPool.ExpectExec("UPDATE pengguna").
			WithArgs(int32(5)).
			WillReturnResult(pgxmock.NewResult("UPDATE", 1))

		err := h.DeletePengguna(c)
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), "Berhasil menghapus pengguna")
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("rejects deleting admin account, self, invalid id, inactive/missing user, or non-admin caller", func(t *testing.T) {
		// Non-admin caller
		reqForbidden := httptest.NewRequest(http.MethodDelete, "/admin/pengguna/5", nil)
		recForbidden := httptest.NewRecorder()
		cForbidden := e.NewContext(reqForbidden, recForbidden)
		cForbidden.SetPathValues(echo.PathValues{{Name: "pengguna_id", Value: "5"}})
		setAuthContext(cForbidden, 2, false)

		err := h.DeletePengguna(cForbidden)
		require.Error(t, err)
		assert.Equal(t, http.StatusForbidden, err.(*echo.HTTPError).Code)

		// Invalid ID
		reqBadID := httptest.NewRequest(http.MethodDelete, "/admin/pengguna/abc", nil)
		recBadID := httptest.NewRecorder()
		cBadID := e.NewContext(reqBadID, recBadID)
		cBadID.SetPathValues(echo.PathValues{{Name: "pengguna_id", Value: "abc"}})
		setAuthContext(cBadID, 1, true)

		err = h.DeletePengguna(cBadID)
		require.Error(t, err)
		assert.Equal(t, http.StatusBadRequest, err.(*echo.HTTPError).Code)

		// Deleting self
		reqSelf := httptest.NewRequest(http.MethodDelete, "/admin/pengguna/1", nil)
		recSelf := httptest.NewRecorder()
		cSelf := e.NewContext(reqSelf, recSelf)
		cSelf.SetPathValues(echo.PathValues{{Name: "pengguna_id", Value: "1"}})
		setAuthContext(cSelf, 1, true)

		err = h.DeletePengguna(cSelf)
		require.Error(t, err)
		assert.Equal(t, http.StatusBadRequest, err.(*echo.HTTPError).Code)

		// Deleting another admin
		reqOtherAdmin := httptest.NewRequest(http.MethodDelete, "/admin/pengguna/9", nil)
		recOtherAdmin := httptest.NewRecorder()
		cOtherAdmin := e.NewContext(reqOtherAdmin, recOtherAdmin)
		cOtherAdmin.SetPathValues(echo.PathValues{{Name: "pengguna_id", Value: "9"}})
		setAuthContext(cOtherAdmin, 1, true)

		mockPool.ExpectQuery("SELECT p.id, rp.nama").
			WithArgs(int32(9)).
			WillReturnRows(pgxmock.NewRows([]string{"id", "role"}).AddRow(int32(9), "admin"))

		err = h.DeletePengguna(cOtherAdmin)
		require.Error(t, err)
		assert.Equal(t, http.StatusBadRequest, err.(*echo.HTTPError).Code)

		// Non-existent or already inactive user
		reqMissing := httptest.NewRequest(http.MethodDelete, "/admin/pengguna/999", nil)
		recMissing := httptest.NewRecorder()
		cMissing := e.NewContext(reqMissing, recMissing)
		cMissing.SetPathValues(echo.PathValues{{Name: "pengguna_id", Value: "999"}})
		setAuthContext(cMissing, 1, true)

		mockPool.ExpectQuery("SELECT p.id, rp.nama").
			WithArgs(int32(999)).
			WillReturnError(pgx.ErrNoRows)

		err = h.DeletePengguna(cMissing)
		require.Error(t, err)
		assert.Equal(t, http.StatusNotFound, err.(*echo.HTTPError).Code)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})
}

func TestNewAdminEndpoints(t *testing.T) {
	mockPool, err := pgxmock.NewPool()
	require.NoError(t, err)
	defer mockPool.Close()

	h := New(db.New(mockPool))
	e := echo.New()
	e.Validator = utils.NewValidator()

	t.Run("download kelas and kalender csv templates", func(t *testing.T) {
		req1 := httptest.NewRequest(http.MethodGet, "/admin/kelas/csv/template", nil)
		rec1 := httptest.NewRecorder()
		c1 := e.NewContext(req1, rec1)
		setAuthContext(c1, 1, true)
		require.NoError(t, h.DownloadKelasCSVTemplate(c1))
		assert.Equal(t, http.StatusOK, rec1.Code)
		assert.Contains(t, rec1.Body.String(), "nama,tingkat,tahun_ajaran,deskripsi")

		req2 := httptest.NewRequest(http.MethodGet, "/admin/kalender/template", nil)
		rec2 := httptest.NewRecorder()
		c2 := e.NewContext(req2, rec2)
		setAuthContext(c2, 1, true)
		require.NoError(t, h.DownloadKalenderCSVTemplate(c2))
		assert.Equal(t, http.StatusOK, rec2.Code)
		assert.Contains(t, rec2.Body.String(), "nama_kegiatan,tanggal_mulai,tanggal_selesai,keterangan")
	})

	t.Run("update and delete kalender agenda", func(t *testing.T) {
		tglMulai, _ := time.Parse("2006-01-02", "2026-11-20")
		tglSelesai, _ := time.Parse("2006-01-02", "2026-11-22")
		now := pgtype.Timestamp{Time: time.Now(), Valid: true}

		req := httptest.NewRequest(http.MethodPatch, "/admin/kalender/agenda/5", bytes.NewBufferString(`{"nama_kegiatan":"Rapat Updated","keterangan":"Baru","tanggal_mulai":"2026-11-20","tanggal_selesai":"2026-11-22"}`))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		c.SetPathValues(echo.PathValues{{Name: "agendaID", Value: "5"}})
		setAuthContext(c, 1, true)

		mockPool.ExpectQuery("UPDATE kalender_akademik").
			WithArgs(int32(5), "Rapat Updated", "Baru", pgtype.Date{Time: tglMulai, Valid: true}, pgtype.Date{Time: tglSelesai, Valid: true}).
			WillReturnRows(pgxmock.NewRows([]string{"id", "nama_kegiatan", "keterangan", "tanggal_mulai", "tanggal_selesai", "dibuat"}).
				AddRow(int32(5), "Rapat Updated", "Baru", pgtype.Date{Time: tglMulai, Valid: true}, pgtype.Date{Time: tglSelesai, Valid: true}, now))

		require.NoError(t, h.UpdateAgendaKalender(c))
		assert.Equal(t, http.StatusOK, rec.Code)

		reqDel := httptest.NewRequest(http.MethodDelete, "/admin/kalender/agenda/5", nil)
		recDel := httptest.NewRecorder()
		cDel := e.NewContext(reqDel, recDel)
		cDel.SetPathValues(echo.PathValues{{Name: "agendaID", Value: "5"}})
		setAuthContext(cDel, 1, true)

		mockPool.ExpectExec("DELETE FROM kalender_akademik").WithArgs(int32(5)).WillReturnResult(pgxmock.NewResult("DELETE", 1))
		require.NoError(t, h.DeleteAgendaKalender(cDel))
		assert.Equal(t, http.StatusOK, recDel.Code)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("list and update bantuan konten", func(t *testing.T) {
		now := pgtype.Timestamp{Time: time.Now(), Valid: true}
		req := httptest.NewRequest(http.MethodGet, "/bantuan", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 2, false)

		mockPool.ExpectQuery("FROM bantuan_konten").WillReturnRows(
			pgxmock.NewRows([]string{"kunci", "judul", "isi", "diperbarui"}).
				AddRow("panduan_ai", "Panduan AI", "Isi panduan", now).
				AddRow("etika_ai", "Etika Penggunaan AI", "Isi etika", now),
		)
		require.NoError(t, h.ListBantuan(c))
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Contains(t, rec.Body.String(), `"editable":true`)
		assert.Contains(t, rec.Body.String(), `"editable":false`)

		// Reject editing etika_ai
		reqBad := httptest.NewRequest(http.MethodPatch, "/admin/bantuan/etika_ai", bytes.NewBufferString(`{"isi":"Baru"}`))
		reqBad.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		recBad := httptest.NewRecorder()
		cBad := e.NewContext(reqBad, recBad)
		cBad.SetPathValues(echo.PathValues{{Name: "kunci", Value: "etika_ai"}})
		setAuthContext(cBad, 1, true)
		err := h.UpdateBantuan(cBad)
		require.Error(t, err)
		assert.Equal(t, http.StatusBadRequest, err.(*echo.HTTPError).Code)

		// Update panduan_ai
		reqOk := httptest.NewRequest(http.MethodPatch, "/admin/bantuan/panduan_ai", bytes.NewBufferString(`{"isi":"Panduan terbaru"}`))
		reqOk.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		recOk := httptest.NewRecorder()
		cOk := e.NewContext(reqOk, recOk)
		cOk.SetPathValues(echo.PathValues{{Name: "kunci", Value: "panduan_ai"}})
		setAuthContext(cOk, 1, true)
		mockPool.ExpectQuery("UPDATE bantuan_konten").WithArgs("panduan_ai", "Panduan terbaru").WillReturnRows(
			pgxmock.NewRows([]string{"kunci", "judul", "isi", "diperbarui"}).AddRow("panduan_ai", "Panduan AI", "Panduan terbaru", now),
		)
		require.NoError(t, h.UpdateBantuan(cOk))
		assert.Equal(t, http.StatusOK, recOk.Code)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})

	t.Run("list ai usage summary", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/admin/ai/usage?bulan=11&tahun=2026", nil)
		rec := httptest.NewRecorder()
		c := e.NewContext(req, rec)
		setAuthContext(c, 1, true)

		mockPool.ExpectQuery("FROM ai_usage_log al").WithArgs(pgxmock.AnyArg(), pgxmock.AnyArg()).WillReturnRows(
			pgxmock.NewRows([]string{"pengguna_id", "role", "jumlah"}).
				AddRow(int32(2), "guru", int32(5)).
				AddRow(int32(3), "murid", int32(8)),
		)

		require.NoError(t, h.ListAiUsage(c))
		assert.Equal(t, http.StatusOK, rec.Code)
		var resp AiUsageSummaryResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, int32(5), resp.TotalGuru)
		assert.Equal(t, int32(8), resp.TotalSiswa)
		assert.Equal(t, int32(13), resp.TotalSemua)
		require.Len(t, resp.Users, 2)
		assert.NoError(t, mockPool.ExpectationsWereMet())
	})
}
