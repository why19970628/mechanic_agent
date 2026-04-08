package api

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"gt.bcb.ops/qcds/mechanic_agent/internal/agent"
	"gt.bcb.ops/qcds/mechanic_agent/internal/trace"
)

type Server struct {
	engine *gin.Engine
}

// NewServer 创建 HTTP 服务路由：
// - GET  /healthz
// - POST /v1/agent/diagnose
func NewServer(a *agent.Agent, logger *slog.Logger) *Server {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(traceMiddleware())
	r.Use(accessLogMiddleware(logger))

	h := NewHandler(a, logger)

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})
	r.POST("/v1/agent/diagnose", h.Diagnose)

	return &Server{engine: r}
}

func (s *Server) Handler() http.Handler {
	return s.engine
}

func traceMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader("X-Trace-Id")
		if id == "" {
			id = trace.NewID()
		}
		c.Request = c.Request.WithContext(trace.WithID(c.Request.Context(), id))
		c.Header("X-Trace-Id", id)
		c.Next()
	}
}

func accessLogMiddleware(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		logger.Info("http.request",
			slog.String("trace_id", trace.IDFrom(c.Request.Context())),
			slog.String("method", c.Request.Method),
			slog.String("path", c.FullPath()),
			slog.Int("status", c.Writer.Status()),
			slog.Duration("latency", time.Since(start)),
			slog.String("client_ip", c.ClientIP()),
		)
	}
}
