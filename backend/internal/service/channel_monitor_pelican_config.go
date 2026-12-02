package service

import (
	"fmt"
	"sort"
	"time"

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
type PelicanConfig struct {
	PelicanRule
	Groups []PelicanGroupRule `json:"groups"`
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
		return PelicanRule{Enabled: true, IntervalMinutes: 60, Models: pelican.Models()}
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
func (rule PelicanRule) tests(model string) bool {
	if !rule.Enabled {
		return false
	}
	for _, m := range rule.Models {
		if m == model {
			return true
		}
	}
	return false
}

func normalizePelicanConfig(cfg *PelicanConfig) error {
	if cfg == nil {
		return nil
	}
	validate := func(rule *PelicanRule) error {
		switch rule.IntervalMinutes {
		case 60, 120, 240, 360, 720, 1440:
		default:
			return fmt.Errorf("%w: pelican interval must be 60, 120, 240, 360, 720 or 1440 minutes", ErrChannelMonitorV2InvalidConfig)
		}
		rule.Models = normalizeStringSet(rule.Models)
		for _, m := range rule.Models {
			if !pelican.SupportsModel(m) {
				return fmt.Errorf("%w: unsupported pelican model", ErrChannelMonitorV2InvalidConfig)
			}
		}
		if len(rule.Models) == 0 {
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
