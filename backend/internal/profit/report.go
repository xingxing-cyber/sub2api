package profit

import (
	"context"
	"database/sql"
	"time"
)

type Period struct{ Start, End time.Time }

func Dates(from, to string) (Period, error) {
	start, e1 := time.ParseInLocation(time.DateOnly, from, Beijing)
	last, e2 := time.ParseInLocation(time.DateOnly, to, Beijing)
	if e1 != nil || e2 != nil || start.Year() < 2000 || last.Year() > 2100 || last.Before(start) || last.Sub(start) >= 92*24*time.Hour {
		return Period{}, ErrInvalid
	}
	return Period{start, last.AddDate(0, 0, 1)}, nil
}

// Collapse corrections before computing non-overlapping intervals. NULL prices
// deliberately make a period unknown instead of reviving an older price.
const priced = `WITH changes AS (
 SELECT DISTINCT ON (account_id,cost_mode,effective_at) account_id,cost_mode,effective_at,multiplier,image_price,estimated
 FROM xingxing_account_cost_rules WHERE effective_at<$2 ORDER BY account_id,cost_mode,effective_at DESC,id DESC
), periods AS (
 SELECT *,lead(effective_at,1,$2::timestamptz) OVER (PARTITION BY account_id,cost_mode ORDER BY effective_at) AS until_at FROM changes
), usage_rows AS (
 -- Some video requests also carry image_count. Never charge them per image.
 SELECT u.*,CASE WHEN u.billing_mode='video' OR u.video_count>0 THEN 'multiplier'
                 WHEN u.image_count>0 OR u.billing_mode='image' THEN 'image'
                 ELSE 'multiplier' END AS purchase_mode
 FROM usage_logs u WHERE u.created_at >= $1 AND u.created_at < $2 AND u.billing_type=0
), priced AS (
 SELECT u.*,p.multiplier AS buy_rate,p.image_price,p.estimated,
   CASE WHEN u.purchase_mode='image' THEN CASE WHEN u.image_count>0 THEN u.image_count*p.image_price END
        ELSE coalesce(u.account_stats_cost,u.total_cost)*p.multiplier END AS purchase
 FROM usage_rows u LEFT JOIN periods p ON p.account_id=u.account_id AND p.cost_mode=u.purchase_mode
    AND u.created_at>=p.effective_at AND u.created_at<p.until_at
) `

type Summary struct {
	ImageCount    int64   `json:"image_count"`
	ImageRequests int64   `json:"image_requests"`
	Bucket        string  `json:"bucket"`
	GroupID       int64   `json:"group_id"`
	GroupName     string  `json:"group_name"`
	AccountID     int64   `json:"account_id"`
	Count         int64   `json:"count"`
	Missing       int64   `json:"missing"`
	Estimated     int64   `json:"estimated"`
	Losses        int64   `json:"losses"`
	Revenue       float64 `json:"revenue"`
	Pending       float64 `json:"pending"`
	Covered       float64 `json:"covered"`
	Cost          float64 `json:"cost"`
	Profit        float64 `json:"profit"`
	Base          float64 `json:"base"`
}
type Report struct {
	Total     Summary            `json:"total"`
	Trend     []Summary          `json:"trend"`
	Groups    []Summary          `json:"groups"`
	Accounts  []Summary          `json:"accounts"`
	Recharges map[string]float64 `json:"recharges"`
	Wheel     float64            `json:"wheel"`
	Bonus     float64            `json:"bonus"`
}

// One time-bounded aggregation over wallet requests. Keep PostgreSQL numeric
// arithmetic until after aggregation, including for micro-charges and losses.
const aggregate = priced + `, totals AS (
 SELECT grouping(bucket,gid,account_id) AS kind,bucket,gid,account_id,
 count(*) n, count(*) FILTER (WHERE purchase IS NULL) missing,count(*) FILTER(WHERE estimated AND purchase IS NOT NULL) estimated,
 coalesce(sum(image_count) FILTER(WHERE purchase_mode='image' AND image_count>0),0) images,count(*) FILTER(WHERE purchase_mode='image') image_requests,
 count(*) FILTER(WHERE purchase>actual_cost) losses,
 coalesce(sum(actual_cost),0) revenue,coalesce(sum(actual_cost) FILTER(WHERE purchase IS NULL),0) pending,
 coalesce(sum(actual_cost) FILTER(WHERE purchase IS NOT NULL),0) covered,coalesce(sum(purchase),0) cost,
 coalesce(sum(actual_cost-purchase),0) profit,coalesce(sum(total_cost) FILTER(WHERE purchase IS NOT NULL),0) base
 FROM (SELECT to_char(created_at AT TIME ZONE 'Asia/Shanghai', $3::text) bucket,coalesce(group_id,0) gid,account_id,actual_cost,total_cost,purchase,estimated,image_count,purchase_mode FROM priced) t
 GROUP BY GROUPING SETS ((),(bucket),(gid),(gid,account_id))
) SELECT kind,coalesce(bucket,''),coalesce(gid,0),coalesce(g.name,''),coalesce(account_id,0),n,missing,estimated,losses,revenue,pending,covered,cost,profit,base,images,image_requests
 FROM totals t LEFT JOIN groups g ON g.id=t.gid ORDER BY revenue DESC,gid,account_id`

