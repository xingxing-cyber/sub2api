package dailywheel

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type Service struct {
	db     *sql.DB
	ticket func() (int, error)
}

func NewService(db *sql.DB) *Service { return &Service{db: db, ticket: secureTicket} }

type queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readConfig(ctx context.Context, q queryer, lock bool) (Config, error) {
	query := `SELECT version, settings FROM xingxing_wheel_config WHERE id=1`
	if lock {
		query += ` FOR UPDATE`
	}
	var cfg Config
	var data []byte
	var version int64
	if err := q.QueryRowContext(ctx, query).Scan(&version, &data); err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	cfg.Version = version
	return cfg, Validate(cfg)
}
func dbDay(ctx context.Context, q queryer) (string, time.Time, error) {
	var now time.Time
	if err := q.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return "", time.Time{}, err
	}
	day, reset := activityDay(now)
	return day, reset, nil
}
func dailyTotals(ctx context.Context, q queryer, day string) (int64, int64, error) {
	var spent, count int64
	err := q.QueryRowContext(ctx, `SELECT COALESCE(SUM(amount_cents),0), COUNT(*) FROM xingxing_wheel_draws WHERE activity_date=$1::date`, day).Scan(&spent, &count)
	return spent, count, err
}

const drawColumns = `id,user_id,activity_date::text,config_version,prize_id,prize_name,amount_cents,created_at`

type scanner interface{ Scan(...any) error }

func scanDraw(row scanner) (Draw, error) {
	var d Draw
	err := row.Scan(&d.ID, &d.UserID, &d.ActivityDate, &d.ConfigVersion, &d.PrizeID, &d.PrizeName, &d.AmountCents, &d.CreatedAt)
	d.AmountUSD = dollars(d.AmountCents)
	return d, err
}

func (s *Service) Status(ctx context.Context, userID int64) (Status, error) {
	var result Status
	// Read a coherent configuration, day and draw snapshot without a write lock.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback() }()
	cfg, err := readConfig(ctx, tx, false)
	if err != nil {
		return result, err
	}
	day, reset, err := dbDay(ctx, tx)
	if err != nil {
		return result, err
	}
	result = Status{Enabled: cfg.Enabled, Version: cfg.Version, Prizes: cfg.Prizes, ActivityDate: day, ResetsAt: reset, Reason: "disabled"}
	d, err := scanDraw(tx.QueryRowContext(ctx, `SELECT `+drawColumns+` FROM xingxing_wheel_draws WHERE user_id=$1 AND activity_date=$2::date`, userID, day))
	if err == nil {
		result.Today = &d
		result.Reason = "claimed"
	} else if !errors.Is(err, sql.ErrNoRows) {
		return result, err
	}
	if cfg.Enabled && result.Today == nil {
		spent, _, err := dailyTotals(ctx, tx, day)
		if err != nil {
			return result, err
		}
		result.Available = Eligible(cfg, spent)
		result.Reason = "budget"
		if result.Available {
			result.Reason = "available"
		}
	}
	return result, tx.Commit()
}

func (s *Service) Admin(ctx context.Context) (AdminState, error) {
	var state AdminState
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return state, err
	}
	defer func() { _ = tx.Rollback() }()
	cfg, err := readConfig(ctx, tx, false)
	if err != nil {
		return state, err
	}
	day, _, err := dbDay(ctx, tx)
	if err != nil {
		return state, err
	}
	spent, count, err := dailyTotals(ctx, tx, day)
	if err != nil {
		return state, err
	}
	state = AdminState{Config: cfg, ActivityDate: day, SpentUSD: dollars(spent), DrawCount: count}
	return state, tx.Commit()
}

