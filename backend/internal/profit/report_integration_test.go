//go:build integration

package profit

import (
	"context"
	"database/sql"
	"github.com/stretchr/testify/require"
	"os"
	"testing"
	"time"
)

func TestWalletMargins(t *testing.T) {
	dsn := os.Getenv("PROFIT_TEST_DSN")
	if dsn == "" {
		t.Skip("requires an isolated postgres database")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx := context.Background()
	s := Store{DB: db}
	// Temporary tables and pg_temp keep the fixture isolated even with an existing schema.
	_, err = db.Exec(`SET search_path=pg_temp;SET TIME ZONE 'UTC';CREATE TEMP TABLE accounts(id bigint primary key,name text,credentials jsonb,deleted_at timestamptz);
 CREATE TEMP TABLE groups(id bigint,name text);CREATE TEMP TABLE account_groups(account_id bigint,group_id bigint);
 CREATE TEMP TABLE payment_orders(order_type text,paid_at timestamptz,completed_at timestamptz,pay_amount numeric,bonus_amount numeric,provider_snapshot jsonb);
 CREATE TEMP TABLE xingxing_wheel_draws(created_at timestamptz,amount_cents bigint);
 CREATE TEMP TABLE usage_logs(id bigserial,image_count int default 0,video_count int default 0,billing_mode text,account_id bigint,created_at timestamptz,total_cost numeric,actual_cost numeric,account_stats_cost numeric,group_id bigint DEFAULT 2,billing_type int DEFAULT 0,user_id bigint DEFAULT 7,requested_model text,model text DEFAULT 'example',upstream_model text,service_tier text,rate_multiplier numeric DEFAULT 0.15,input_tokens int DEFAULT 10,output_tokens int DEFAULT 10,cache_read_tokens int DEFAULT 0,cache_creation_tokens int DEFAULT 0);
 INSERT INTO accounts VALUES(1,'A','{"base_url":"https://demo.example/v1?extra=hidden"}',null),(2,'B','{}',null),(3,'C','{}',null),(4,'D','{}',null);
 INSERT INTO groups VALUES (2,'Pro');INSERT INTO account_groups VALUES(1,2);
 INSERT INTO payment_orders VALUES ('balance','2026-01-01','2026-01-01',100,10,null),('balance','2026-01-01','2026-01-01',20,0,'{"currency":"USD"}'),('balance','2026-01-01',null,300,0,null),('subscription','2026-01-01','2026-01-01',30,0,null);
 INSERT INTO xingxing_wheel_draws VALUES('2026-01-01',45);
 INSERT INTO usage_logs(account_id,created_at,total_cost,actual_cost,account_stats_cost,billing_type) VALUES
 (1,'2025-12-31 15:59:59',200,30,null,0),(1,'2025-12-31 16:00',200,30,null,0),(2,'2026-01-01',300,45,null,0),(3,'2026-01-01',500,75,null,0),(4,'2026-01-01',100,15,null,0),(1,'2026-01-01',100,15,null,1),(1,'2026-01-01 16:00',100,15,200,0)`)
	require.NoError(t, err)
	migration, err := os.ReadFile("../../migrations/262_xingxing_account_cost_rules.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO xingxing_account_cost_rules(account_id,effective_at,multiplier,actor_id) VALUES(1,'2025-01-01',0.12,9)")
	require.NoError(t, err)
	migration, err = os.ReadFile("../../migrations/263_xingxing_image_purchase_price.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	first, err := Dates("2026-01-01", "2026-01-01")
	require.NoError(t, err)
	for i, v := range []string{"0.13", "0.14"} {
		require.NoError(t, s.Save(ctx, Change{Targets: []Target{{int64(i + 2), 0}}, Multiplier: v, EffectiveAt: first.Start}, 9))
	}
	a, err := s.Accounts(ctx)
	require.NoError(t, err)
	require.Equal(t, "demo.example", a[3].Host)
	require.Equal(t, "Pro", a[3].Groups["2"])
	report, err := s.Report(ctx, first)
	require.NoError(t, err)
	require.Equal(t, 165., report.Total.Revenue)
	require.Equal(t, 133., report.Total.Cost)
	require.Equal(t, 17., report.Total.Profit)
	require.Equal(t, 15., report.Total.Pending)
	require.Equal(t, 150., report.Groups[0].Covered)
	require.Len(t, report.Accounts, 4)
	require.Equal(t, 100., report.Recharges["CNY"])
	require.Equal(t, 20., report.Recharges["USD"])
	require.Equal(t, 10., report.Bonus)
	require.Equal(t, 0.45, report.Wheel)
	require.ErrorIs(t, s.Save(ctx, Change{Targets: []Target{{1, 0}, {4, 0}}, Multiplier: "0.1", EffectiveAt: first.Start}, 9), ErrConflict)
	h, err := s.History(ctx, 4)
	require.NoError(t, err)
	require.Empty(t, h)
	ch := Change{Targets: []Target{{1, a[3].Revision}}, Multiplier: "0.15", EffectiveAt: first.End}
	require.NoError(t, s.Save(ctx, ch, 9))
	h, err = s.History(ctx, 1)
	require.NoError(t, err)
	ch.Targets[0].Revision = h[0].ID
	ch.Multiplier = "0.16"
	ch.Estimated = true
	require.NoError(t, s.Save(ctx, ch, 9))
	h, err = s.History(ctx, 1)
	require.NoError(t, err)
	require.True(t, h[1].Superseded)
	both, err := Dates("2026-01-01", "2026-01-02")
	require.NoError(t, err)
	report, err = s.Report(ctx, both)
	require.NoError(t, err)
	require.Len(t, report.Trend, 2)
	require.Equal(t, 0., report.Total.Profit)
	require.EqualValues(t, 1, report.Total.Losses)
	losses, err := s.Losses(ctx, both, 2, 1, 0)
	require.NoError(t, err)
	require.Len(t, losses, 1)
	require.Equal(t, -17., losses[0].Profit)
	require.True(t, losses[0].Estimated)
	require.NoError(t, s.Save(ctx, Change{Targets: []Target{{1, h[0].ID}}, Clear: true, EffectiveAt: first.End.Add(-time.Second)}, 9))
	report, err = s.Report(ctx, both)
	require.NoError(t, err)
	require.EqualValues(t, 1, report.Total.Missing)

	// One provider, two independent prices. Ignore the image's token/statistics base.
	_, err = db.Exec(`INSERT INTO usage_logs(account_id,created_at,group_id,total_cost,actual_cost,account_stats_cost,billing_mode,image_count) VALUES
 (1,'2025-12-31 16:00',3,100,0.08,42,'image',4),
 (1,'2026-01-01 01:00',3,100,0.02,null,'token',1),
 (1,'2026-01-01 02:00',3,100,0.02,null,'image',0)`)
	require.NoError(t, err)
	current, err := s.Accounts(ctx)
	require.NoError(t, err)
	img := Change{Mode: "image", Targets: []Target{{1, current[3].Revision}}, EffectiveAt: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), ImagePrice: "0.005"}
	invalid := img
	invalid.Multiplier = "0.12"
	require.ErrorIs(t, s.Save(ctx, invalid, 9), ErrInvalid)
	require.NoError(t, s.Save(ctx, img, 9))
	current, err = s.Accounts(ctx)
	require.NoError(t, err)
	require.Equal(t, "0.00500000", *current[3].ImagePrice)
	h, err = s.History(ctx, 1)
	require.NoError(t, err)
	require.False(t, h[len(h)-1].Superseded)
	require.Equal(t, "image", h[len(h)-2].Mode)
	report, err = s.Report(ctx, first)
	require.NoError(t, err)
	images := report.Groups[1]
	require.EqualValues(t, 5, images.ImageCount)
	require.EqualValues(t, 3, images.ImageRequests)
	require.Equal(t, 0.025, images.Cost)
	require.Equal(t, 0.075, images.Profit)
	require.Equal(t, 0.02, images.Pending)
	require.Equal(t, 17., report.Groups[0].Profit)
	img.Targets[0].Revision = current[3].Revision
	img.EffectiveAt = first.Start.Add(9 * time.Hour)
	img.ImagePrice = "0.03"
	require.NoError(t, s.Save(ctx, img, 9))
	losses, err = s.Losses(ctx, first, 3, 1, 0)
	require.NoError(t, err)
	require.Len(t, losses, 1)
	require.Equal(t, 0.03, *losses[0].ImagePrice)
	require.EqualValues(t, 1, losses[0].ImageCount)
	require.Equal(t, -0.01, losses[0].Profit)
	current, err = s.Accounts(ctx)
	require.NoError(t, err)
	img.Targets[0].Revision = current[3].Revision
	img.Clear = true
	img.ImagePrice = ""
	require.NoError(t, s.Save(ctx, img, 9))
	report, err = s.Report(ctx, first)
	require.NoError(t, err)
	require.Equal(t, 0.02, report.Groups[1].Cost)
	require.Equal(t, 0.04, report.Groups[1].Pending)
	require.Equal(t, 17., report.Groups[0].Profit)

	_, err = db.Exec(`INSERT INTO usage_logs(account_id,created_at,group_id,total_cost,actual_cost,billing_mode,image_count,video_count) VALUES
 (1,'2025-12-31 20:00',4,10,2,'video',3,0),(1,'2025-12-31 21:00',4,10,2,'token',2,1)`)
	require.NoError(t, err)
	report, err = s.Report(ctx, first)
	require.NoError(t, err)
	require.EqualValues(t, 5, report.Total.ImageCount)
	require.Equal(t, 2.4, report.Groups[1].Cost)
}
