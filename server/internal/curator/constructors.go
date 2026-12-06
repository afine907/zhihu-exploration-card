package curator

import "github.com/afine907/zhihu-exploration-card/server/internal/llm"

// NewLLMGenerator 用 OpenAI 兼容客户端构造生产用生成器。
func NewLLMGenerator(c *llm.Client) Generator { return &llmGenerator{client: c} }

// NewFixtureSource 返回确定性的假知乎源，供 -fixture / 单测使用。
func NewFixtureSource() Source { return fixtureSource{} }

// NewFixtureSourceForDate 让不同目标日产生不同 URL，避免 fixture 重跑被内容去重拦掉。
func NewFixtureSourceForDate(date string) Source { return fixtureSource{seed: date} }

// NewFixtureGenerator 返回确定性的假生成器，供 -fixture / 单测使用。
func NewFixtureGenerator() Generator { return fixtureGenerator{} }
