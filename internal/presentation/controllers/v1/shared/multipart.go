package shared

import (
	"errors"
	"io"
	"mime/multipart"
	"net/http"

	"github.com/gin-gonic/gin"

	domainerrors "zedlancer/backend/internal/domain/errors"
	"zedlancer/backend/internal/domain/exceptions"
	"zedlancer/backend/internal/domain/ports"
	"zedlancer/backend/internal/presentation/controllers"
)

func ReceiveMultipart(ctx *gin.Context, maxBytes int64) bool {
	err := controllers.ReceiveMultipart(ctx, maxBytes)
	if err == nil {
		return true
	}
	status := http.StatusBadRequest
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		status = http.StatusRequestEntityTooLarge
	}
	controllers.RespondErrorMessage(ctx, status, "errors.invalidMultipart")
	return false
}

type MultipartFiles struct{ closers []io.Closer }

func (f *MultipartFiles) Close() {
	for _, file := range f.closers {
		file.Close()
	}
}

func (f *MultipartFiles) Open(ctx *gin.Context, name string, required bool) (*ports.UploadFile, error) {
	files := ctx.Request.MultipartForm.File[name]
	if len(files) == 0 && !required {
		return nil, nil
	}
	if len(files) != 1 {
		return nil, exceptions.NewFieldError(name, "singleFile")
	}
	return f.openFile(files[0])
}

func (f *MultipartFiles) OpenMany(ctx *gin.Context, name string, max int) ([]ports.UploadFile, error) {
	files := ctx.Request.MultipartForm.File[name]
	if len(files) > max {
		return nil, domainerrors.ErrInvalidUpload
	}
	out := make([]ports.UploadFile, 0, len(files))
	for _, header := range files {
		file, err := f.openFile(header)
		if err != nil {
			return nil, err
		}
		out = append(out, *file)
	}
	return out, nil
}

func (f *MultipartFiles) openFile(header *multipart.FileHeader) (*ports.UploadFile, error) {
	file, err := header.Open()
	if err != nil {
		return nil, domainerrors.ErrInvalidUpload
	}
	f.closers = append(f.closers, file)
	return &ports.UploadFile{Name: header.Filename, Body: file}, nil
}