func (s Store) Report(ctx context.Context, d Period) (Report, error) {
	out := Report{Trend: []Summary{}, Groups: []Summary{}, Accounts: []Summary{}, Recharges: map[string]float64{}}
	mask := "YYYY-MM-DD"
	if d.End.Sub(d.Start) == 24*time.Hour {
		mask = "HH24:00"
	}
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, aggregate, d.Start, d.End, mask)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var r Summary
		var kind int
		if err = rows.Scan(&kind, &r.Bucket, &r.GroupID, &r.GroupName, &r.AccountID, &r.Count, &r.Missing, &r.Estimated, &r.Losses, &r.Revenue, &r.Pending, &r.Covered, &r.Cost, &r.Profit, &r.Base, &r.ImageCount, &r.ImageRequests); err != nil {
			return out, err
		}
		switch kind {
		case 7:
			out.Total = r
		case 3:
			out.Trend = append(out.Trend, r)
		case 5:
			out.Groups = append(out.Groups, r)
		case 4:
			out.Accounts = append(out.Accounts, r)
		}
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	// Gross balance payments, separately by original currency. Neither cash receipts
	// nor grants are added to or deducted from wallet usage a second time.
	payments, err := tx.QueryContext(ctx, `SELECT coalesce(nullif(upper(provider_snapshot->>'currency'),''),'CNY'),sum(pay_amount),sum(coalesce(bonus_amount,0)) FROM payment_orders WHERE order_type='balance' AND paid_at >= $1 AND paid_at < $2 AND completed_at IS NOT NULL GROUP BY 1`, d.Start, d.End)
	if err != nil {
		return out, err
	}
	defer payments.Close()
	for payments.Next() {
		var currency string
		var amount, bonus float64
		if err = payments.Scan(&currency, &amount, &bonus); err != nil {
			return out, err
		}
		out.Recharges[currency] = amount
		out.Bonus += bonus
	}
	if err = payments.Err(); err != nil {
		return out, err
	}
	err = tx.QueryRowContext(ctx, `SELECT coalesce(sum(amount_cents),0)/100.0 FROM xingxing_wheel_draws WHERE created_at >= $1 AND created_at < $2`, d.Start, d.End).Scan(&out.Wheel)
	if err != nil {
		return out, err
	}
	return out, tx.Commit()
}

type Loss struct {
	ImageCount int64     `json:"image_count"`
	ImagePrice *float64  `json:"image_price"`
	ID         int64     `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	GroupID    int64     `json:"group_id"`
	AccountID  int64     `json:"account_id"`
	UserID     int64     `json:"user_id"`
	Model      string    `json:"model"`
	Upstream   string    `json:"upstream"`
	Tier       string    `json:"tier"`
	Rate       float64   `json:"rate"`
	Buy        float64   `json:"buy"`
	Base       float64   `json:"base"`
	Revenue    float64   `json:"revenue"`
	Cost       float64   `json:"cost"`
	Profit     float64   `json:"profit"`
	Input      int64     `json:"input"`
	Output     int64     `json:"output"`
	Read       int64     `json:"read"`
	Write      int64     `json:"write"`
	Estimated  bool      `json:"estimated"`
}

func (s Store) Losses(ctx context.Context, d Period, group, account, before int64) ([]Loss, error) {
	rows, err := s.DB.QueryContext(ctx, priced+`SELECT id,created_at,coalesce(group_id,0),account_id,user_id,coalesce(nullif(requested_model,''),model),coalesce(nullif(upstream_model,''),model),coalesce(service_tier,''),rate_multiplier,coalesce(buy_rate,0),coalesce(account_stats_cost,total_cost),actual_cost,purchase,actual_cost-purchase,input_tokens,output_tokens,cache_read_tokens,cache_creation_tokens,estimated,CASE WHEN purchase_mode='image' THEN image_count ELSE 0 END,image_price
 FROM priced WHERE purchase>actual_cost AND ($3::bigint<0 OR coalesce(group_id,0)=$3) AND ($4::bigint=0 OR account_id=$4) AND ($5::bigint=0 OR id<$5) ORDER BY id DESC LIMIT 51`, d.Start, d.End, group, account, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Loss{}
	for rows.Next() {
		var l Loss
		if err = rows.Scan(&l.ID, &l.CreatedAt, &l.GroupID, &l.AccountID, &l.UserID, &l.Model, &l.Upstream, &l.Tier, &l.Rate, &l.Buy, &l.Base, &l.Revenue, &l.Cost, &l.Profit, &l.Input, &l.Output, &l.Read, &l.Write, &l.Estimated, &l.ImageCount, &l.ImagePrice); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}
