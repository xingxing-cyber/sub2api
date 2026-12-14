package service

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pelican"
	"github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/gin-gonic/gin"
	"github.com/lib/pq"
)

type PelicanDetails struct {
	StartedAt time.Time         `json:"started_at"`
	Attempts  []pelican.Attempt `json:"attempts"`
}

type PelicanRecord struct {
	Details   *PelicanDetails `json:"details,omitempty"`
	ID        int64           `json:"id"`
	Model     string          `json:"model"`
	CheckedAt time.Time       `json:"checked_at"`
	Status    string          `json:"status"`
	LatencyMs int             `json:"latency_ms"`
	SVG       string          `json:"svg,omitempty"`
	HTML      string          `json:"html,omitempty"`
}
type PelicanSummary struct {
	Model           string         `json:"model"`
	IntervalSeconds int            `json:"interval_seconds"`
	AutoEnabled     bool           `json:"auto_enabled"`
	Latest          *PelicanRecord `json:"latest"`
	Artwork         *PelicanRecord `json:"artwork"`
}

// tickPelican replaces only group-level candy checks. Explicitly enabled
// per-account diagnostics in the admin account page retain their own schedule.
func (s *ChannelMonitorIntelligence) tickPelican() {
	if s.db == nil || s.settings == nil || s.accountTest == nil || !s.settings.GetChannelMonitorRuntime(s.ctx).PassiveAggregationAllowed() {
		return
	}
	// Stop admitting work before the leader lease ends, leaving the last
	// admitted group its full round budget plus time to persist the result.
	const batchLimit = pelicanAdmissionWindow + pelicanStaleAfter
	ctx, cancel := context.WithTimeout(s.ctx, batchLimit)
	admission, stopAdmission := context.WithTimeout(ctx, pelicanAdmissionWindow)
	defer stopAdmission()
	defer cancel()
	cfg, err := s.v2.GetConfig(ctx)
	if err != nil || cfg == nil || !cfg.Enabled {
		return
	}
	enabled := false
	for _, p := range cfg.Platforms {
		if p.Platform == PlatformOpenAI && p.Enabled {
			enabled = true
		}
	}
	if !enabled {
		return
	}
	release, ok := tryAcquireSingletonLeaderLock(ctx, nil, s.db, "xingxing-pelican", s.owner, batchLimit+time.Minute)
	if !ok {
		return
	}
	defer release()
	groups, err := s.repo.ListGroups(ctx, cfg.GroupIDs)
	if err != nil {
		return
	}
	// Interrupted processes do not leave permanently running records.
	_, _ = s.db.ExecContext(ctx, `UPDATE xingxing_pelican_rounds SET status='incomplete' WHERE status='running' AND slot<=NOW()-$1::int*INTERVAL '1 second'`, int(pelicanStaleAfter.Seconds()))
	var wg sync.WaitGroup
	for _, group := range groups {
		rule := cfg.Pelican.RuleFor(group.ID)
		if !rule.Enabled {
			continue
		}
		for _, model := range rule.Models {
			current := s.waitPelicanSlot(admission)
			if current == nil {
				wg.Wait()
				return
			}
			wg.Add(1)
			go func(g IntelligenceGroup, model string) {
				defer wg.Done()
				defer s.releasePelicanSlot()
				s.runPelicanGroup(ctx, g, model, current)
			}(group, model)
		}
	}
	wg.Wait()
	err = s.prunePelicanHistory(ctx)
	if err != nil && ctx.Err() == nil {
		slog.Warn("pelican: retention failed", "error", err)
	}
}

