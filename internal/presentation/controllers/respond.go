package controllers

import (
	"net/http"

	"github.com/gin-gonic/gin"
	ut "github.com/go-playground/universal-translator"

	"zedlancer/backend/bootstrap"
)

type Message struct {
	Text   string
	Params []string
}

type ErrorResponse struct {
	StatusCode int                `json:"statusCode" example:"400"`
	Message    string             `json:"message,omitempty" example:"فرمت ورودی نادرست است."`
	Messages   *map[string]string `json:"messages,omitempty"`
	Data       interface{}        `json:"data"`
} // @name general.ErrorResponse

// RespondJSON writes the supplied response body using its documented JSON shape.
func RespondJSON(ctx *gin.Context, statusCode int, body any) {
	ctx.JSON(statusCode, body)
}

func RespondNoContent(ctx *gin.Context) {
	ctx.Status(http.StatusNoContent)
}

func Translate(ctx *gin.Context, key string) string {
	translator := responseTranslator(ctx)
	return translateOrFallback(translator, key, key)
}

func Respond[T Message | []Message](ctx *gin.Context, statusCode int, messages T, data interface{}) {
	constants := bootstrap.Run().Constants
	translator := responseTranslator(ctx)
	fallback := http.StatusText(statusCode)
	if statusCode >= http.StatusBadRequest {
		fallback = constants.ErrorTags.Generic
	}

	switch msg := any(messages).(type) {
	case Message:
		if msg.Text == "" {
			msg.Text = http.StatusText(statusCode)
		}
		translatedParams := make([]string, len(msg.Params))
		for i, param := range msg.Params {
			translatedParams[i] = translateOrFallback(translator, param, param, param)
		}
		message := translateOrFallback(translator, msg.Text, fallback, translatedParams...)
		RespondJSON(ctx, statusCode, ErrorResponse{
			StatusCode: statusCode,
			Message:    message,
			Data:       data,
		})
	case []Message:
		fields := make(map[string]string, len(msg))
		for _, ms := range msg {
			if len(ms.Params) == 0 {
				continue
			}
			field := ms.Params[0]
			translatedFieldValue := translateOrFallback(translator, field, field, field)
			translatedTag := translateOrFallback(translator, ms.Text, fallback, translatedFieldValue)
			fields[field] = translatedTag
		}
		RespondJSON(ctx, statusCode, ErrorResponse{StatusCode: statusCode, Messages: &fields, Data: data})
	}
}

func responseTranslator(ctx *gin.Context) ut.Translator {
	ctx.Header("Content-Language", "fa")
	return GetTranslator(ctx, bootstrap.Run().Constants.Context.Translator)
}

func translateOrFallback(translator ut.Translator, key, fallback string, params ...string) string {
	// The translation catalog uses a single placeholder in parameterized messages.
	if len(params) == 0 {
		params = []string{""}
	}
	if message, err := translator.T(key, params...); err == nil {
		return message
	}
	if key != fallback {
		if message, err := translator.T(fallback, ""); err == nil {
			return message
		}
	}
	return fallback
}
