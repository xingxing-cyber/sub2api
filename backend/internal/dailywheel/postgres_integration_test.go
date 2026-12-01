//go:build integration

package dailywheel

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

// Runs only against the explicitly supplied disposable database. Each test
// creates a private schema; it never changes the deployment database.
func postgresService(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	dsn := os.Getenv("DAILY_WHEEL_TEST_DSN")
	if dsn == "" {
		t.Skip("set DAILY_WHEEL_TEST_DSN to an isolated PostgreSQL database")
	}
	root, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	schema := fmt.Sprintf("wheel_test_%d", time.Now().UnixNano())
	_, err = root.Exec(`CREATE SCHEMA ` + schema)
	require.NoError(t, err)
	db, err := sql.Open("postgres", dsn+"&search_path="+schema)
	require.NoError(t, err)
	db.SetMaxOpenConns(12)
	t.Cleanup(func() { _ = db.Close(); _, _ = root.Exec(`DROP SCHEMA ` + schema + ` CASCADE`); _ = root.Close() })
	_, err = db.Exec(`CREATE TABLE users(id BIGINT PRIMARY KEY,balance NUMERIC(20,8) NOT NULL DEFAULT 0,total_recharged NUMERIC(20,8) NOT NULL DEFAULT 0,status TEXT NOT NULL DEFAULT 'active',deleted_at TIMESTAMPTZ,updated_at TIMESTAMPTZ DEFAULT NOW()); INSERT INTO users(id) SELECT generate_series(1,40)`)
	require.NoError(t, err)
	migration, err := os.ReadFile("../../migrations/256_xingxing_daily_wheel.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	s := NewService(db)
	s.ticket = func() (int, error) { return 0, nil }
	return s, db
}
func enableTestWheel(t *testing.T, s *Service, amount, budget string) Config {
	t.Helper()
	state, err := s.Admin(context.Background())
	require.NoError(t, err)
	cfg := state.Config
	cfg.Enabled = true
	cfg.DailyBudgetUSD = budget
	cfg.Prizes = []Prize{{ID: "one", Name: "Original prize", AmountUSD: amount, ProbabilityBPS: 10000}}
	cfg, err = s.Update(context.Background(), 1, cfg)
	require.NoError(t, err)
	return cfg
}
func TestPostgresConcurrentDrawsCreditExactlyOnce(t *testing.T) {
	s, db := postgresService(t)
	cfg := enableTestWheel(t, s, "0.10", "5.00")
	status, err := s.Status(context.Background(), 1)
	require.NoError(t, err)
	require.True(t, status.Available)
	var wg sync.WaitGroup
	var newDraws atomic.Int32
	failures := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, e := s.Spin(context.Background(), 1, cfg.Version, status.ActivityDate)
			if e != nil {
				failures <- e
				return
			}
			if !r.Replayed {
				newDraws.Add(1)
			}
		}()
	}
	wg.Wait()
	close(failures)
	for e := range failures {
		require.NoError(t, e)
	}
	require.Equal(t, int32(1), newDraws.Load())
	var balance, recharged string
	require.NoError(t, db.QueryRow(`SELECT balance::text,total_recharged::text FROM users WHERE id=1`).Scan(&balance, &recharged))
	require.Equal(t, "0.10000000", balance)
	require.Equal(t, "0.00000000", recharged)
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM xingxing_wheel_draws`).Scan(&count))
	require.Equal(t, 1, count)
	// Subsequent rule edits preserve past values and cannot block retry recovery.
	cfg.Enabled = false
	cfg.Prizes[0].AmountUSD = "0.50"
	cfg.Prizes[0].Name = "New prize"
	_, err = s.Update(context.Background(), 1, cfg)
	require.NoError(t, err)
	r, err := s.Spin(context.Background(), 1, cfg.Version, status.ActivityDate)
	require.NoError(t, err)
	require.True(t, r.Replayed)
	require.Equal(t, "Original prize", r.Draw.PrizeName)
	require.Equal(t, "0.10", r.Draw.AmountUSD)
	items, total, err := s.History(context.Background(), 2, 1, 10)
	require.NoError(t, err)
	require.Empty(t, items)
	require.Zero(t, total)
}
func TestPostgresConcurrentBudgetNeverOverspends(t *testing.T) {
	s, db := postgresService(t)
	cfg := enableTestWheel(t, s, "0.10", "0.50")
	status, err := s.Status(context.Background(), 1)
	require.NoError(t, err)
	var wg sync.WaitGroup
	var won, exhausted atomic.Int32
	failures := make(chan error, 20)
	for i := int64(1); i <= 20; i++ {
		wg.Add(1)
		go func(id int64) {
			defer wg.Done()
			_, err := s.Spin(context.Background(), id, cfg.Version, status.ActivityDate)
			if err == nil {
				won.Add(1)
			} else if err == ErrBudget {
				exhausted.Add(1)
			} else {
				failures <- err
			}
		}(i)
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		require.NoError(t, err)
	}
	require.Equal(t, int32(5), won.Load())
	require.Equal(t, int32(15), exhausted.Load())
	var total string
	require.NoError(t, db.QueryRow(`SELECT SUM(balance)::text FROM users`).Scan(&total))
	require.Equal(t, "0.50000000", total)
}
func TestPostgresRollbackAndConstraints(t *testing.T) {
	s, db := postgresService(t)
	cfg := enableTestWheel(t, s, "0.10", "5.00")
	status, err := s.Status(context.Background(), 1)
	require.NoError(t, err)
	_, err = db.Exec(`ALTER TABLE users ADD CONSTRAINT fail_credit CHECK (balance=0)`)
	require.NoError(t, err)
	_, err = s.Spin(context.Background(), 1, cfg.Version, status.ActivityDate)
	require.Error(t, err)
	var count int
	require.NoError(t, db.QueryRow(`SELECT COUNT(*) FROM xingxing_wheel_draws`).Scan(&count))
	require.Zero(t, count)
	_, err = db.Exec(`ALTER TABLE users DROP CONSTRAINT fail_credit`)
	require.NoError(t, err)
	r, err := s.Spin(context.Background(), 1, cfg.Version, status.ActivityDate)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO xingxing_wheel_draws (user_id,activity_date,config_version,prize_id,prize_name,amount_cents) VALUES (1,$1::date,$2,'duplicate','Duplicate',10)`, status.ActivityDate, r.Draw.ConfigVersion)
	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "xingxing_wheel_one_draw_per_day"))
	_, err = s.Spin(context.Background(), 2, cfg.Version, "1999-01-01")
	require.ErrorIs(t, err, ErrChanged)
	cfg.Enabled = false
	_, err = s.Update(context.Background(), 1, cfg)
	require.NoError(t, err)
	cfg.Enabled = true
	_, err = s.Update(context.Background(), 1, cfg)
	require.ErrorIs(t, err, ErrChanged)
}