// History shows five rounds. Keep one fallback artwork if all five are unsuccessful.
func (s *ChannelMonitorIntelligence) prunePelicanHistory(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM xingxing_pelican_rounds p USING (
 SELECT id,status,ROW_NUMBER() OVER w n, COUNT(*) FILTER (WHERE status='success') OVER w successes
 FROM xingxing_pelican_rounds WINDOW w AS (PARTITION BY group_id,model ORDER BY slot DESC,id DESC)
 ) old WHERE p.id=old.id AND old.n>$1 AND (old.status<>'success' OR old.successes>1)`, pelican.HistoryLimit)
	return err
}

func (s *ChannelMonitorIntelligence) runPelicanGroup(parent context.Context, group IntelligenceGroup, model string, cfg *ChannelMonitorV2Config) {
	if !cfg.allowsPelicanGroup(group.ID) {
		return
	}
	rule := cfg.Pelican.RuleFor(group.ID)
	if !rule.tests(model) || s.settings != nil && !s.settings.GetChannelMonitorRuntime(parent).PassiveAggregationAllowed() {
		return
	}
	prompt := cfg.Pelican.promptText()
	options := cfg.Pelican.options()
	interval := rule.interval()
	roundID, _, err := s.claimPelicanWithPrompt(parent, group.ID, model, time.Now().UTC(), false, interval, prompt)
	if err != nil {
		slog.Warn("pelican: claim failed", "group_id", group.ID, "error", err)
		return
	}
	if roundID == 0 {
		return
	}
	s.runPelicanClaimed(parent, group, model, roundID, prompt, options)
}

func (s *ChannelMonitorIntelligence) runPelicanClaimed(parent context.Context, group IntelligenceGroup, model string, roundID int64, prompt string, options pelicanOptions) {
	ctx, cancel := context.WithTimeout(parent, options.round)
	defer cancel()
	result := pelican.Result{Status: "incomplete", Attempts: []pelican.Attempt{}}
	// A round can stop before an account is selected. Store a category only,
	// without an account ID or the underlying error text.
	setupFailure := func(reason string) {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			reason = "round_timeout"
		} else if ctx.Err() != nil {
			reason = "interrupted"
		}
		result.Attempts = []pelican.Attempt{{Error: reason}}
	}
	defer func() {
		for _, attempt := range result.Attempts {
			if attempt.Error != "" && attempt.Error != "account_busy" && attempt.Error != "account_unavailable" {
				slog.Warn("pelican: account probe failed", "group_id", group.ID, "model", model, "account_id", attempt.AccountID, "reason", attempt.Error)
			}
		}
		slog.Info("pelican: round completed", "group_id", group.ID, "model", model, "status", result.Status, "attempts", len(result.Attempts))
		attempts, _ := json.Marshal(result.Attempts)
		saveCtx, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		_, err := s.db.ExecContext(saveCtx, `UPDATE xingxing_pelican_rounds SET status=$2,checked_at=NOW(),svg=$3,latency_ms=$4,attempts=$5,html=$6 WHERE id=$1`, roundID, result.Status, result.SVG, result.LatencyMs, string(attempts), result.HTML)
		if err != nil {
			slog.Warn("pelican: save failed", "group_id", group.ID, "error", err)
		} else if err := s.prunePelicanHistory(saveCtx); err != nil {
			slog.Warn("pelican: retention failed", "error", err)
		}
	}()
	accounts, err := s.accountTest.accountRepo.ListSchedulableByGroupIDAndPlatform(ctx, group.ID, PlatformOpenAI)
	if err != nil {
		setupFailure("account_list_failed")
		return
	}
	ids := make([]int64, 0, len(accounts))
	for i := range accounts {
		if pelicanAccountInGroup(&accounts[i], group.ID, model) {
			ids = append(ids, accounts[i].ID)
		}
	}
	if len(ids) == 0 {
		result.Status = "unavailable"
		return
	}
	credential, err := s.resolveKey(ctx, group)
	if err != nil {
		setupFailure("probe_config_failed")
		return
	}
	key, err := s.keys.apiKeyRepo.GetByKey(ctx, credential)
	if err != nil || key == nil || key.GroupID == nil || *key.GroupID != group.ID {
		setupFailure("probe_config_failed")
		return
	}
	result = pelican.RunWithTimeout(ctx, ids, options.attempt, func(attempt context.Context, id int64) (string, error) {
		account, err := s.accountTest.accountRepo.GetByID(attempt, id)
		if err != nil || !pelicanAccountInGroup(account, group.ID, model) {
			return "", pelican.ErrSkipped
		}
		gateway := s.accountTest.openaiGatewayService
		if gateway == nil {
			return "", pelican.ErrSkipped
		}
		account = gateway.recheckSelectedOpenAIAccountFromDB(attempt, account, &group.ID, PlatformOpenAI, model, false, "")
		if !pelicanAccountInGroup(account, group.ID, model) {
			return "", pelican.ErrSkipped
		}
		if gateway.concurrencyService != nil {
			slot, err := gateway.concurrencyService.AcquireAccountSlot(attempt, account.ID, account.Concurrency)
			if err != nil {
				return "", pelican.Failure("slot_failed")
			}
			if slot == nil || !slot.Acquired {
				return "", pelican.ErrAccountBusy
			}
			defer slot.ReleaseFunc()
		}
		return s.pelicanAccountRequest(attempt, account, key, model, prompt, options.effort)
	})
}

// slot stores the actual start time, not a wall-clock hour boundary. The
// transaction-scoped lock also protects concurrent claims and process restarts.
func (s *ChannelMonitorIntelligence) claimPelicanRound(ctx context.Context, groupID int64, model string, now time.Time) (int64, error) {
	id, _, err := s.claimPelicanRoundMode(ctx, groupID, model, now, false)
	return id, err
}

func (s *ChannelMonitorIntelligence) claimPelicanRoundMode(ctx context.Context, groupID int64, model string, now time.Time, manual bool, intervals ...time.Duration) (int64, bool, error) {
	interval := pelican.Interval
	if len(intervals) > 0 {
		interval = intervals[0]
	}
	return s.claimPelicanWithPrompt(ctx, groupID, model, now, manual, interval, pelican.Prompt)
}

// Editing a prompt does not reset the rolling interval of an existing HTML test.
func (s *ChannelMonitorIntelligence) claimPelicanWithPrompt(ctx context.Context, groupID int64, model string, now time.Time, manual bool, interval time.Duration, prompt string) (int64, bool, error) {
	if !pelican.SupportsModel(model) {
		return 0, false, errors.New("unsupported pelican model")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()
	var locked bool
	err = tx.QueryRowContext(ctx, `SELECT pg_try_advisory_xact_lock($1)`, hashAdvisoryLockID(fmt.Sprintf("pelican-group-%d-%s", groupID, model))).Scan(&locked)
	if err != nil || !locked {
		if manual && err == nil {
			err = ErrPelicanBusy
		}
		return 0, false, err
	}
	var id int64
	if manual {
		err = tx.QueryRowContext(ctx, `SELECT id FROM xingxing_pelican_rounds WHERE group_id=$1 AND model=$2 AND status='running' AND slot>$3::timestamptz-$4::int*INTERVAL '1 second' ORDER BY slot DESC LIMIT 1`, groupID, model, now, int(pelicanStaleAfter.Seconds())).Scan(&id)
		if err == nil {
			return id, false, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return 0, false, err
		}
		var recent bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM xingxing_pelican_rounds WHERE group_id=$1 AND model=$2 AND slot>$3::timestamptz-INTERVAL '10 seconds')`, groupID, model, now).Scan(&recent)
		if err != nil {
			return 0, false, err
		}
		if recent {
			return 0, false, ErrPelicanCooldown
		}
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO xingxing_pelican_rounds(group_id,slot,checked_at,status,model,prompt_version)
	 SELECT $1,$2,$2,'running',$3,$4 WHERE NOT EXISTS (
	 SELECT 1 FROM xingxing_pelican_rounds WHERE group_id=$1 AND model=$3 AND (
	 (status='running' AND slot>$2::timestamptz-$7::int*INTERVAL '1 second') OR
	 (NOT $5 AND prompt_version>=3 AND slot>$2::timestamptz-($6*INTERVAL '1 second')))
	 ) ON CONFLICT(group_id,model,slot) DO NOTHING RETURNING id`, groupID, now, model, pelicanPromptVersion(prompt), manual, interval.Seconds(), int(pelicanStaleAfter.Seconds())).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return id, true, tx.Commit()
}

func pelicanAccountInGroup(a *Account, groupID int64, model string) bool {
	if a == nil || !pelican.SupportsModel(model) || a.Platform != PlatformOpenAI || !a.IsSchedulable() || !a.IsModelSupported(model) {
		return false
	}
	for _, id := range a.GroupIDs {
		if id == groupID {
			return true
		}
	}
	return false
}

type pelicanResponseWriter struct {
	*httptest.ResponseRecorder
	limit    int
	exceeded bool
}

func (w *pelicanResponseWriter) Write(p []byte) (int, error) {
	if w.Body.Len()+len(p) > w.limit {
		w.exceeded = true
		return 0, errors.New("pelican response too large")
	}
	return w.ResponseRecorder.Write(p)
}
func (w *pelicanResponseWriter) WriteString(p string) (int, error) { return w.Write([]byte(p)) }

func (s *ChannelMonitorIntelligence) pelicanAccountRequest(ctx context.Context, a *Account, key *APIKey, model, prompt, effort string) (string, error) {
	ctx = httputil.WithStrictUpstreamDeadline(ctx)
	body, _ := json.Marshal(map[string]any{"model": model, "input": prompt, "reasoning": map[string]string{"effort": effort}, "max_output_tokens": 8000, "stream": true, "store": false, "tools": []any{}, "tool_choice": "none"})
	w := &pelicanResponseWriter{ResponseRecorder: httptest.NewRecorder(), limit: pelican.MaxStreamBytes}
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(body)).WithContext(ctx)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("Accept", "text/event-stream")
	c.Request.Header.Set("User-Agent", "sub2api-pelican-probe/1.0")
	c.Set("api_key", key)
	// Direct internal forwarding pins the selected account. It never charges an
	// unrelated user's wallet, retries a different group, or exposes credentials.
	_, err := s.accountTest.openaiGatewayService.Forward(ctx, c, a, body)
	if w.exceeded {
		return "", pelican.Failure("response_stream_too_large")
	}
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || ctx.Err() != nil {
			return "", pelican.Failure("request_timeout")
		}
		var failover *UpstreamFailoverError
		if errors.As(err, &failover) && failover.StatusCode >= 400 && failover.StatusCode <= 599 {
			return "", pelican.Failure(fmt.Sprintf("upstream_http_%d", failover.StatusCode))
		}
		if w.Code >= 400 && w.Code <= 599 {
			return "", pelican.Failure(fmt.Sprintf("upstream_http_%d", w.Code))
		}
		return "", pelican.Failure("upstream_request_failed")
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if w.Code < 200 || w.Code >= 300 {
		return "", pelican.Failure(fmt.Sprintf("upstream_http_%d", w.Code))
	}
	raw, err := io.ReadAll(io.LimitReader(w.Body, pelican.MaxStreamBytes+1))
	if err != nil {
		return "", err
	}
	// Some compatible upstreams ignore stream=true and return completed JSON.
	// The usual path receives SSE throughout generation, then publishes once.
	var text string
	if strings.Contains(w.Header().Get("Content-Type"), "text/event-stream") || !json.Valid(raw) {
		text, err = pelican.StreamText(raw)
	} else {
		text, err = pelican.ResponseText(raw)
	}
	if err != nil {
		var failure pelican.Failure
		if errors.As(err, &failure) {
			return "", failure
		}
		if strings.Contains(err.Error(), "response incomplete") {
			return "", pelican.Failure("response_incomplete")
		}
		if strings.Contains(err.Error(), "empty artwork") {
			return "", pelican.Failure("response_empty_artwork")
		}
		return "", pelican.Failure("response_invalid_json")
	}
	return text, nil
}

func (s *ChannelMonitorIntelligence) attachPelican(ctx context.Context, m *ChannelMonitorV2Matrix) error {
	if m == nil || s.db == nil {
		return nil
	}
	ids := []int64{}
	seen := map[int64]bool{}
	for idx, r := range m.Items {
		if r.Platform == PlatformOpenAI && r.GroupID != nil {
			m.Items[idx].Pelican, m.Items[idx].PelicanModels = nil, nil
			if seen[*r.GroupID] {
				continue
			}
			seen[*r.GroupID] = true
			ids = append(ids, *r.GroupID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	var cfg *ChannelMonitorV2Config
	if s.v2 != nil {
		var err error
		cfg, err = s.v2.GetConfig(ctx)
		if err != nil {
			return err
		}
	}
	var settings *PelicanConfig
	if cfg != nil {
		settings = cfg.Pelican
	}
	// Supply pairs, not the Cartesian product of all models and groups.
	var groupIDs []int64
	var models []string
	for _, id := range ids {
		for _, model := range settings.RuleFor(id).Models {
			groupIDs = append(groupIDs, id)
			models = append(models, model)
		}
	}
	if len(models) == 0 {
		return nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT g.id,m.model,p.id,p.checked_at,p.status,p.latency_ms,a.id,a.checked_at,a.svg,a.latency_ms,a.html
	 FROM unnest($1::bigint[], $2::text[]) WITH ORDINALITY m(group_id,model,position) JOIN groups g ON g.id=m.group_id
	 LEFT JOIN LATERAL (SELECT id,checked_at,status,latency_ms FROM xingxing_pelican_rounds WHERE group_id=g.id AND model=m.model ORDER BY slot DESC LIMIT 1) p ON TRUE
	 LEFT JOIN LATERAL (SELECT id,checked_at,svg,latency_ms,html FROM xingxing_pelican_rounds WHERE group_id=g.id AND model=m.model AND status='success' ORDER BY slot DESC LIMIT 1) a ON TRUE
	 ORDER BY g.id,m.position`, pq.Array(groupIDs), pq.Array(models))
	if err != nil {
		return err
	}
	defer rows.Close()
	summaries := map[int64][]*PelicanSummary{}
	for rows.Next() {
		var groupID int64
		var model string
		var id, latency, aid, alatency sql.NullInt64
		var at, aat sql.NullTime
		var status, svg, html sql.NullString
		if err := rows.Scan(&groupID, &model, &id, &at, &status, &latency, &aid, &aat, &svg, &alatency, &html); err != nil {
			return err
		}
		rule := settings.RuleFor(groupID)
		v := &PelicanSummary{Model: model, IntervalSeconds: int(rule.interval().Seconds()), AutoEnabled: rule.tests(model)}
		if id.Valid {
			v.Latest = &PelicanRecord{ID: id.Int64, Model: model, CheckedAt: at.Time, Status: status.String, LatencyMs: int(latency.Int64)}
			if v.Latest.Status == "running" && time.Since(at.Time) > pelicanStaleAfter {
				v.Latest.Status = "incomplete"
			}
		}
		if aid.Valid {
			v.Artwork = &PelicanRecord{ID: aid.Int64, Model: model, CheckedAt: aat.Time, Status: "success", SVG: svg.String, HTML: html.String, LatencyMs: int(alatency.Int64)}
		}
		summaries[groupID] = append(summaries[groupID], v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range m.Items {
		if m.Items[i].Platform == PlatformOpenAI && m.Items[i].GroupID != nil {
			m.Items[i].Pelican = nil
			m.Items[i].PelicanModels = summaries[*m.Items[i].GroupID]
			if len(m.Items[i].PelicanModels) > 0 {
				// Keep the single-model field for existing consumers.
				m.Items[i].Pelican = m.Items[i].PelicanModels[0]
			}
		}
	}
	return nil
}

func (s *ChannelMonitorV2Service) PelicanHistory(ctx context.Context, groupID int64, filter ChannelMonitorV2Filter, model string) ([]PelicanRecord, error) {
	return s.pelicanHistory(ctx, groupID, filter, model, false)
}

func (s *ChannelMonitorV2Service) AdminPelicanHistory(ctx context.Context, groupID int64, filter ChannelMonitorV2Filter, model string) ([]PelicanRecord, error) {
	return s.pelicanHistory(ctx, groupID, filter, model, true)
}

func (s *ChannelMonitorV2Service) pelicanHistory(ctx context.Context, groupID int64, filter ChannelMonitorV2Filter, model string, admin bool) ([]PelicanRecord, error) {
	cfg, err := s.getEnabledConfig(ctx)
	if err != nil {
		return nil, err
	}
	rule := cfg.Pelican.RuleFor(groupID)
	if model == "" && len(rule.Models) > 0 {
		model = rule.Models[0]
	}
	if !pelican.SupportsModel(model) || !rule.includes(model) {
		return nil, errors.New("unsupported pelican model")
	}
	allowed := !filter.RestrictGroups
	for _, id := range filter.AllowedGroupIDs {
		if id == groupID {
			allowed = true
		}
	}
	configured := len(cfg.GroupIDs) == 0
	for _, id := range cfg.GroupIDs {
		if id == groupID {
			configured = true
		}
	}
	if !allowed || !configured || s.intelligence == nil || s.intelligence.db == nil {
		return nil, errors.New("pelican group unavailable")
	}
	rows, err := s.intelligence.db.QueryContext(ctx, `SELECT p.id,p.model,p.checked_at,p.status,p.latency_ms,p.svg,p.html,p.slot,CASE WHEN $4 THEN p.attempts END FROM xingxing_pelican_rounds p JOIN groups g ON g.id=p.group_id WHERE p.group_id=$1 AND p.model=$2 AND g.deleted_at IS NULL AND g.platform='openai' AND g.status='active' ORDER BY p.slot DESC,p.id DESC LIMIT $3`, groupID, model, pelican.HistoryLimit, admin)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PelicanRecord{}
	for rows.Next() {
		var p PelicanRecord
		var started time.Time
		var attempts []byte
		if err := rows.Scan(&p.ID, &p.Model, &p.CheckedAt, &p.Status, &p.LatencyMs, &p.SVG, &p.HTML, &started, &attempts); err != nil {
			return nil, err
		}
		if admin {
			details := &PelicanDetails{StartedAt: started}
			if err := json.Unmarshal(attempts, &details.Attempts); err != nil || details.Attempts == nil {
				details.Attempts = []pelican.Attempt{}
			}
			p.Details = details
		}
		if p.Status == "running" && time.Since(started) > pelicanStaleAfter {
			p.Status = "incomplete"
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
