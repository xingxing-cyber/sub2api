//go:build integration

package repository

import (
	"database/sql"
	"fmt"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
	"os"
	"testing"
	"time"
)

func TestPelicanPostgresOutputSpeedAggregation(t *testing.T) {
	dsn := os.Getenv("PELICAN_TEST_DSN")
	if dsn == "" {
		t.Skip("set PELICAN_TEST_DSN to an isolated test PostgreSQL")
	}
	root, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer root.Close()
	schema := fmt.Sprintf("speed_%d", time.Now().UnixNano())
	_, err = root.Exec(`CREATE SCHEMA ` + schema)
	require.NoError(t, err)
	defer root.Exec(`DROP SCHEMA ` + schema + ` CASCADE`)
	db, err := sql.Open("postgres", dsn+"&search_path="+schema)
	require.NoError(t, err)
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE groups(id BIGINT,platform TEXT);CREATE TABLE accounts(id BIGINT,platform TEXT);
	 CREATE TABLE usage_logs(created_at TIMESTAMPTZ,group_id BIGINT,account_id BIGINT,requested_model TEXT,model TEXT,user_id BIGINT,first_token_ms INT,duration_ms INT,stream BOOL,output_tokens INT,actual_cost NUMERIC,request_type INT,billing_mode TEXT,image_count INT,image_input_tokens INT,image_output_tokens INT,input_tokens INT,cache_creation_tokens INT,cache_read_tokens INT);
	 CREATE TABLE channel_monitor_v2_latency_histograms_1m(bucket_start TIMESTAMPTZ,platform TEXT,group_id BIGINT,model TEXT,user_id BIGINT,metric TEXT CHECK(metric IN ('ttft','duration')),upper_bound_ms INT,sample_count BIGINT);
	 CREATE TABLE channel_monitor_v2_latency_histograms_rollup(metric TEXT CHECK(metric IN ('ttft','duration')));
	 INSERT INTO groups VALUES(1,'openai');INSERT INTO accounts VALUES(1,'openai');
	 INSERT INTO usage_logs VALUES(NOW(),1,1,'gpt-6.2-sol','gpt-6.2-sol',2,1000,11000,TRUE,560,1,1,'token',0,0,0,12000,0,0);
	 INSERT INTO usage_logs SELECT created_at,group_id,account_id,requested_model,model,user_id,first_token_ms,duration_ms,FALSE,output_tokens,actual_cost,request_type,billing_mode,image_count,image_input_tokens,image_output_tokens,input_tokens,cache_creation_tokens,cache_read_tokens FROM usage_logs;`)
	require.NoError(t, err)
	migration, err := os.ReadFile("../../migrations/258_xingxing_output_speed.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	_, err = db.Exec(fmt.Sprintf(channelMonitorV2HistogramSQL, channelMonitorV2PlatformSQL, channelMonitorV2ModelSQL, channelMonitorV2HistogramBoundSQL("latency.value_ms")), time.Now().Add(-time.Minute), time.Now().Add(time.Minute))
	require.NoError(t, err)
	var bound, count int
	err = db.QueryRow(`SELECT upper_bound_ms,sample_count FROM channel_monitor_v2_latency_histograms_1m WHERE metric='output_tps' AND user_id=0`).Scan(&bound, &count)
	require.NoError(t, err)
	require.Equal(t, 60, bound, "56 tok/s rounds to the 60 upper bucket")
	require.Equal(t, 1, count, "non-streaming request must not contribute")
}
