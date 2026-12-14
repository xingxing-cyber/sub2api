package service

import (
	"context"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pelican"
)

var ErrPelicanBusy = errors.New("pelican probe busy")
var ErrPelicanCooldown = errors.New("pelican probe cooldown")

type PelicanRun struct {
	RoundID     int64  `json:"round_id"`
	Model       string `json:"model"`
	Started     bool   `json:"started"`
	PollSeconds int    `json:"poll_seconds"`
}

// Guard both automatic and manual runs with the same counter. Lowering
// the limit leaves active probes alone and blocks new ones until a slot frees.
// Caller holds pelicanRunMu.
func (s *ChannelMonitorIntelligence) takePelicanSlot(limit int) bool {
	if s.pelicanStopping || s.pelicanActive >= limit {
		return false
	}
	s.pelicanActive++
	return true
}

func (s *ChannelMonitorIntelligence) releasePelicanSlot() {
	s.pelicanRunMu.Lock()
	defer s.pelicanRunMu.Unlock()
	s.pelicanActive--
	if s.pelicanReleased != nil {
		close(s.pelicanReleased)
		s.pelicanReleased = nil
	}
}

// Re-read the settings when admitting each job, including after a queued
// job wakes up. Pass that same snapshot to the worker.
func (s *ChannelMonitorIntelligence) waitPelicanSlot(ctx context.Context) *ChannelMonitorV2Config {
	for ctx.Err() == nil {
		cfg, err := s.v2.GetConfig(ctx)
		if err != nil || cfg == nil || !cfg.Enabled || cfg.Pelican == nil || !cfg.Pelican.Enabled || ctx.Err() != nil {
			return nil
		}
		s.pelicanRunMu.Lock()
		if s.takePelicanSlot(cfg.Pelican.options().concurrency) {
			s.pelicanRunMu.Unlock()
			return cfg
		}
		if s.pelicanReleased == nil {
			s.pelicanReleased = make(chan struct{})
		}
		ready := s.pelicanReleased
		s.pelicanRunMu.Unlock()
		select {
		case <-ctx.Done():
			return nil
		case <-ready:
		}
	}
	return nil
}

// Called only by the admin POST route. Claim is persisted before replying, so
// refreshes, retries and the hourly worker see the same in-progress round.
func (s *ChannelMonitorV2Service) RunPelicanNow(ctx context.Context, groupID int64, model string) (*PelicanRun, error) {
	if !pelican.SupportsModel(model) {
		return nil, errors.New("unsupported pelican model")
	}
	cfg, err := s.getEnabledConfig(ctx)
	if err != nil {
		return nil, err
	}
	i := s.intelligence
	if i == nil || i.db == nil || i.repo == nil || i.accountTest == nil || i.settings == nil || i.ctx == nil || !i.settings.GetChannelMonitorRuntime(ctx).PassiveAggregationAllowed() {
		return nil, ErrChannelMonitorDisabled
	}
	enabled := false
	for _, p := range cfg.Platforms {
		if p.Platform == PlatformOpenAI && p.Enabled {
			enabled = true
		}
	}
	configured := len(cfg.GroupIDs) == 0
	for _, id := range cfg.GroupIDs {
		if id == groupID {
			configured = true
		}
	}
	if !enabled || !configured || !cfg.Pelican.RuleFor(groupID).includes(model) {
		return nil, ErrChannelMonitorDisabled
	}
	groups, err := i.repo.ListGroups(ctx, []int64{groupID})
	if err != nil {
		return nil, err
	}
	var group *IntelligenceGroup
	for index := range groups {
		if groups[index].ID == groupID {
			group = &groups[index]
			break
		}
	}
	if group == nil {
		return nil, errors.New("pelican group unavailable")
	}
	options := cfg.Pelican.options()
	i.pelicanRunMu.Lock()
	if i.ctx.Err() != nil || !i.takePelicanSlot(options.concurrency) {
		i.pelicanRunMu.Unlock()
		return nil, ErrPelicanBusy
	}
	i.wg.Add(1)
	i.pelicanRunMu.Unlock()
	claimCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	prompt := cfg.Pelican.promptText()
	id, started, err := i.claimPelicanWithPrompt(claimCtx, groupID, model, time.Now().UTC(), true, pelican.Interval, prompt)
	cancel()
	if err != nil || !started {
		i.releasePelicanSlot()
		i.wg.Done()
		if err != nil {
			return nil, err
		}
		if id == 0 {
			return nil, ErrPelicanBusy
		}
		return &PelicanRun{RoundID: id, Model: model, PollSeconds: int(pelicanStaleAfter.Seconds())}, nil
	}
	go func(g IntelligenceGroup) {
		defer i.wg.Done()
		defer i.releasePelicanSlot()
		i.runPelicanClaimed(i.ctx, g, model, id, prompt, options)
	}(*group)
	return &PelicanRun{RoundID: id, Model: model, Started: true, PollSeconds: int((options.round + time.Minute).Seconds())}, nil
}
