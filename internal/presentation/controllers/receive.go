package controllers

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	"zedlancer/backend/internal/domain/exceptions"
	"zedlancer/backend/internal/infrastructure/validation"
)

func Receive[T any](ctx *gin.Context) T {
	var params T

	if err := ReceiveBody(ctx, &params); err != nil {
		bindingErr := exceptions.NewBindingError(err)
		panic(bindingErr)
	}

	if err := ctx.ShouldBindUri(&params); err != nil {
		bindingErr := exceptions.NewBindingError(err)
		panic(bindingErr)
	}

	if err := ReceiveQuery(ctx, &params); err != nil {
		bindingErr := exceptions.NewBindingError(err)
		panic(bindingErr)
	}

	validation.ValidateFields(params)

	return params
}

// ReceiveBody binds the request using Gin's binder for the request content type.
func ReceiveBody(ctx *gin.Context, params any) error {
	return ctx.ShouldBind(params)
}

func ReceiveJSON(ctx *gin.Context, params any, maxBytes int64) error {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxBytes)
	return ctx.ShouldBindJSON(params)
}

func StrictJSONDecoder(ctx *gin.Context, maxBytes int64) *json.Decoder {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxBytes)
	decoder := json.NewDecoder(ctx.Request.Body)
	decoder.DisallowUnknownFields()
	return decoder
}

func ReceiveQuery(ctx *gin.Context, params any) error {
	return ctx.ShouldBindQuery(params)
}

func ReceiveUintParam(ctx *gin.Context, name string, bitSize int) (uint64, error) {
	return strconv.ParseUint(ctx.Param(name), 10, bitSize)
}

// ReceiveMultipart parses and limits the upload. On success, the caller removes temporary files.
func ReceiveMultipart(ctx *gin.Context, maxBytes int64) error {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxBytes)
	err := ctx.Request.ParseMultipartForm(8 * 1024 * 1024)
	if err != nil && ctx.Request.MultipartForm != nil {
		ctx.Request.MultipartForm.RemoveAll()
	}
	return err
}
