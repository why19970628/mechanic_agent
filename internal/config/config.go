package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config 为服务启动所需的全部配置，统一从环境变量加载，便于容器化与灰度发布。
type Config struct {
	Server ServerConfig
	Log    LogConfig
	Doubao DoubaoConfig
	RAG    RAGConfig
	Member MemberConfig
}

type ServerConfig struct {
	Addr         string
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
}

type LogConfig struct {
	Level string
	JSON  bool
}

type DoubaoConfig struct {
	BaseURL string
	APIKey  string
	Model   string
	Timeout time.Duration
}

type RAGConfig struct {
	BaseURL string
	Timeout time.Duration
}

type MemberConfig struct {
	DefaultQuota int64
}

// Load 从环境变量加载配置。
// 必填：DOUBAO_API_KEY
func Load() (Config, error) {
	cfg := Config{
		Server: ServerConfig{
			Addr:         envString("SERVER_ADDR", ":8080"),
			ReadTimeout:  envDurationSeconds("SERVER_READ_TIMEOUT_S", 15),
			WriteTimeout: envDurationSeconds("SERVER_WRITE_TIMEOUT_S", 60),
			IdleTimeout:  envDurationSeconds("SERVER_IDLE_TIMEOUT_S", 60),
		},
		Log: LogConfig{
			Level: envString("LOG_LEVEL", "info"),
			JSON:  envBool("LOG_JSON", true),
		},
		Doubao: DoubaoConfig{
			BaseURL: envString("DOUBAO_BASE_URL", "https://ark.cn-beijing.volces.com"),
			APIKey:  os.Getenv("DOUBAO_API_KEY"),
			Model:   envString("DOUBAO_MODEL", "doubao-seed-1-8-251228"),
			Timeout: envDurationSeconds("DOUBAO_TIMEOUT_S", 120),
		},
		RAG: RAGConfig{
			BaseURL: os.Getenv("RAG_BASE_URL"),
			Timeout: envDurationSeconds("RAG_TIMEOUT_S", 30),
		},
		Member: MemberConfig{
			DefaultQuota: envInt64("MEMBER_DEFAULT_QUOTA", 20),
		},
	}

	if cfg.Doubao.APIKey == "" {
		return Config{}, fmt.Errorf("missing env DOUBAO_API_KEY")
	}

	return cfg, nil
}

func envString(key, def string) string {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	return v
}

func envBool(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

func envDurationSeconds(key string, defSeconds int) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return time.Duration(defSeconds) * time.Second
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return time.Duration(defSeconds) * time.Second
	}
	return time.Duration(n) * time.Second
}

func envInt64(key string, def int64) int64 {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return def
	}
	return n
}
