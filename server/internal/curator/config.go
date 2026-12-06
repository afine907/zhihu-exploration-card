package curator

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/afine907/zhihu-exploration-card/server/internal/service/today"
)

// Config 一次生产运行的配置。全部可由环境变量覆盖，命令行参数优先。
type Config struct {
	TargetDate   string // YYYY-MM-DD，默认上海时区的“明天”
	Storage      string
	PoolTarget   int
	PoolMin      int
	PresetLimit  int
	Generate     int
	Writers      int
	CooldownDays int
	RecycleMax   int
	Global       bool
	Sample       float64
	Deadline     string // HH:MM，默认 23:30
	DataDir      string

	Fixture bool
	DryRun  bool
	Force   bool

	// 离线生产通道：evidence 由 collect 导出，drafts 由 agent 按证据写好。
	EvidencePath string
	DraftsPath   string
	OutPath      string

	CLIBin     string
	CLISecret  string
	LLMBaseURL string
	LLMAPIKey  string
	LLMModel   string
	PromptVer  string
}

// DefaultConfig 返回环境变量 + 默认值。TargetDate 为空时由 ResolveTarget 填充。
func DefaultConfig() Config {
	return Config{
		Storage:      envStr("CURATOR_STORAGE", envStr("STORAGE", "postgres")),
		PoolTarget:   envInt("CURATOR_TARGET", 20),
		PoolMin:      envInt("CURATOR_MIN", 8),
		PresetLimit:  envInt("CURATOR_PRESET_LIMIT", 5),
		Generate:     envInt("CURATOR_GENERATE", 25),
		Writers:      envInt("CURATOR_WRITERS", 3),
		CooldownDays: envInt("CURATOR_COOLDOWN_DAYS", 45),
		RecycleMax:   envInt("CURATOR_RECYCLE_MAX", 6),
		Global:       envBool("CURATOR_GLOBAL", true),
		Sample:       envFloat("CURATOR_SAMPLE", 0.2),
		Deadline:     envStr("CURATOR_DEADLINE", "23:30"),
		DataDir:      envStr("CURATOR_DATA_DIR", "data/runs"),
		CLIBin:       envStr("ZHIHU_CLI_BIN", "zhihu-cli"),
		CLISecret:    os.Getenv("ZHIHU_ACCESS_SECRET"),
		LLMBaseURL:   envStr("LLM_BASE_URL", "https://api.openai.com/v1"),
		LLMAPIKey:    os.Getenv("LLM_API_KEY"),
		LLMModel:     envStr("LLM_MODEL", "gpt-4o-mini"),
		PromptVer:    "v1",
	}
}

// ResolveTarget 把 TargetDate 补成“上海时区的明天”。
func (c *Config) ResolveTarget(now time.Time) {
	if strings.TrimSpace(c.TargetDate) != "" {
		return
	}
	c.TargetDate = today.BizDateAt(now.In(shanghai()).AddDate(0, 0, 1))
}

// DeadlineTime 返回目标日的生产截止时刻。
func (c Config) DeadlineTime() time.Time {
	day, err := time.ParseInLocation("2006-01-02", c.TargetDate, shanghai())
	if err != nil {
		return time.Time{}
	}
	parts := strings.SplitN(c.Deadline, ":", 2)
	hh, mm := 23, 30
	if len(parts) == 2 {
		if v, err := strconv.Atoi(parts[0]); err == nil {
			hh = v
		}
		if v, err := strconv.Atoi(parts[1]); err == nil {
			mm = v
		}
	}
	// 截止在目标日的前一天（生产窗口 21:00–23:30）。
	return time.Date(day.Year(), day.Month(), day.Day(), hh, mm, 0, 0, shanghai()).AddDate(0, 0, -1)
}

// TargetAt 目标日 00:00（上海时区），即“上新”时刻。
func (c Config) TargetAt() time.Time {
	day, err := time.ParseInLocation("2006-01-02", c.TargetDate, shanghai())
	if err != nil {
		return time.Time{}
	}
	return day
}

func shanghai() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}

func envStr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key))); err == nil && v > 0 {
		return v
	}
	return def
}

func envFloat(key string, def float64) float64 {
	if v, err := strconv.ParseFloat(strings.TrimSpace(os.Getenv(key)), 64); err == nil && v >= 0 && v <= 1 {
		return v
	}
	return def
}

func envBool(key string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return def
}
