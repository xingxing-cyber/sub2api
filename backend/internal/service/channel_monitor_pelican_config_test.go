//go:build unit

package service

import (
	"context"
	"github.com/Wei-Shaw/sub2api/internal/pelican"
	"github.com/stretchr/testify/require"
	"testing"
)

type pelicanDisabledConfigRepo struct {
	ChannelMonitorV2Repository
	config *ChannelMonitorV2Config
}

func (r pelicanDisabledConfigRepo) GetConfig(context.Context) (*ChannelMonitorV2Config, error) {
	return r.config, nil
}

func TestPelicanDisabledQueuedJobsDoNotClaimOrProbe(t *testing.T) {
	for _, cfg := range []*ChannelMonitorV2Config{
		{Enabled: false},
		{Enabled: true, Pelican: &PelicanConfig{PelicanRule: PelicanRule{Enabled: false, IntervalMinutes: 60, Models: pelican.Models()}}},
		{Enabled: true, Pelican: &PelicanConfig{PelicanRule: PelicanRule{Enabled: true, IntervalMinutes: 60, Models: []string{pelican.AstraModel}}}},
	} {
		cfg.Platforms = []ChannelMonitorV2PlatformConfig{{Platform: PlatformOpenAI, Enabled: true}}
		cfg.GroupIDs = []int64{1}
		// No DB or account service: this must return before claiming/probing.
		s := &ChannelMonitorIntelligence{v2: pelicanDisabledConfigRepo{config: cfg}}
		s.runPelicanGroup(context.Background(), IntelligenceGroup{ID: 1}, pelican.Model, pelican.Interval)
	}
}

func TestPelicanAdminConfigIsNotExposedInPublicSnapshot(t *testing.T) {
	redactChannelMonitorV2PublicConfig(nil)
	cfg := ChannelMonitorV2Config{Pelican: &PelicanConfig{Groups: []PelicanGroupRule{{GroupID: 999}}}}
	redactChannelMonitorV2PublicConfig(&cfg)
	require.Nil(t, cfg.Pelican)
}

func TestPelicanRulesPreserveDefaultsAndApplyOverrides(t *testing.T) {
	var unset *PelicanConfig
	require.False(t, unset.RuleFor(10).tests(pelican.Model))
	require.Empty(t, unset.RuleFor(10).Models)
	require.Equal(t, 60, unset.RuleFor(10).IntervalMinutes)
	cfg := &PelicanConfig{PelicanRule: PelicanRule{Enabled: true, IntervalMinutes: 240, Models: []string{pelican.Model}}, Groups: []PelicanGroupRule{
		{GroupID: 10, PelicanRule: PelicanRule{Enabled: true, IntervalMinutes: 720, Models: []string{pelican.AstraModel}}},
		{GroupID: 11, PelicanRule: PelicanRule{Enabled: false, IntervalMinutes: 60, Models: pelican.Models()}},
	}}
	require.NoError(t, normalizePelicanConfig(cfg))
	require.True(t, cfg.RuleFor(12).tests(pelican.Model))
	require.False(t, cfg.RuleFor(12).tests(pelican.AstraModel))
	require.Equal(t, 720, cfg.RuleFor(10).IntervalMinutes)
	require.False(t, cfg.RuleFor(10).tests(pelican.Model))
	require.True(t, cfg.RuleFor(10).tests(pelican.AstraModel))
	require.False(t, cfg.RuleFor(11).Enabled)
	cfg.Enabled = false
	require.False(t, cfg.RuleFor(10).Enabled, "master switch overrides enabled group")
}

func TestPelicanConfigRejectsInvalidCostSettings(t *testing.T) {
	for _, rule := range []PelicanRule{{Enabled: true, IntervalMinutes: 1, Models: pelican.Models()}, {Enabled: true, IntervalMinutes: 60, Models: []string{}}, {Enabled: true, IntervalMinutes: 60, Models: []string{"invalid model"}}} {
		require.ErrorIs(t, normalizePelicanConfig(&PelicanConfig{PelicanRule: rule}), ErrChannelMonitorV2InvalidConfig)
	}
	cfg := &PelicanConfig{PelicanRule: PelicanRule{Enabled: true, IntervalMinutes: 60, Models: pelican.Models()}, Groups: []PelicanGroupRule{{GroupID: 1}, {GroupID: 1}}}
	require.Error(t, normalizePelicanConfig(cfg))
}

func TestPelicanCustomRulesAndPrompt(t *testing.T) {
	text := "  Draw an SVG in a complete HTML document.  "
	cfg := &PelicanConfig{Prompt: &text, PelicanRule: PelicanRule{Enabled: true, IntervalMinutes: 60, Models: []string{"gpt-6.3-astra", "custom/visual-v2", "gpt-6.3-astra"}}, Groups: []PelicanGroupRule{{GroupID: 7, PelicanRule: PelicanRule{Enabled: false, IntervalMinutes: 120, Models: []string{"relay:demo"}}}}}
	require.NoError(t, normalizePelicanConfig(cfg))
	require.Equal(t, []string{"gpt-6.3-astra", "custom/visual-v2"}, cfg.RuleFor(6).Models)
	require.False(t, cfg.RuleFor(7).includes("gpt-6.3-astra"))
	require.True(t, cfg.RuleFor(7).includes("relay:demo"))
	require.False(t, cfg.RuleFor(7).tests("relay:demo"))
	require.Equal(t, "Draw an SVG in a complete HTML document.", cfg.promptText())
	require.NotEqual(t, pelican.PromptVersion, pelicanPromptVersion(cfg.promptText()))
	blank := "   "
	cfg.Prompt = &blank
	require.Error(t, normalizePelicanConfig(cfg))
	builtin := pelican.Prompt
	cfg.Prompt = &builtin
	require.NoError(t, normalizePelicanConfig(cfg))
	require.Nil(t, cfg.Prompt)
	require.Equal(t, pelican.Prompt, cfg.promptText())
	cfg.Models = []string{"a", "b", "c", "d", "e", "f", "g"}
	require.Error(t, normalizePelicanConfig(cfg))
}
