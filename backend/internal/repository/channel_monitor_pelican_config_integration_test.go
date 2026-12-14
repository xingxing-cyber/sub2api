//go:build integration

package repository

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestPelicanPostgresConfigPersistence(t *testing.T) {
	// A fresh process has no repository instance or in-memory config from the
	// writer. Read the saved settings through a new connection after restart.
	if restartDSN := os.Getenv("PELICAN_RESTART_TEST_DSN"); restartDSN != "" {
		db, err := sql.Open("postgres", restartDSN)
		require.NoError(t, err)
		defer db.Close()
		cfg, err := (&channelMonitorV2Repository{db: db}).GetConfig(context.Background())
		require.NoError(t, err)
		require.NotNil(t, cfg.Pelican)
		require.True(t, cfg.Pelican.Enabled)
		require.NotNil(t, cfg.Pelican.Prompt)
		require.Equal(t, "Custom standalone HTML with SVG", *cfg.Pelican.Prompt)
		require.Equal(t, 240, cfg.Pelican.IntervalMinutes)
		require.Equal(t, 7, *cfg.Pelican.AttemptMinutes)
		require.Equal(t, 20, *cfg.Pelican.RoundMinutes)
		require.Equal(t, 2, *cfg.Pelican.MaxConcurrency)
		require.Equal(t, "medium", cfg.Pelican.ReasoningEffort)
		require.Equal(t, []string{"gpt-6.3-astra", "relay/custom"}, cfg.Pelican.Models)
		require.Len(t, cfg.Pelican.Groups, 1)
		require.Equal(t, int64(9), cfg.Pelican.Groups[0].GroupID)
		require.False(t, cfg.Pelican.Groups[0].Enabled)
		require.Equal(t, 720, cfg.Pelican.Groups[0].IntervalMinutes)
		require.Equal(t, []string{"gpt-6.2-astra"}, cfg.Pelican.Groups[0].Models)
		return
	}
	dsn := os.Getenv("PELICAN_TEST_DSN")
	if dsn == "" {
		t.Skip("isolated PostgreSQL required")
	}
	root, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer root.Close()
	schema := fmt.Sprintf("pelican_config_%d", time.Now().UnixNano())
	_, err = root.Exec(`CREATE SCHEMA ` + schema)
	require.NoError(t, err)
	defer root.Exec(`DROP SCHEMA ` + schema + ` CASCADE`)
	db, err := sql.Open("postgres", dsn+"&search_path="+schema)
	require.NoError(t, err)
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE channel_monitor_v2_config(id INT PRIMARY KEY,version INT,enabled BOOL,refresh_interval_seconds INT,platforms JSONB,group_ids BIGINT[],ignored_error_categories TEXT[],health_thresholds JSONB,updated_at TIMESTAMPTZ,updated_by BIGINT);
	INSERT INTO channel_monitor_v2_config VALUES(1,1,true,60,'[]','{}','{}','{}',NOW(),NULL);`)
	require.NoError(t, err)
	migration, err := os.ReadFile("../../migrations/261_xingxing_pelican_config.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	r := &channelMonitorV2Repository{db: db}
	cfg, err := r.GetConfig(context.Background())
	require.NoError(t, err)
	require.Nil(t, cfg.Pelican)
	prompt := "Custom standalone HTML with SVG"
	cfg.Pelican = &service.PelicanConfig{Prompt: &prompt, PelicanRule: service.PelicanRule{Enabled: true, IntervalMinutes: 240, Models: []string{"gpt-6.3-astra", "relay/custom"}}, Groups: []service.PelicanGroupRule{{GroupID: 9, PelicanRule: service.PelicanRule{Enabled: false, IntervalMinutes: 720, Models: []string{"gpt-6.2-astra"}}}}}
	attempt, round, concurrency := 7, 20, 2
	cfg.Pelican.AttemptMinutes, cfg.Pelican.RoundMinutes = &attempt, &round
	cfg.Pelican.MaxConcurrency, cfg.Pelican.ReasoningEffort = &concurrency, "medium"
	saved, err := r.UpdateConfig(context.Background(), *cfg, cfg.Version)
	require.NoError(t, err)
	require.Equal(t, cfg.Pelican, saved.Pelican)
	reloaded, err := r.GetConfig(context.Background())
	require.NoError(t, err)
	require.Equal(t, cfg.Pelican, reloaded.Pelican)
	require.NoError(t, db.Close())
	child := exec.Command(os.Args[0], "-test.run=^TestPelicanPostgresConfigPersistence$")
	child.Env = append(os.Environ(), "PELICAN_RESTART_TEST_DSN="+dsn+"&search_path="+schema)
	output, err := child.CombinedOutput()
	require.NoError(t, err, "%s", output)
	db, err = sql.Open("postgres", dsn+"&search_path="+schema)
	require.NoError(t, err)
	defer db.Close()
	r = &channelMonitorV2Repository{db: db}
	_, err = r.UpdateConfig(context.Background(), *cfg, cfg.Version)
	require.ErrorIs(t, err, service.ErrChannelMonitorV2ConfigConflict)
	// Older clients omit the new field; unrelated saves must preserve it.
	reloaded.Pelican = nil
	saved, err = r.UpdateConfig(context.Background(), *reloaded, reloaded.Version)
	require.NoError(t, err)
	require.Equal(t, cfg.Pelican, saved.Pelican)
}
