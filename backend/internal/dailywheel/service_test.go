package dailywheel

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func testConfig() Config {
	return Config{Enabled: true, Version: 1, DailyBudgetUSD: "5.00", Prizes: []Prize{
		{ID: "daily", Name: "Daily", AmountUSD: "0.01", ProbabilityBPS: 8500},
		{ID: "double", Name: "Double", AmountUSD: "0.02", ProbabilityBPS: 1000},
		{ID: "more", Name: "More", AmountUSD: "0.05", ProbabilityBPS: 400},
		{ID: "lucky", Name: "Lucky", AmountUSD: "0.10", ProbabilityBPS: 100},
	}}
}
func TestDistributionAndExactMoney(t *testing.T) {
	cfg := testConfig()
	require.NoError(t, Validate(cfg))
	counts := map[string]int{}
	for ticket := 0; ticket < 10000; ticket++ {
		p, err := selectPrize(cfg, ticket)
		require.NoError(t, err)
		counts[p.ID]++
	}
	for _, p := range cfg.Prizes {
		require.Equal(t, p.ProbabilityBPS, counts[p.ID])
	}
	for raw, want := range map[string]int64{"0.01": 1, "0.1": 10, "1": 100, "999.99": 99999} {
		got, err := cents(raw)
		require.NoError(t, err)
		require.Equal(t, want, got)
	}
	for _, raw := range []string{"-1", "0.001", "NaN", "1e2", "01", " 1", "10000000"} {
		_, err := cents(raw)
		require.Error(t, err)
	}
	_, err := selectPrize(cfg, 10000)
	require.Error(t, err)
}
func TestConfigValidation(t *testing.T) {
	for name, change := range map[string]func(*Config){
		"sum":             func(c *Config) { c.Prizes[0].ProbabilityBPS-- },
		"negative weight": func(c *Config) { c.Prizes[0].ProbabilityBPS = -1 },
		"duplicate":       func(c *Config) { c.Prizes[1].ID = c.Prizes[0].ID },
		"empty name":      func(c *Config) { c.Prizes[0].Name = " " },
		"zero award":      func(c *Config) { c.Prizes[0].AmountUSD = "0" },
		"subcent":         func(c *Config) { c.Prizes[0].AmountUSD = "0.001" },
		"over budget":     func(c *Config) { c.DailyBudgetUSD = "0.01" },
		"empty prizes":    func(c *Config) { c.Prizes = nil },
		"unsafe ID":       func(c *Config) { c.Prizes[0].ID = "<script>" },
	} {
		t.Run(name, func(t *testing.T) { cfg := testConfig(); change(&cfg); require.ErrorIs(t, Validate(cfg), ErrConfig) })
	}
	cfg := testConfig()
	require.True(t, Eligible(cfg, 490))
	require.False(t, Eligible(cfg, 491))
	require.False(t, Eligible(cfg, 501))
	cfg.Enabled = false
	require.False(t, Eligible(cfg, 0))
}
func TestBeijingDayBoundary(t *testing.T) {
	for _, tc := range []struct{ utc, day, reset string }{
		{"2026-12-01T15:59:59Z", "2026-12-01", "2026-12-01T16:00:00Z"},
		{"2026-12-01T16:00:00Z", "2026-12-02", "2026-12-02T16:00:00Z"},
	} {
		now, err := time.Parse(time.RFC3339, tc.utc)
		require.NoError(t, err)
		day, reset := activityDay(now)
		require.Equal(t, tc.day, day)
		require.Equal(t, tc.reset, reset.UTC().Format(time.RFC3339))
	}
}