func (s *Service) Update(ctx context.Context, actorID int64, cfg Config) (Config, error) {
	if err := Validate(cfg); err != nil {
		return Config{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Config{}, err
	}
	defer func() { _ = tx.Rollback() }()
	old, err := readConfig(ctx, tx, true)
	if err != nil {
		return Config{}, err
	}
	if cfg.Version != old.Version {
		return Config{}, ErrChanged
	}
	budget, _ := cents(cfg.DailyBudgetUSD)
	cfg.DailyBudgetUSD = dollars(budget)
	for i := range cfg.Prizes {
		amount, _ := cents(cfg.Prizes[i].AmountUSD)
		cfg.Prizes[i].AmountUSD = dollars(amount)
	}
	cfg.Version = old.Version + 1
	data, err := json.Marshal(cfg)
	if err != nil {
		return Config{}, err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO xingxing_wheel_config_history (version,settings,actor_id) VALUES ($1,$2::jsonb,$3)`, cfg.Version, string(data), actorID); err != nil {
		return Config{}, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE xingxing_wheel_config SET version=$1,settings=$2::jsonb,updated_at=NOW() WHERE id=1`, cfg.Version, string(data)); err != nil {
		return Config{}, err
	}
	return cfg, tx.Commit()
}

func (s *Service) Spin(ctx context.Context, userID, expectedVersion int64, expectedDay string) (DrawResult, error) {
	var result DrawResult
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback() }()
	// One short database lock serializes configuration changes, duplicate draws
	// and the daily budget across all application instances. No network I/O here.
	cfg, err := readConfig(ctx, tx, true)
	if err != nil {
		return result, err
	}
	day, _, err := dbDay(ctx, tx)
	if err != nil {
		return result, err
	}
	if day != expectedDay {
		return result, ErrChanged
	}
	var status string
	if err = tx.QueryRowContext(ctx, `SELECT status FROM users WHERE id=$1 AND deleted_at IS NULL FOR UPDATE`, userID).Scan(&status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return result, ErrUser
		}
		return result, err
	}
	if status != "active" {
		return result, ErrUser
	}
	d, err := scanDraw(tx.QueryRowContext(ctx, `SELECT `+drawColumns+` FROM xingxing_wheel_draws WHERE user_id=$1 AND activity_date=$2::date`, userID, day))
	if err == nil {
		result = DrawResult{Draw: d, Replayed: true}
		return result, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return result, err
	}
	if !cfg.Enabled {
		return result, ErrDisabled
	}
	if cfg.Version != expectedVersion {
		return result, ErrChanged
	}
	spent, _, err := dailyTotals(ctx, tx, day)
	if err != nil {
		return result, err
	}
	if !Eligible(cfg, spent) {
		return result, ErrBudget
	}
	ticket, err := s.ticket()
	if err != nil {
		return result, fmt.Errorf("wheel entropy: %w", err)
	}
	prize, err := selectPrize(cfg, ticket)
	if err != nil {
		return result, err
	}
	amount, _ := cents(prize.AmountUSD)
	d, err = scanDraw(tx.QueryRowContext(ctx, `INSERT INTO xingxing_wheel_draws (user_id,activity_date,config_version,prize_id,prize_name,amount_cents) VALUES ($1,$2::date,$3,$4,$5,$6) RETURNING `+drawColumns, userID, day, cfg.Version, prize.ID, prize.Name, amount))
	if err != nil {
		return result, err
	}
	// This is a free grant, not a recharge: do not increase total_recharged or
	// create payment/affiliate records. Use SQL decimal arithmetic, not float.
	updated, err := tx.ExecContext(ctx, `UPDATE users SET balance=balance+($1::numeric/100),updated_at=NOW() WHERE id=$2 AND deleted_at IS NULL AND status='active'`, amount, userID)
	if err != nil {
		return result, err
	}
	n, err := updated.RowsAffected()
	if err != nil {
		return result, err
	}
	if n != 1 {
		return result, ErrUser
	}
	if err = tx.Commit(); err != nil {
		return result, err
	}
	return DrawResult{Draw: d}, nil
}

func (s *Service) History(ctx context.Context, userID int64, page, pageSize int) ([]Draw, int64, error) {
	if userID < 0 || page < 1 || page > 1000000 || pageSize < 1 || pageSize > 100 {
		return nil, 0, ErrConfig
	}
	// userID=0 is reserved for the authenticated administrator endpoint.
	where := ""
	args := []any{}
	if userID > 0 {
		where = " WHERE user_id=$1"
		args = append(args, userID)
	}
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM xingxing_wheel_draws`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	query := fmt.Sprintf(`SELECT %s FROM xingxing_wheel_draws%s ORDER BY id DESC LIMIT $%d OFFSET $%d`, drawColumns, where, len(args)+1, len(args)+2)
	args = append(args, pageSize, (page-1)*pageSize)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]Draw, 0, pageSize)
	for rows.Next() {
		d, err := scanDraw(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, d)
	}
	return items, total, rows.Err()
}
