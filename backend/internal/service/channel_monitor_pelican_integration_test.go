//go:build integration

package service

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pelican"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

type pelicanIntegrationRepo struct{ ChannelMonitorV2Repository }

func (pelicanIntegrationRepo) GetConfig(context.Context) (*ChannelMonitorV2Config, error) {
	return &ChannelMonitorV2Config{Enabled: true, GroupIDs: []int64{1}, Pelican: &PelicanConfig{PelicanRule: PelicanRule{Enabled: true, IntervalMinutes: 60, Models: pelican.Models()}}}, nil
}

func TestPelicanPostgresHistoryScopeAndPreviousArtwork(t *testing.T) {
	dsn := os.Getenv("PELICAN_TEST_DSN")
	if dsn == "" {
		t.Skip("set PELICAN_TEST_DSN to an isolated test PostgreSQL")
	}
	root, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer root.Close()
	schema := fmt.Sprintf("pelican_%d", time.Now().UnixNano())
	_, err = root.Exec(`CREATE SCHEMA ` + schema)
	require.NoError(t, err)
	defer root.Exec(`DROP SCHEMA ` + schema + ` CASCADE`)
	db, err := sql.Open("postgres", dsn+"&search_path="+schema)
	require.NoError(t, err)
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE groups(id BIGINT PRIMARY KEY,name TEXT,platform TEXT,status TEXT,deleted_at TIMESTAMPTZ);INSERT INTO groups VALUES(1,'example','openai','active',NULL),(2,'private','openai','active',NULL);`)
	require.NoError(t, err)
	migration, err := os.ReadFile("../../migrations/257_xingxing_pelican.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO xingxing_pelican_rounds(group_id,slot,checked_at,status,svg,attempts) VALUES
	 (1,date_trunc('hour',NOW())-INTERVAL '1 hour',NOW()-INTERVAL '1 hour','success','<svg><circle r="1"/></svg>','[{"account_id":999,"error":"private"}]'),
	 (1,date_trunc('hour',NOW()),NOW(),'failed','','[]');`)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO xingxing_pelican_rounds(group_id,slot,status) VALUES(1,date_trunc('hour',NOW()),'running')`)
	require.Error(t, err, "hourly deduplication must survive concurrency/restarts")
	migration, err = os.ReadFile("../../migrations/259_xingxing_pelican_models.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err, "model migration must be idempotent")
	_, err = db.Exec(`INSERT INTO xingxing_pelican_rounds(group_id,model,slot,status,svg) VALUES(1,'gpt-6.2-astra',date_trunc('hour',NOW()),'success','<svg><circle r="2"/></svg>')`)
	require.NoError(t, err, "Astra can run in the same group and hour as Sol")
	migration, err = os.ReadFile("../../migrations/260_xingxing_pelican_html.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err, "HTML migration must be idempotent")
	s := &ChannelMonitorIntelligence{db: db, v2: pelicanIntegrationRepo{}}
	id := int64(1)
	m := &ChannelMonitorV2Matrix{Items: []ChannelMonitorV2MatrixRow{{Platform: PlatformOpenAI, GroupID: &id}}}
	require.NoError(t, s.attachPelican(context.Background(), m))
	require.Equal(t, "failed", m.Items[0].Pelican.Latest.Status)
	require.Equal(t, "success", m.Items[0].Pelican.Artwork.Status)
	require.NotEmpty(t, m.Items[0].Pelican.Artwork.SVG)
	require.Len(t, m.Items[0].PelicanModels, 2)
	require.Equal(t, pelican.AstraModel, m.Items[0].PelicanModels[1].Model)
	require.Equal(t, "success", m.Items[0].PelicanModels[1].Latest.Status)
	require.Contains(t, m.Items[0].PelicanModels[1].Artwork.SVG, `r="2"`)
	v := NewChannelMonitorV2Service(pelicanIntegrationRepo{})
	v.intelligence = s
	filter := ChannelMonitorV2Filter{RestrictGroups: true, AllowedGroupIDs: []int64{1}}
	history, err := v.PelicanHistory(context.Background(), 1, filter, pelican.Model)
	require.NoError(t, err)
	require.Len(t, history, 2)
	require.Nil(t, history[1].Details)
	admin, err := v.AdminPelicanHistory(context.Background(), 1, ChannelMonitorV2Filter{}, pelican.Model)
	require.NoError(t, err)
	require.NotNil(t, admin[1].Details)
	require.Equal(t, int64(999), admin[1].Details.Attempts[0].AccountID)
	require.False(t, admin[1].Details.StartedAt.IsZero())
	for _, record := range history {
		require.Equal(t, pelican.Model, record.Model, "old records must remain associated with Sol")
	}
	astraHistory, err := v.PelicanHistory(context.Background(), 1, filter, pelican.AstraModel)
	require.NoError(t, err)
	require.Len(t, astraHistory, 1)
	require.Equal(t, pelican.AstraModel, astraHistory[0].Model)
	_, err = v.PelicanHistory(context.Background(), 1, filter, "unsupported")
	require.Error(t, err)
	_, err = v.PelicanHistory(context.Background(), 2, filter, pelican.AstraModel)
	require.Error(t, err)
	_, err = v.PelicanHistory(context.Background(), 1, ChannelMonitorV2Filter{RestrictGroups: true}, pelican.Model)
	require.Error(t, err)
	_, err = db.Exec(`INSERT INTO xingxing_pelican_rounds(group_id,slot,status) SELECT 1,date_trunc('hour',NOW())-i*INTERVAL '1 hour','failed' FROM generate_series(2,30) i`)
	require.NoError(t, err)
	history, err = v.PelicanHistory(context.Background(), 1, filter, pelican.Model)
	require.NoError(t, err)
	require.Len(t, history, 5)
	require.NoError(t, s.prunePelicanHistory(context.Background()))
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM xingxing_pelican_rounds WHERE group_id=1 AND model=$1`, pelican.Model).Scan(&count))
	require.Equal(t, 5, count)
	// Retention is separate for each model; pruning Sol must not delete Astra.
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM xingxing_pelican_rounds WHERE group_id=1 AND model=$1`, pelican.AstraModel).Scan(&count))
	require.Equal(t, 1, count)

	// A group enabled at 15:37 must not run again at the 16:00 boundary.
	start := time.Date(2026, 12, 1, 15, 37, 0, 0, time.UTC)
	_, err = db.Exec(`INSERT INTO xingxing_pelican_rounds(group_id,model,slot,status,prompt_version) VALUES(2,$1,$2,'success',1)`, pelican.Model, start.Add(-time.Minute))
	require.NoError(t, err)
	claimed, err := s.claimPelicanRound(context.Background(), 2, pelican.Model, start)
	require.NoError(t, err)
	require.NotZero(t, claimed)
	for _, at := range []time.Time{start.Add(23 * time.Minute), start.Add(time.Hour - time.Millisecond)} {
		again, err := s.claimPelicanRound(context.Background(), 2, pelican.Model, at)
		require.NoError(t, err)
		require.Zero(t, again, "restart or clock-hour boundary must not duplicate the probe")
	}
	astraClaim, err := s.claimPelicanRound(context.Background(), 2, pelican.AstraModel, start.Add(10*time.Minute))
	require.NoError(t, err)
	require.NotZero(t, astraClaim, "Sol's clock must not delay Astra's first probe")
	astraClaim, err = s.claimPelicanRound(context.Background(), 2, pelican.AstraModel, start.Add(time.Hour))
	require.NoError(t, err)
	require.Zero(t, astraClaim, "Astra keeps its own rolling-hour clock")
	var wg sync.WaitGroup
	claims := make(chan int64, 8)
	claimErrors := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id, err := s.claimPelicanRound(context.Background(), 2, pelican.Model, start.Add(time.Hour))
			claims <- id
			claimErrors <- err
		}()
	}
	wg.Wait()
	close(claims)
	close(claimErrors)
	for err := range claimErrors {
		require.NoError(t, err)
	}
	winners := 0
	for id := range claims {
		if id != 0 {
			winners++
		}
	}
	require.Equal(t, 1, winners, "only one concurrent worker may claim the next rolling hour")
	_, err = db.Exec(`INSERT INTO xingxing_pelican_rounds(group_id,model,slot,status,html,prompt_version) VALUES(1,$1,NOW()+INTERVAL '1 minute','success',$2,$3)`, pelican.Model, `<html><body><svg><circle r="5"/></svg></body></html>`, pelican.PromptVersion)
	require.NoError(t, err)
	require.NoError(t, s.attachPelican(context.Background(), m))
	require.NotEmpty(t, m.Items[0].Pelican.Artwork.HTML)
	require.Empty(t, m.Items[0].Pelican.Artwork.SVG)
	history, err = v.PelicanHistory(context.Background(), 1, filter, pelican.Model)
	require.NoError(t, err)
	require.NotEmpty(t, history[0].HTML)
	_, err = db.Exec(`INSERT INTO xingxing_pelican_rounds(group_id,model,slot,status) SELECT 1,$1,NOW()+i*INTERVAL '1 minute','failed' FROM generate_series(2,7)i`, pelican.Model)
	require.NoError(t, err)
	require.NoError(t, s.prunePelicanHistory(context.Background()))
	history, err = v.PelicanHistory(context.Background(), 1, filter, pelican.Model)
	require.NoError(t, err)
	require.Len(t, history, 5)
	for _, record := range history {
		require.Equal(t, "failed", record.Status)
	}
	s.v2 = pelicanIntegrationRepoWithConfig{config: &ChannelMonitorV2Config{Pelican: &PelicanConfig{PelicanRule: PelicanRule{Enabled: false, IntervalMinutes: 240, Models: pelican.Models()}}}}
	require.NoError(t, s.attachPelican(context.Background(), m))
	require.Equal(t, 14400, m.Items[0].Pelican.IntervalSeconds)
	require.False(t, m.Items[0].Pelican.AutoEnabled)
	require.NotEmpty(t, m.Items[0].Pelican.Artwork.HTML, "pausing must retain historical artwork")

	s.v2 = pelicanIntegrationRepoWithConfig{config: &ChannelMonitorV2Config{Pelican: &PelicanConfig{PelicanRule: PelicanRule{Enabled: true, IntervalMinutes: 60, Models: []string{"gpt-6.3-astra"}}}}}
	require.NoError(t, s.attachPelican(context.Background(), m))
	require.Len(t, m.Items[0].PelicanModels, 1)
	require.Equal(t, "gpt-6.3-astra", m.Items[0].Pelican.Model)
	require.Nil(t, m.Items[0].Pelican.Artwork)
	s.v2 = pelicanIntegrationRepo{}
	require.NoError(t, s.attachPelican(context.Background(), m))
	require.NotEmpty(t, m.Items[0].Pelican.Artwork.HTML)

	// Manual runs bypass the hourly delay, but reuse active rounds and enforce
	// a short cooldown. They also reset the next automatic hour.
	_, err = db.Exec(`UPDATE xingxing_pelican_rounds SET status='success' WHERE group_id=2`)
	require.NoError(t, err)
	manualTime := start.Add(80 * time.Minute)
	manualID, started, err := s.claimPelicanRoundMode(context.Background(), 2, pelican.Model, manualTime, true)
	require.NoError(t, err)
	require.True(t, started)
	require.NotZero(t, manualID)
	// Configurable intervals use persisted starts rather than clock boundaries.
	longStart := manualTime.Add(24 * time.Hour)
	longID, started, err := s.claimPelicanRoundMode(context.Background(), 2, pelican.AstraModel, longStart, false, 4*time.Hour)
	require.NoError(t, err)
	require.True(t, started)
	_, err = db.Exec(`UPDATE xingxing_pelican_rounds SET status='success' WHERE id=$1`, longID)
	require.NoError(t, err)
	tooSoon, _, err := s.claimPelicanRoundMode(context.Background(), 2, pelican.AstraModel, longStart.Add(3*time.Hour), false, 4*time.Hour)
	require.NoError(t, err)
	require.Zero(t, tooSoon)
	next, _, err := s.claimPelicanRoundMode(context.Background(), 2, pelican.AstraModel, longStart.Add(4*time.Hour), false, 4*time.Hour)
	require.NoError(t, err)
	require.NotZero(t, next)
	reused, started, err := s.claimPelicanRoundMode(context.Background(), 2, pelican.Model, manualTime.Add(time.Second), true)
	require.NoError(t, err)
	require.False(t, started)
	require.Equal(t, manualID, reused)
	auto, err := s.claimPelicanRound(context.Background(), 2, pelican.Model, manualTime.Add(20*time.Minute))
	require.NoError(t, err)
	require.Zero(t, auto)
	_, err = db.Exec(`UPDATE xingxing_pelican_rounds SET status='success' WHERE id=$1`, manualID)
	require.NoError(t, err)
	_, _, err = s.claimPelicanRoundMode(context.Background(), 2, pelican.Model, manualTime.Add(5*time.Second), true)
	require.ErrorIs(t, err, ErrPelicanCooldown)
	manualID, started, err = s.claimPelicanRoundMode(context.Background(), 2, pelican.Model, manualTime.Add(11*time.Second), true)
	require.NoError(t, err)
	require.True(t, started)
	require.NotZero(t, manualID)
}

type pelicanIntegrationRepoWithConfig struct {
	ChannelMonitorV2Repository
	config *ChannelMonitorV2Config
}

func (r pelicanIntegrationRepoWithConfig) GetConfig(context.Context) (*ChannelMonitorV2Config, error) {
	return r.config, nil
}
