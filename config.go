package main

import (
	"encoding/json"
	"sync/atomic"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
	"gopkg.in/yaml.v3"
)

const pluginID = "cpa-rename-agent"

// version is overridden at release time: -ldflags "-X main.version=<tag without v>".
var version = "0.1.0"

type config struct {
	CodexEnabled       bool   `yaml:"codex_enabled"`
	AntigravityEnabled bool   `yaml:"antigravity_enabled"`
	ClaudeEnabled      bool   `yaml:"claude_enabled"`
	PrefixWhenEmpty    bool   `yaml:"prefix_when_empty"`
	SplitToolGroups    bool   `yaml:"split_tool_groups"`
	BridgeEnabled      bool   `yaml:"bridge_enabled"`
	IdentityKeywords   string `yaml:"identity_keywords"`
	keywords           *keywordMatcher
}

var current atomic.Pointer[config]

func defaultConfig() config {
	return config{CodexEnabled: true, AntigravityEnabled: true, ClaudeEnabled: true,
		IdentityKeywords: defaultKeywords.csv, keywords: defaultKeywords}
}

func (cfg config) enabled(target client) bool {
	switch target {
	case codex:
		return cfg.CodexEnabled
	case antigravity:
		return cfg.AntigravityEnabled
	case claudeCode:
		return cfg.ClaudeEnabled
	default:
		return false
	}
}

func configure(raw []byte) error {
	var req struct {
		ConfigYAML []byte `json:"config_yaml"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &req); err != nil {
			return err
		}
	}
	cfg := defaultConfig()
	if err := yaml.Unmarshal(req.ConfigYAML, &cfg); err != nil {
		return err
	}
	if cfg.IdentityKeywords != defaultKeywords.csv {
		matcher, err := compileKeywords(cfg.IdentityKeywords)
		if err != nil {
			return err
		}
		cfg.keywords = matcher
	}
	current.Store(&cfg)
	return nil
}

func registration() any {
	return struct {
		SchemaVersion uint32             `json:"schema_version"`
		Metadata      pluginapi.Metadata `json:"metadata"`
		Capabilities  struct {
			RequestNormalizer bool `json:"request_normalizer"`
		} `json:"capabilities"`
	}{
		SchemaVersion: pluginabi.SchemaVersion,
		Metadata: pluginapi.Metadata{
			Name:             pluginID,
			Version:          version,
			Author:           "dhso",
			GitHubRepository: "https://github.com/dhso/cpa-rename-agent",
			ConfigFields: []pluginapi.ConfigField{{
				Name:        "codex_enabled",
				Type:        pluginapi.ConfigFieldTypeBoolean,
				Default:     true,
				Description: "启用 Codex 目标的身份转换、移位与空提示补全。 / Enable identity adaptation, bridging and empty-prompt prefixes for Codex.",
			}, {
				Name:        "antigravity_enabled",
				Type:        pluginapi.ConfigFieldTypeBoolean,
				Default:     true,
				Description: "启用 Antigravity 的全部处理；关闭后其独立选项也不生效。 / Enable all Antigravity processing; disabling overrides its options.",
			}, {
				Name:        "claude_enabled",
				Type:        pluginapi.ConfigFieldTypeBoolean,
				Default:     true,
				Description: "启用 Claude 目标的身份转换、移位与空提示补全。 / Enable identity adaptation, bridging and empty-prompt prefixes for Claude.",
			}, {
				Name:        "bridge_enabled",
				Type:        pluginapi.ConfigFieldTypeBoolean,
				Default:     false,
				Description: "对三个渠道移位非空初始指令，会降低原指令优先级；空提示补全另由 prefix_when_empty 控制。 / Move nonempty initial instructions for all three targets. Lowers instruction priority; empty prompts use prefix_when_empty.",
			}, {
				Name:        "prefix_when_empty",
				Type:        pluginapi.ConfigFieldTypeBoolean,
				Default:     false,
				Description: "为三个渠道的空系统提示补目标身份，保留思考提示；独立于移位，不创建合成对话。 / Add the target identity to empty system instructions for all three targets. Preserve thinking hints without synthetic turns, independently of bridging.",
			}, {
				Name:        "identity_keywords",
				Type:        pluginapi.ConfigFieldTypeString,
				Default:     defaultKeywords.csv,
				Description: "逗号分隔的补充身份名称，与内置名称合并并忽略大小写去重；已预填内置列表，留空仍保留内置名称。 / Comma-separated additional identity names, merged with built-ins and deduplicated case-insensitively. Prefilled with built-ins; empty keeps them.",
			}, {
				Name:        "split_tool_groups",
				Type:        pluginapi.ConfigFieldTypeBoolean,
				Default:     false,
				Description: "仅 Antigravity：拆分纯函数声明组，混合或歧义结构保持原样。 / Antigravity only: split pure function groups; preserve mixed or ambiguous groups.",
			}},
		},
		Capabilities: struct {
			RequestNormalizer bool `json:"request_normalizer"`
		}{RequestNormalizer: true},
	}
}
