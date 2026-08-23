// Package config 负责进程配置加载。
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config 汇总服务运行所需的全部配置。
type Config struct {
	// Port HTTP 监听端口，来自环境变量 PORT。
	Port int
	// DBPath SQLite 文件路径，来自环境变量 DB_PATH，禁止 ":memory:"。
	DBPath string
	// LogLevel 日志级别：debug/info/warn/error。
	LogLevel string
	// WarningScanInterval 预警扫描周期。
	WarningScanInterval time.Duration
	// UpcomingScanInterval 临期作业扫描周期。
	UpcomingScanInterval time.Duration
	// PermitExpireInterval 许可到期扫描周期。
	PermitExpireInterval time.Duration
	// RetryInterval 失败作业重试扫描周期。
	RetryInterval time.Duration
	// UpcomingLeadHours 临期作业提前量（小时）。
	UpcomingLeadHours int
	// PermitTTLHours 调度许可有效期（小时）。
	PermitTTLHours int
	// MeasureExpireWarnHours 隔离措施即将失效告警阈值（小时）。
	MeasureExpireWarnHours int
	// ShutdownTimeout 优雅关闭超时。
	ShutdownTimeout time.Duration
	// JobMaxAttempts 后台作业最大重试次数。
	JobMaxAttempts int
}

// Load 从环境变量加载配置，缺省值面向本地开发。
func Load() (Config, error) {
	cfg := Config{
		Port:                   getEnvInt("PORT", 8080),
		DBPath:                 os.Getenv("DB_PATH"),
		LogLevel:               getEnvStr("LOG_LEVEL", "info"),
		WarningScanInterval:    getEnvDur("WARNING_SCAN_INTERVAL", 30*time.Second),
		UpcomingScanInterval:   getEnvDur("UPCOMING_SCAN_INTERVAL", 60*time.Second),
		PermitExpireInterval:   getEnvDur("PERMIT_EXPIRE_INTERVAL", 60*time.Second),
		RetryInterval:          getEnvDur("RETRY_INTERVAL", 30*time.Second),
		UpcomingLeadHours:      getEnvInt("UPCOMING_LEAD_HOURS", 24),
		PermitTTLHours:         getEnvInt("PERMIT_TTL_HOURS", 24),
		MeasureExpireWarnHours: getEnvInt("MEASURE_EXPIRE_WARN_HOURS", 4),
		ShutdownTimeout:        getEnvDur("SHUTDOWN_TIMEOUT", 10*time.Second),
		JobMaxAttempts:         getEnvInt("JOB_MAX_ATTEMPTS", 5),
	}
	if cfg.DBPath == "" {
		cfg.DBPath = "./ice.db"
	}
	if cfg.DBPath == ":memory:" {
		return Config{}, fmt.Errorf("DB_PATH 不允许使用 :memory:，必须持久化到真实文件")
	}
	if cfg.Port <= 0 || cfg.Port > 65535 {
		return Config{}, fmt.Errorf("PORT 非法: %d", cfg.Port)
	}
	return cfg, nil
}

func getEnvStr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getEnvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getEnvDur(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return def
}