func newMockService(t *testing.T) (*Service, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, mock.ExpectationsWereMet()); _ = db.Close() })
	s := NewService(db)
	s.ticket = func() (int, error) { return 9999, nil }
	return s, mock
}
func expectConfig(mock sqlmock.Sqlmock, cfg Config, lock bool) {
	data, _ := json.Marshal(cfg)
	q := `SELECT version, settings FROM xingxing_wheel_config WHERE id=1`
	if lock {
		q += ` FOR UPDATE`
	}
	mock.ExpectQuery(regexp.QuoteMeta(q)).WillReturnRows(sqlmock.NewRows([]string{"version", "settings"}).AddRow(cfg.Version, data))
}
func expectDay(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(`SELECT clock_timestamp\(\)`).WillReturnRows(sqlmock.NewRows([]string{"now"}).AddRow(time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)))
}
func drawRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "user_id", "activity_date", "config_version", "prize_id", "prize_name", "amount_cents", "created_at"})
}
func expectEligibleUser(mock sqlmock.Sqlmock, status string) {
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT status FROM users WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`)).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"status"}).AddRow(status))
}
func expectDrawLookup(mock sqlmock.Sqlmock, found bool) {
	rows := drawRows()
	if found {
		rows.AddRow(10, 7, "2026-12-01", 1, "daily", "Original prize", 1, time.Now())
	}
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT `+drawColumns+` FROM xingxing_wheel_draws WHERE user_id=$1 AND activity_date=$2::date`)).WithArgs(int64(7), "2026-12-01").WillReturnRows(rows)
}
func expectTotals(mock sqlmock.Sqlmock, spent int64) {
	mock.ExpectQuery(`SELECT COALESCE\(SUM\(amount_cents\),0\), COUNT\(\*\) FROM xingxing_wheel_draws`).WithArgs("2026-12-01").WillReturnRows(sqlmock.NewRows([]string{"spent", "count"}).AddRow(spent, 2))
}

