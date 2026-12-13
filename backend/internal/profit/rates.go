// Package profit estimates wallet margins from usage logs without affecting billing.
package profit

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"
)

var ErrInvalid = errors.New("invalid profit parameters")
var ErrConflict = errors.New("account or price changed")
var price = regexp.MustCompile(`^(0|[1-9][0-9]{0,4})(\.[0-9]{1,8})?$`)
var Beijing = time.FixedZone("UTC+8", 8*3600)

type Store struct{ DB *sql.DB }
type Rule struct {
	Mode        string    `json:"mode"`
	ImagePrice  *string   `json:"image_price"`
	ID          int64     `json:"id"`
	EffectiveAt time.Time `json:"effective_at"`
	Multiplier  *string   `json:"multiplier"`
	Estimated   bool      `json:"estimated"`
	Note        string    `json:"note"`
	Actor       int64     `json:"actor"`
	CreatedAt   time.Time `json:"created_at"`
	Superseded  bool      `json:"superseded"`
}
type Account struct {
	ImagePrice       *string           `json:"image_price"`
	ImageEstimated   bool              `json:"image_estimated"`
	ImageEffectiveAt *time.Time        `json:"image_effective_at"`
	ID               int64             `json:"id"`
	Revision         int64             `json:"revision"`
	Name             string            `json:"name"`
	Host             string            `json:"host"`
	Groups           map[string]string `json:"groups"`
	Multiplier       *string           `json:"multiplier"`
	Estimated        bool              `json:"estimated"`
	EffectiveAt      *time.Time        `json:"effective_at"`
	Next             *time.Time        `json:"next"`
	Archived         bool              `json:"archived"`
}

// Never send account credentials, URL paths, userinfo or query strings to analytics.
func host(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	return strings.ToLower(u.Host)
}
func (s Store) Accounts(ctx context.Context) ([]Account, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id,a.name, COALESCE(a.credentials->>'base_url',''), a.deleted_at IS NOT NULL,
 COALESCE(g.groups,'{}'), COALESCE(r.revision,0),p.multiplier,p.effective_at,COALESCE(p.estimated,false),r.upcoming,
 i.image_price,i.effective_at,COALESCE(i.estimated,false)
 FROM accounts a
 LEFT JOIN (SELECT ag.account_id,jsonb_object_agg(g.id::text,g.name) AS groups FROM account_groups ag JOIN groups g ON g.id=ag.group_id GROUP BY ag.account_id) g ON g.account_id=a.id
 LEFT JOIN (SELECT account_id,max(id) revision,min(effective_at) FILTER(WHERE effective_at>now()) upcoming FROM xingxing_account_cost_rules GROUP BY account_id) r ON r.account_id=a.id
 LEFT JOIN LATERAL (SELECT multiplier,effective_at,estimated FROM xingxing_account_cost_rules WHERE account_id=a.id AND cost_mode='multiplier' AND effective_at<=now() ORDER BY effective_at DESC,id DESC LIMIT 1) p ON true
 LEFT JOIN LATERAL (SELECT image_price,effective_at,estimated FROM xingxing_account_cost_rules WHERE account_id=a.id AND cost_mode='image' AND effective_at<=now() ORDER BY effective_at DESC,id DESC LIMIT 1) i ON true
 ORDER BY a.deleted_at IS NOT NULL, a.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Account{}
	for rows.Next() {
		var a Account
		var raw string
		var groups []byte
		if err = rows.Scan(&a.ID, &a.Name, &raw, &a.Archived, &groups, &a.Revision, &a.Multiplier, &a.EffectiveAt, &a.Estimated, &a.Next, &a.ImagePrice, &a.ImageEffectiveAt, &a.ImageEstimated); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(groups, &a.Groups); err != nil {
			return nil, err
		}
		a.Host = host(raw)
		out = append(out, a)
	}
	return out, rows.Err()
}
func (s Store) History(ctx context.Context, id int64) ([]Rule, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,effective_at,multiplier,estimated,note,actor_id,created_at,cost_mode,image_price,row_number() OVER(PARTITION BY cost_mode,effective_at ORDER BY id DESC)>1 FROM xingxing_account_cost_rules WHERE account_id=$1 ORDER BY effective_at DESC,id DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Rule{}
	for rows.Next() {
		var r Rule
		if err = rows.Scan(&r.ID, &r.EffectiveAt, &r.Multiplier, &r.Estimated, &r.Note, &r.Actor, &r.CreatedAt, &r.Mode, &r.ImagePrice, &r.Superseded); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type Target struct {
	ID       int64 `json:"id"`
	Revision int64 `json:"revision"`
}
type Change struct {
	Mode        string    `json:"mode"`
	ImagePrice  string    `json:"image_price"`
	Targets     []Target  `json:"targets"`
	EffectiveAt time.Time `json:"effective_at"`
	Multiplier  string    `json:"multiplier"`
	Clear       bool      `json:"clear"`
	Estimated   bool      `json:"estimated"`
	Note        string    `json:"note"`
}

func (s Store) Save(ctx context.Context, c Change, actor int64) error {
	if len(c.Targets) == 0 || len(c.Targets) > 2000 || c.EffectiveAt.Year() < 2000 || c.EffectiveAt.Year() > 2100 || actor <= 0 || utf8.RuneCountInString(c.Note) > 160 || strings.ContainsRune(c.Note, 0) {
		return ErrInvalid
	}
	// Clients predating image prices submit only multiplier.
	if c.Mode == "" {
		c.Mode = "multiplier"
	}
	var rate, imagePrice any
	value := c.Multiplier
	switch c.Mode {
	case "multiplier":
		if c.ImagePrice != "" {
			return ErrInvalid
		}
	case "image":
		if c.Multiplier != "" {
			return ErrInvalid
		}
		value = c.ImagePrice
	default:
		return ErrInvalid
	}
	if c.Clear {
		if value != "" || c.Estimated {
			return ErrInvalid
		}
	} else {
		v, err := strconv.ParseFloat(value, 64)
		if err != nil || !price.MatchString(value) || v <= 0 || v > 10000 {
			return ErrInvalid
		}
		if c.Mode == "image" {
			imagePrice = value
		} else {
			rate = value
		}
	}
	seen := map[int64]bool{}
	ids, revs := []int64{}, []int64{}
	for _, t := range c.Targets {
		if t.ID <= 0 || t.Revision < 0 || seen[t.ID] {
			return ErrInvalid
		}
		seen[t.ID] = true
		ids = append(ids, t.ID)
		revs = append(revs, t.Revision)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Serialize infrequent edits on this private table only. Reports and gateway writes stay independent.
	if _, err = tx.ExecContext(ctx, `LOCK TABLE xingxing_account_cost_rules IN SHARE ROW EXCLUSIVE MODE`); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO xingxing_account_cost_rules(account_id,effective_at,multiplier,estimated,note,actor_id,cost_mode,image_price)
 SELECT a.id,$3,$4,$5,$6,$7,$8,$9 FROM unnest($1::bigint[],$2::bigint[]) t(id,revision) JOIN accounts a ON a.id=t.id
 LEFT JOIN (SELECT account_id,max(id) revision FROM xingxing_account_cost_rules GROUP BY account_id) r ON r.account_id=a.id
 WHERE coalesce(r.revision,0)=t.revision`, pq.Array(ids), pq.Array(revs), c.EffectiveAt, rate, c.Estimated, strings.TrimSpace(c.Note), actor, c.Mode, imagePrice)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != int64(len(ids)) {
		return ErrConflict
	}
	return tx.Commit()
}
