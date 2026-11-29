package shared

import (
	"errors"
	"io"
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
	file, err := files[0].Open()
	if err != nil {
		return nil, domainerrors.ErrInvalidUpload
	}
	f.closers = append(f.closers, file)
	return &ports.UploadFile{Name: files[0].Filename, Body: file}, nil
}