func TestSpinWritesRecordAndCreditInOneTransaction(t *testing.T) {
	s, mock := newMockService(t)
	mock.ExpectBegin()
	expectConfig(mock, testConfig(), true)
	expectDay(mock)
	expectEligibleUser(mock, "active")
	expectDrawLookup(mock, false)
	expectTotals(mock, 0)
	mock.ExpectQuery(`INSERT INTO xingxing_wheel_draws`).WithArgs(int64(7), "2026-12-01", int64(1), "lucky", "Lucky", int64(10)).WillReturnRows(drawRows().AddRow(11, 7, "2026-12-01", 1, "lucky", "Lucky", 10, time.Now()))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE users SET balance=balance+($1::numeric/100),updated_at=NOW() WHERE id=$2 AND deleted_at IS NULL AND status='active'`)).WithArgs(int64(10), int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	result, err := s.Spin(context.Background(), 7, 1, "2026-12-01")
	require.NoError(t, err)
	require.False(t, result.Replayed)
	require.Equal(t, "0.10", result.Draw.AmountUSD)
}
func TestSpinRetryReturnsOriginalWithoutNewCredit(t *testing.T) {
	s, mock := newMockService(t)
	cfg := testConfig()
	cfg.Enabled = false
	cfg.Version = 9
	mock.ExpectBegin()
	expectConfig(mock, cfg, true)
	expectDay(mock)
	expectEligibleUser(mock, "active")
	expectDrawLookup(mock, true)
	mock.ExpectCommit()
	result, err := s.Spin(context.Background(), 7, 1, "2026-12-01")
	require.NoError(t, err)
	require.True(t, result.Replayed)
	require.Equal(t, "Original prize", result.Draw.PrizeName)
	require.Equal(t, "0.01", result.Draw.AmountUSD)
}
func TestSpinRejectsDisabledChangedBudgetAndInactive(t *testing.T) {
	for _, reason := range []string{"disabled", "version", "budget", "inactive", "date"} {
		t.Run(reason, func(t *testing.T) {
			s, mock := newMockService(t)
			cfg := testConfig()
			var want error
			if reason == "disabled" {
				cfg.Enabled = false
				want = ErrDisabled
			}
			if reason == "version" {
				cfg.Version = 2
				want = ErrChanged
			}
			mock.ExpectBegin()
			expectConfig(mock, cfg, true)
			expectDay(mock)
			day := "2026-12-01"
			if reason == "date" {
				day = "2026-11-30"
				want = ErrChanged
			} else {
				status := "active"
				if reason == "inactive" {
					status = "disabled"
					want = ErrUser
				}
				expectEligibleUser(mock, status)
				if reason != "inactive" {
					expectDrawLookup(mock, false)
					if reason == "budget" {
						expectTotals(mock, 491)
						want = ErrBudget
					}
				}
			}
			mock.ExpectRollback()
			_, err := s.Spin(context.Background(), 7, 1, day)
			require.ErrorIs(t, err, want)
		})
	}
}
func TestCreditFailureRollsBackDraw(t *testing.T) {
	s, mock := newMockService(t)
	mock.ExpectBegin()
	expectConfig(mock, testConfig(), true)
	expectDay(mock)
	expectEligibleUser(mock, "active")
	expectDrawLookup(mock, false)
	expectTotals(mock, 0)
	mock.ExpectQuery(`INSERT INTO xingxing_wheel_draws`).WillReturnRows(drawRows().AddRow(11, 7, "2026-12-01", 1, "lucky", "Lucky", 10, time.Now()))
	failure := errors.New("database write failed")
	mock.ExpectExec(`UPDATE users SET balance=`).WillReturnError(failure)
	mock.ExpectRollback()
	_, err := s.Spin(context.Background(), 7, 1, "2026-12-01")
	require.ErrorIs(t, err, failure)
}
func TestEntropyFailureDoesNotWriteDraw(t *testing.T) {
	s, mock := newMockService(t)
	failure := errors.New("entropy unavailable")
	s.ticket = func() (int, error) { return 0, failure }
	mock.ExpectBegin()
	expectConfig(mock, testConfig(), true)
	expectDay(mock)
	expectEligibleUser(mock, "active")
	expectDrawLookup(mock, false)
	expectTotals(mock, 0)
	mock.ExpectRollback()
	_, err := s.Spin(context.Background(), 7, 1, "2026-12-01")
	require.ErrorIs(t, err, failure)
}
func TestStatusKeepsAmountsPrivateAndIncludesAvailability(t *testing.T) {
	s, mock := newMockService(t)
	mock.ExpectBegin()
	expectConfig(mock, testConfig(), false)
	expectDay(mock)
	expectDrawLookup(mock, false)
	expectTotals(mock, 491)
	mock.ExpectCommit()
	status, err := s.Status(context.Background(), 7)
	require.NoError(t, err)
	require.False(t, status.Available)
	require.Equal(t, "budget", status.Reason)
	data, err := json.Marshal(status)
	require.NoError(t, err)
	require.NotContains(t, string(data), "daily_budget")
	require.NotContains(t, string(data), "spent")
	require.Contains(t, string(data), "probability_bps")
}
func TestConfigUpdateKeepsRevisionAndChecksVersion(t *testing.T) {
	for _, stale := range []bool{false, true} {
		t.Run(map[bool]string{false: "saved", true: "stale"}[stale], func(t *testing.T) {
			s, mock := newMockService(t)
			cfg := testConfig()
			mock.ExpectBegin()
			expectConfig(mock, cfg, true)
			if stale {
				cfg.Version = 0
				mock.ExpectRollback()
				_, err := s.Update(context.Background(), 7, cfg)
				require.ErrorIs(t, err, ErrChanged)
				return
			}
			mock.ExpectExec(`INSERT INTO xingxing_wheel_config_history`).WithArgs(int64(2), sqlmock.AnyArg(), int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec(`UPDATE xingxing_wheel_config SET version=`).WithArgs(int64(2), sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectCommit()
			saved, err := s.Update(context.Background(), 7, cfg)
			require.NoError(t, err)
			require.Equal(t, int64(2), saved.Version)
		})
	}
}
func TestHistoryIsUserScopedAndBounded(t *testing.T) {
	s, mock := newMockService(t)
	mock.ExpectQuery(`SELECT COUNT\(\*\) FROM xingxing_wheel_draws WHERE user_id=\$1`).WithArgs(int64(7)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`SELECT .* FROM xingxing_wheel_draws WHERE user_id=\$1 ORDER BY id DESC LIMIT \$2 OFFSET \$3`).WithArgs(int64(7), 10, 0).WillReturnRows(drawRows())
	items, total, err := s.History(context.Background(), 7, 1, 10)
	require.NoError(t, err)
	require.Empty(t, items)
	require.Zero(t, total)
	_, _, err = s.History(context.Background(), 7, 0, 10)
	require.Error(t, err)
}
