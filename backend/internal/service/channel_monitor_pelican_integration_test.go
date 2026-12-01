//go:build integration

package service

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

type pelicanIntegrationRepo struct{ ChannelMonitorV2Repository }

func (pelicanIntegrationRepo) GetConfig(context.Context) (*ChannelMonitorV2Config, error) {
	return &ChannelMonitorV2Config{Enabled: true, GroupIDs: []int64{1}}, nil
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
	s := &ChannelMonitorIntelligence{db: db}
	id := int64(1)
	m := &ChannelMonitorV2Matrix{Items: []ChannelMonitorV2MatrixRow{{Platform: PlatformOpenAI, GroupID: &id}}}
	require.NoError(t, s.attachPelican(context.Background(), m))
	require.Equal(t, "failed", m.Items[0].Pelican.Latest.Status)
	require.Equal(t, "success", m.Items[0].Pelican.Artwork.Status)
	require.NotEmpty(t, m.Items[0].Pelican.Artwork.SVG)
	v := NewChannelMonitorV2Service(pelicanIntegrationRepo{})
	v.intelligence = s
	filter := ChannelMonitorV2Filter{RestrictGroups: true, AllowedGroupIDs: []int64{1}}
	history, err := v.PelicanHistory(context.Background(), 1, filter)
	require.NoError(t, err)
	require.Len(t, history, 2)
	_, err = v.PelicanHistory(context.Background(), 2, filter)
	require.Error(t, err)
	_, err = v.PelicanHistory(context.Background(), 1, ChannelMonitorV2Filter{RestrictGroups: true})
	require.Error(t, err)
	_, err = db.Exec(`INSERT INTO xingxing_pelican_rounds(group_id,slot,status) SELECT 1,date_trunc('hour',NOW())-i*INTERVAL '1 hour','failed' FROM generate_series(2,30) i`)
	require.NoError(t, err)
	history, err = v.PelicanHistory(context.Background(), 1, filter)
	require.NoError(t, err)
	require.Len(t, history, 24)
}
