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
	RoundID int64  `json:"round_id"`
	Model   string `json:"model"`
	Started bool   `json:"started"`
}

func (s *ChannelMonitorIntelligence) pelicanSemaphore() chan struct{} {
	s.pelicanSlotsOnce.Do(func() { s.pelicanSlots = make(chan struct{}, 4) })
	return s.pelicanSlots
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
	i.pelicanRunMu.Lock()
	defer i.pelicanRunMu.Unlock()
	if i.pelicanStopping || i.ctx.Err() != nil {
		return nil, ErrPelicanBusy
	}
	sem := i.pelicanSemaphore()
	select {
	case sem <- struct{}{}:
	default:
		return nil, ErrPelicanBusy
	}
	claimCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	prompt := cfg.Pelican.promptText()
	id, started, err := i.claimPelicanWithPrompt(claimCtx, groupID, model, time.Now().UTC(), true, pelican.Interval, prompt)
	cancel()
	if err != nil || !started {
		<-sem
		if err != nil {
			return nil, err
		}
		if id == 0 {
			return nil, ErrPelicanBusy
		}
		return &PelicanRun{RoundID: id, Model: model}, nil
	}
	i.wg.Add(1)
	go func(g IntelligenceGroup) {
		defer i.wg.Done()
		defer func() { <-sem }()
		i.runPelicanClaimed(i.ctx, g, model, id, prompt)
	}(*group)
	return &PelicanRun{RoundID: id, Model: model, Started: true}, nil
}
