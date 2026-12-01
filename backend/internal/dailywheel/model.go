// Package dailywheel implements an isolated, free daily balance reward.
package dailywheel

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	apperrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var (
	ErrDisabled  = apperrors.Conflict("WHEEL_DISABLED", "Daily wheel is currently closed")
	ErrBudget    = apperrors.Conflict("WHEEL_BUDGET_EXHAUSTED", "Today's reward budget has been reached")
	ErrChanged   = apperrors.Conflict("WHEEL_CONFIG_CHANGED", "Reward rules changed; refresh before drawing")
	ErrUser      = apperrors.Forbidden("WHEEL_USER_INACTIVE", "An active user account is required")
	ErrConfig    = apperrors.BadRequest("WHEEL_INVALID_CONFIG", "Invalid wheel configuration")
	validID      = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
	moneyPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,6})(\.[0-9]{1,2})?$`)
	// Fixed UTC+8 has no DST; it is independent of process/host timezone.
	Beijing = time.FixedZone("Asia/Shanghai", 8*60*60)
)

type Prize struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	AmountUSD      string `json:"amount_usd"`
	ProbabilityBPS int    `json:"probability_bps"`
}
type Config struct {
	Enabled        bool    `json:"enabled"`
	DailyBudgetUSD string  `json:"daily_budget_usd"`
	Prizes         []Prize `json:"prizes"`
	Version        int64   `json:"version"`
}
type Draw struct {
	ID            int64     `json:"id"`
	UserID        int64     `json:"user_id"`
	ActivityDate  string    `json:"activity_date"`
	ConfigVersion int64     `json:"config_version"`
	PrizeID       string    `json:"prize_id"`
	PrizeName     string    `json:"prize_name"`
	AmountCents   int64     `json:"-"`
	AmountUSD     string    `json:"amount_usd"`
	CreatedAt     time.Time `json:"created_at"`
}
type Status struct {
	Enabled      bool      `json:"enabled"`
	Available    bool      `json:"available"`
	Reason       string    `json:"reason"`
	Version      int64     `json:"config_version"`
	Prizes       []Prize   `json:"prizes"`
	ActivityDate string    `json:"activity_date"`
	ResetsAt     time.Time `json:"resets_at"`
	Today        *Draw     `json:"today"`
}
type AdminState struct {
	Config       Config `json:"config"`
	ActivityDate string `json:"activity_date"`
	SpentUSD     string `json:"spent_usd"`
	DrawCount    int64  `json:"draw_count"`
}
type DrawResult struct {
	Draw     Draw `json:"draw"`
	Replayed bool `json:"replayed"`
}

func cents(raw string) (int64, error) {
	if !moneyPattern.MatchString(raw) {
		return 0, ErrConfig
	}
	parts := strings.SplitN(raw, ".", 2)
	whole, _ := strconv.ParseInt(parts[0], 10, 64)
	fraction := "00"
	if len(parts) == 2 {
		fraction = (parts[1] + "0")[:2]
	}
	f, _ := strconv.ParseInt(fraction, 10, 64)
	return whole*100 + f, nil
}
func dollars(n int64) string { return fmt.Sprintf("%d.%02d", n/100, n%100) }

// Validate uses integer cents and basis points throughout the financial path.
func Validate(cfg Config) error {
	budget, err := cents(cfg.DailyBudgetUSD)
	if err != nil || budget <= 0 || budget > 100_000_000 || len(cfg.Prizes) == 0 || len(cfg.Prizes) > 12 {
		return ErrConfig
	}
	seen := make(map[string]bool)
	total := 0
	for _, p := range cfg.Prizes {
		amount, err := cents(p.AmountUSD)
		if err != nil || amount <= 0 || amount > 100_000 || !validID.MatchString(p.ID) || seen[p.ID] || strings.TrimSpace(p.Name) == "" || utf8.RuneCountInString(p.Name) > 80 || strings.ContainsAny(p.Name, "\x00\r\n") || p.ProbabilityBPS <= 0 || p.ProbabilityBPS > 10000 {
			return ErrConfig
		}
		if cfg.Enabled && amount > budget {
			return ErrConfig
		}
		seen[p.ID] = true
		total += p.ProbabilityBPS
	}
	if total != 10000 {
		return ErrConfig
	}
	return nil
}
func maxPrize(cfg Config) int64 {
	var max int64
	for _, p := range cfg.Prizes {
		n, _ := cents(p.AmountUSD)
		if n > max {
			max = n
		}
	}
	return max
}

// Eligible reserves room for the largest possible result, never reweights odds.
func Eligible(cfg Config, spent int64) bool {
	budget, err := cents(cfg.DailyBudgetUSD)
	return err == nil && cfg.Enabled && spent <= budget && budget-spent >= maxPrize(cfg)
}
func selectPrize(cfg Config, ticket int) (Prize, error) {
	if ticket < 0 || ticket >= 10000 {
		return Prize{}, ErrConfig
	}
	for _, p := range cfg.Prizes {
		ticket -= p.ProbabilityBPS
		if ticket < 0 {
			return p, nil
		}
	}
	return Prize{}, ErrConfig
}
func secureTicket() (int, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		return 0, err
	}
	return int(n.Int64()), nil
}
func activityDay(now time.Time) (string, time.Time) {
	t := now.In(Beijing)
	reset := time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, Beijing)
	return t.Format("2006-01-02"), reset
}
