package files

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path-api/internal/utils"
	"path/filepath"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type uploadFile struct {
	name string
	data []byte
}

func makePNGBytes(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

func makeFileHeader(t *testing.T, field, filename string, data []byte) *multipart.FileHeader {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile(field, filename)
	require.NoError(t, err)
	_, err = part.Write(data)
	require.NoError(t, err)
	require.NoError(t, w.Close())

	req := httptest.NewRequest(http.MethodPost, "/", &body)
	req.Header.Set(echo.HeaderContentType, w.FormDataContentType())
	require.NoError(t, req.ParseMultipartForm(10<<20))
	return req.MultipartForm.File[field][0]
}

func newUploadContext(t *testing.T, e *echo.Echo, files ...uploadFile) (*echo.Context, *httptest.ResponseRecorder) {
	t.Helper()

	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for _, f := range files {
		part, err := w.CreateFormFile("files", f.name)
		require.NoError(t, err)
		_, err = part.Write(f.data)
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())

	req := httptest.NewRequest(http.MethodPost, "/files/postingan", &body)
	req.Header.Set(echo.HeaderContentType, w.FormDataContentType())
	rec := httptest.NewRecorder()

	return e.NewContext(req, rec), rec
}

func TestSaveProfilePicture(t *testing.T) {
	oldRoot := UploadRoot
	UploadRoot = t.TempDir()
	defer func() { UploadRoot = oldRoot }()

	t.Run("successful square png upload", func(t *testing.T) {
		fh := makeFileHeader(t, "profile_picture", "avatar.png", makePNGBytes(t, 10, 10))
		savedPath, err := SaveProfilePicture(1, fh)
		require.NoError(t, err)
		assert.Contains(t, savedPath, "/pfp/")
		assert.True(t, strings.HasSuffix(savedPath, ".png"))

		_, statErr := os.Stat(filepath.FromSlash(savedPath))
		assert.NoError(t, statErr)
	})

	t.Run("accepts non-square image with free aspect ratio", func(t *testing.T) {
		fh := makeFileHeader(t, "profile_picture", "rect.png", makePNGBytes(t, 10, 20))
		savedPath, err := SaveProfilePicture(1, fh)
		require.NoError(t, err)
		assert.Contains(t, savedPath, "/pfp/")
		assert.True(t, strings.HasSuffix(savedPath, ".png"))
	})

	t.Run("rejects file larger than 2MB", func(t *testing.T) {
		fh := makeFileHeader(t, "profile_picture", "big.png", bytes.Repeat([]byte{0x89}, MaxProfilePictureSize+1))
		_, err := SaveProfilePicture(1, fh)
		require.Error(t, err)
		var valErr *ProfilePictureValidationError
		require.ErrorAs(t, err, &valErr)
		assert.Contains(t, valErr.Message, "2 MB")
	})

	t.Run("rejects unsupported extension", func(t *testing.T) {
		fh := makeFileHeader(t, "profile_picture", "doc.txt", []byte("plain text"))
		_, err := SaveProfilePicture(1, fh)
		require.Error(t, err)
		var valErr *ProfilePictureValidationError
		require.ErrorAs(t, err, &valErr)
		assert.Contains(t, valErr.Message, "Format gambar tidak didukung")
	})
}

func TestUploadPostinganFiles(t *testing.T) {
	oldRoot := UploadRoot
	UploadRoot = t.TempDir()
	defer func() { UploadRoot = oldRoot }()

	e := echo.New()
	e.Validator = utils.NewValidator()
	h := New(nil)

	c, rec := newUploadContext(t, e,
		uploadFile{name: "tugas.pdf", data: []byte("%PDF-1.4\n1 0 obj\n")},
		uploadFile{name: "catatan.txt", data: []byte("hello world")},
	)

	err := h.UploadPostinganFiles(c)
	require.NoError(t, err)
	assert.Equal(t, http.StatusCreated, rec.Code)

	var resp UploadPostinganFilesResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	require.Len(t, resp.Files, 2)

	for _, f := range resp.Files {
		assert.Regexp(t, `^/uploads/\d{4}/\d{2}/\d{2}/[a-f0-9]{32}_.+\.[a-z0-9]+$`, f.Path)
		assert.Equal(t, f.Nama, DisplayName(filepath.Base(f.Path)))
		assert.Greater(t, f.Ukuran, int64(0))

		rel := strings.TrimPrefix(f.Path, "/uploads/")
		_, statErr := os.Stat(filepath.Join(UploadRoot, filepath.FromSlash(rel)))
		assert.NoError(t, statErr)
	}
}

func TestAttachmentDownloadName(t *testing.T) {
	oldRoot := UploadRoot
	UploadRoot = t.TempDir()
	defer func() { UploadRoot = oldRoot }()

	e := echo.New()
	e.Static("/uploads", UploadRoot, UploadDisposition)
	const name = "Materi Algoritma – Bab 1.pdf"
	first, err := SaveUploadedBytes(name, "pdf", []byte("first"))
	require.NoError(t, err)
	second, err := SaveUploadedBytes(name, "pdf", []byte("second"))
	require.NoError(t, err)
	assert.NotEqual(t, first.Path, second.Path)

	rec := httptest.NewRecorder()
	uri := url.URL{Path: first.Path}
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, uri.String(), nil))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "first", rec.Body.String())
	disposition, params, err := mime.ParseMediaType(rec.Header().Get("Content-Disposition"))
	require.NoError(t, err)
	assert.Equal(t, "inline", disposition)
	assert.Equal(t, name, params["filename"])
}

func TestUploadPostinganFilesTooMany(t *testing.T) {
	e := echo.New()
	e.Validator = utils.NewValidator()
	h := New(nil)

	files := make([]uploadFile, MaxPostinganFiles+1)
	for i := range files {
		files[i] = uploadFile{name: fmt.Sprintf("file%d.txt", i), data: []byte("hello")}
	}

	c, _ := newUploadContext(t, e, files...)

	err := h.UploadPostinganFiles(c)
	require.Error(t, err)

	var httpErr *echo.HTTPError
	require.ErrorAs(t, err, &httpErr)
	assert.Equal(t, http.StatusBadRequest, httpErr.Code)
}

func TestUploadPostinganFilesTooLarge(t *testing.T) {
	oldRoot := UploadRoot
	UploadRoot = t.TempDir()
	defer func() { UploadRoot = oldRoot }()

	e := echo.New()
	e.Validator = utils.NewValidator()
	h := New(nil)

	c, _ := newUploadContext(t, e, uploadFile{
		name: "big.txt",
		data: bytes.Repeat([]byte("a"), MaxPostinganFileSize+1),
	})

	err := h.UploadPostinganFiles(c)
	require.Error(t, err)

	var httpErr *echo.HTTPError
	require.ErrorAs(t, err, &httpErr)
	assert.Equal(t, http.StatusBadRequest, httpErr.Code)
}

func TestUploadPostinganFilesRejectsUnsupportedType(t *testing.T) {
	oldRoot := UploadRoot
	UploadRoot = t.TempDir()
	defer func() { UploadRoot = oldRoot }()

	e := echo.New()
	e.Validator = utils.NewValidator()
	h := New(nil)

	c, _ := newUploadContext(t, e, uploadFile{
		name: "evil.html",
		data: []byte("<!doctype html><html><body>hello</body></html>"),
	})

	err := h.UploadPostinganFiles(c)
	require.Error(t, err)

	var httpErr *echo.HTTPError
	require.ErrorAs(t, err, &httpErr)
	assert.Equal(t, http.StatusBadRequest, httpErr.Code)
}
