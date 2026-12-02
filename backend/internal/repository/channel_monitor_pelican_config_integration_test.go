//go:build integration

package repository

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"os"
	"testing"
	"time"
)

func TestPelicanPostgresConfigPersistence(t *testing.T) {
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
	cfg.Pelican = &service.PelicanConfig{PelicanRule: service.PelicanRule{Enabled: true, IntervalMinutes: 240, Models: []string{"gpt-6.2-sol"}}, Groups: []service.PelicanGroupRule{{GroupID: 9, PelicanRule: service.PelicanRule{Enabled: false, IntervalMinutes: 720, Models: []string{"gpt-6.2-astra"}}}}}
	saved, err := r.UpdateConfig(context.Background(), *cfg, cfg.Version)
	require.NoError(t, err)
	require.Equal(t, cfg.Pelican, saved.Pelican)
	reloaded, err := r.GetConfig(context.Background())
	require.NoError(t, err)
	require.Equal(t, cfg.Pelican, reloaded.Pelican)
	_, err = r.UpdateConfig(context.Background(), *cfg, cfg.Version)
	require.ErrorIs(t, err, service.ErrChannelMonitorV2ConfigConflict)
	// Older clients omit the new field; unrelated saves must preserve it.
	reloaded.Pelican = nil
	saved, err = r.UpdateConfig(context.Background(), *reloaded, reloaded.Version)
	require.NoError(t, err)
	require.Equal(t, cfg.Pelican, saved.Pelican)
}
