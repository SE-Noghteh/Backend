package middleware

import (
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

type CORSMiddleware struct {
	allowedOrigins []string
}

func NewCORSMiddleware() *CORSMiddleware {
	middleware := &CORSMiddleware{}
	for _, value := range strings.Split(os.Getenv("CORS_ALLOWED_ORIGINS"), ",") {
		if origin := strings.TrimSpace(value); origin != "" {
			middleware.allowedOrigins = append(middleware.allowedOrigins, origin)
		}
	}
	return middleware
}

func (c *CORSMiddleware) AllowsWebSocketOrigin(request *http.Request) bool {
	origin := request.Header.Get("Origin")
	if origin == "" {
		return true // Native clients authenticate with an explicit access token.
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Scheme != "http") {
		return false
	}
	return strings.EqualFold(parsed.Host, request.Host) || len(c.allowedOrigins) == 0 || slices.Contains(c.allowedOrigins, origin)
}

func (c *CORSMiddleware) CORS() gin.HandlerFunc {
	config := cors.Config{
		AllowMethods: []string{
			http.MethodGet, http.MethodPost, http.MethodPut,
			http.MethodPatch, http.MethodDelete, http.MethodOptions,
		},
		AllowHeaders: []string{
			"Authorization", "Content-Type", "Idempotency-Key", "X-Signup-Tracking-Code",
		},
		ExposeHeaders: []string{"Content-Length"},
		MaxAge:        12 * time.Hour,
	}
	if len(c.allowedOrigins) == 0 {
		config.AllowAllOrigins = true
	} else {
		config.AllowOriginFunc = func(origin string) bool {
			return slices.Contains(c.allowedOrigins, origin)
		}
		config.AllowCredentials = true
	}
	return cors.New(config)
}

func (c *CORSMiddleware) Handler(next http.Handler) http.Handler {
	router := gin.New()
	router.Use(c.CORS())
	router.NoRoute(func(ctx *gin.Context) {
		// Gin sets 404 before NoRoute. Let the downstream handler choose the status.
		ctx.Status(http.StatusOK)
		next.ServeHTTP(ctx.Writer, ctx.Request)
		ctx.Writer.WriteHeaderNow()
	})
	return router
}
