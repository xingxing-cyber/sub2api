package service

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pelican"
)

type PelicanRule struct {
	Enabled         bool     `json:"enabled"`
	IntervalMinutes int      `json:"interval_minutes"`
	Models          []string `json:"models"`
}
type PelicanGroupRule struct {
	GroupID int64 `json:"group_id"`
	PelicanRule
}

const (
	maxPelicanRoundMinutes = 45
	pelicanStaleAfter      = (maxPelicanRoundMinutes + 1) * time.Minute
	pelicanAdmissionWindow = 25 * time.Minute
)

type PelicanConfig struct {
	AttemptMinutes  *int   `json:"attempt_timeout_minutes,omitempty"`
	RoundMinutes    *int   `json:"round_timeout_minutes,omitempty"`
	MaxConcurrency  *int   `json:"max_concurrency,omitempty"`
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
	PelicanRule
	Prompt *string            `json:"prompt,omitempty"`
	Groups []PelicanGroupRule `json:"groups"`
}

type pelicanOptions struct {
	attempt, round time.Duration
	concurrency    int
	effort         string
}

func (cfg *PelicanConfig) options() pelicanOptions {
	o := pelicanOptions{attempt: pelican.AttemptTimeout, round: pelican.RoundTimeout, concurrency: 4, effort: "high"}
	if cfg == nil {
		return o
	}
	if cfg.AttemptMinutes != nil {
		o.attempt = time.Duration(*cfg.AttemptMinutes) * time.Minute
	}
	if cfg.RoundMinutes != nil {
		o.round = time.Duration(*cfg.RoundMinutes) * time.Minute
	}
	if cfg.MaxConcurrency != nil {
		o.concurrency = *cfg.MaxConcurrency
	}
	if cfg.ReasoningEffort != "" {
		o.effort = cfg.ReasoningEffort
	}
	return o
}

func (cfg *ChannelMonitorV2Config) allowsPelicanGroup(groupID int64) bool {
	if cfg == nil || !cfg.Enabled {
		return false
	}
	openai := false
	for _, p := range cfg.Platforms {
		if p.Platform == PlatformOpenAI && p.Enabled {
			openai = true
		}
	}
	if !openai {
		return false
	}
	if len(cfg.GroupIDs) == 0 {
		return true
	}
	for _, id := range cfg.GroupIDs {
		if id == groupID {
			return true
		}
	}
	return false
}

func (cfg *PelicanConfig) RuleFor(groupID int64) PelicanRule {
	if cfg == nil {
		return PelicanRule{IntervalMinutes: 60, Models: []string{}}
	}
	rule := cfg.PelicanRule
	for _, group := range cfg.Groups {
		if group.GroupID == groupID {
			rule = group.PelicanRule
			break
		}
	}
	// The top-level switch pauses all automatic probes, including overrides.
	rule.Enabled = rule.Enabled && cfg.Enabled
	return rule
}

func (rule PelicanRule) interval() time.Duration {
	return time.Duration(rule.IntervalMinutes) * time.Minute
}
func (cfg *PelicanConfig) promptText() string {
	if cfg != nil && cfg.Prompt != nil && strings.TrimSpace(*cfg.Prompt) != "" {
		return *cfg.Prompt
	}
	return pelican.Prompt
}

// Retain the built-in version and record a stable fingerprint, not the prompt text.
func pelicanPromptVersion(text string) int {
	if text == pelican.Prompt {
		return pelican.PromptVersion
	}
	digest := sha256.Sum256([]byte(text))
	return 4 + int(binary.BigEndian.Uint32(digest[:4])&0x3fffffff)
}

func (rule PelicanRule) includes(model string) bool { return slices.Contains(rule.Models, model) }
func (rule PelicanRule) tests(model string) bool    { return rule.Enabled && rule.includes(model) }

func normalizePelicanConfig(cfg *PelicanConfig) error {
	if cfg == nil {
		return nil
	}
	if cfg.AttemptMinutes != nil && (*cfg.AttemptMinutes < 1 || *cfg.AttemptMinutes > 30) ||
		cfg.RoundMinutes != nil && (*cfg.RoundMinutes < 1 || *cfg.RoundMinutes > maxPelicanRoundMinutes) ||
		cfg.MaxConcurrency != nil && (*cfg.MaxConcurrency < 1 || *cfg.MaxConcurrency > 8) {
		return fmt.Errorf("%w: pelican attempt 1-30 min, round 1-45 min, concurrency 1-8", ErrChannelMonitorV2InvalidConfig)
	}
	o := cfg.options()
	if o.attempt > o.round {
		return fmt.Errorf("%w: pelican round shorter than attempt", ErrChannelMonitorV2InvalidConfig)
	}
	switch o.effort {
	case "low", "medium", "high", "xhigh":
	default:
		return fmt.Errorf("%w: invalid pelican reasoning effort", ErrChannelMonitorV2InvalidConfig)
	}
	if cfg.Prompt != nil {
		text := strings.TrimSpace(*cfg.Prompt)
		if text == "" || utf8.RuneCountInString(text) > 6000 || strings.ContainsRune(text, 0) {
			return fmt.Errorf("%w: pelican prompt must be 1 to 6000 characters", ErrChannelMonitorV2InvalidConfig)
		}
		cfg.Prompt = &text
		if text == pelican.Prompt {
			cfg.Prompt = nil
		}
	}
	if cfg.Groups == nil {
		cfg.Groups = []PelicanGroupRule{}
	}
	validate := func(rule *PelicanRule) error {
		switch rule.IntervalMinutes {
		case 60, 120, 240, 360, 720, 1440:
		default:
			return fmt.Errorf("%w: pelican interval must be 60, 120, 240, 360, 720 or 1440 minutes", ErrChannelMonitorV2InvalidConfig)
		}
		models := []string{}
		for _, raw := range rule.Models {
			m := strings.TrimSpace(raw)
			if !slices.Contains(models, m) {
				models = append(models, m)
			}
			if len(models) > 6 {
				return fmt.Errorf("%w: select up to six pelican models", ErrChannelMonitorV2InvalidConfig)
			}
			if !pelican.SupportsModel(m) {
				return fmt.Errorf("%w: unsupported pelican model", ErrChannelMonitorV2InvalidConfig)
			}
		}
		rule.Models = models
		if rule.Enabled && len(rule.Models) == 0 {
			return fmt.Errorf("%w: select at least one pelican model", ErrChannelMonitorV2InvalidConfig)
		}
		return nil
	}
	if err := validate(&cfg.PelicanRule); err != nil {
		return err
	}
	if len(cfg.Groups) > 1000 {
		return fmt.Errorf("%w: too many pelican group overrides", ErrChannelMonitorV2InvalidConfig)
	}
	seen := map[int64]bool{}
	for i := range cfg.Groups {
		g := &cfg.Groups[i]
		if g.GroupID <= 0 || seen[g.GroupID] {
			return fmt.Errorf("%w: invalid or duplicate pelican group", ErrChannelMonitorV2InvalidConfig)
		}
		seen[g.GroupID] = true
		if err := validate(&g.PelicanRule); err != nil {
			return err
		}
	}
	sort.Slice(cfg.Groups, func(i, j int) bool { return cfg.Groups[i].GroupID < cfg.Groups[j].GroupID })
	return nil
}
