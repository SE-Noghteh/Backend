package controllers

import (
	"github.com/gin-gonic/gin"
	ut "github.com/go-playground/universal-translator"

	"zedlancer/backend/internal/infrastructure/translation"
)

func GetTranslator(ctx *gin.Context, key string) ut.Translator {
	trans, _ := ctx.Get(key)
	if translator, ok := trans.(ut.Translator); ok {
		return translator
	}
	return translation.NewTranslator().GetTranslator()
}
