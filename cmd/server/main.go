package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"gt.bcb.ops/qcds/mechanic_agent/internal/agent"
	"gt.bcb.ops/qcds/mechanic_agent/internal/api"
	"gt.bcb.ops/qcds/mechanic_agent/internal/config"
	"gt.bcb.ops/qcds/mechanic_agent/internal/llm/doubao"
	"gt.bcb.ops/qcds/mechanic_agent/internal/logging"
	"gt.bcb.ops/qcds/mechanic_agent/internal/member"
	"gt.bcb.ops/qcds/mechanic_agent/internal/rag"
	"gt.bcb.ops/qcds/mechanic_agent/internal/tools"
	"gt.bcb.ops/qcds/mechanic_agent/internal/tools/builtin"
)

// main 启动 Gin HTTP 服务，并初始化 Agent 依赖（会员次数、工具注册、RAG 客户端、豆包 LLM 客户端）。
// 生产部署时建议通过环境变量注入配置：
// - DOUBAO_API_KEY / DOUBAO_BASE_URL / DOUBAO_MODEL
// - RAG_BASE_URL
// - SERVER_ADDR / *_TIMEOUT_S
// - MEMBER_DEFAULT_QUOTA
func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config.load.failed", slog.String("err", err.Error()))
		os.Exit(1)
	}

	logger := logging.New(cfg.Log.Level, cfg.Log.JSON)
	slog.SetDefault(logger)

	memberStore := member.NewInMemoryStore()
	memberSvc := member.NewService(memberStore, cfg.Member.DefaultQuota)

	ragClient := rag.NewClient(cfg.RAG.BaseURL, cfg.RAG.Timeout)

	toolReg := tools.NewRegistry()
	builtin.RegisterAll(toolReg, ragClient)

	llmClient := doubao.NewClient(cfg.Doubao.BaseURL, cfg.Doubao.APIKey, cfg.Doubao.Timeout)
	ag := agent.New(llmClient, cfg.Doubao.Model, memberSvc, toolReg, logger)

	s := api.NewServer(ag, logger)
	httpSrv := &http.Server{
		Addr:         cfg.Server.Addr,
		Handler:      s.Handler(),
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

	go func() {
		logger.Info("server.start", slog.String("addr", cfg.Server.Addr))
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server.listen.failed", slog.String("err", err.Error()))
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
	logger.Info("server.stopped")
}
