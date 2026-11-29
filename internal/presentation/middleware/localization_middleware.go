package middleware

import (
	"github.com/gin-gonic/gin"

	"zedlancer/backend/bootstrap"
	"zedlancer/backend/internal/infrastructure/translation"
)

type LocalizationMiddleware struct {
	translator *translation.Translator
}

func NewLocalizationMiddleware() *LocalizationMiddleware {
	return &LocalizationMiddleware{translator: translation.NewTranslator()}
}

func (m *LocalizationMiddleware) AddTranslator(ctx *gin.Context) {
	translator := m.translator.GetTranslator()
	ctx.Set(bootstrap.Run().Constants.Context.Translator, translator)
	ctx.Next()
}
