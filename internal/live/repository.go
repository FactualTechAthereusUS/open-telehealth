package live

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Today is the headline row above the globe, counted from our own records rather
// than from analytics: revenue is what Stripe actually settled, approvals are
// prescriptions a physician signed. Hourly arrays are 24 slots, midnight first,
// so the sparklines plot real shape instead of a generated curve.
type Today struct {
	ConsultsStarted int   `json:"consults_started"`
	RxApproved      int   `json:"rx_approved"`
	RevenueCents    int64 `json:"revenue_cents"`

	ConsultsHourly []int   `json:"consults_hourly"`
	RxHourly       []int   `json:"rx_hourly"`
	RevenueHourly  []int64 `json:"revenue_hourly"`

	// ApprovalRate is approved / decided over 30 days, as a percentage. Nil when
	// nothing has been decided — the UI shows a dash rather than a made-up 0%.
	ApprovalRate *float64 `json:"approval_rate"`
	// AvgResponseMinutes is submitted to reviewed, averaged over 30 days. Nil
	// until at least one case has been reviewed.
	AvgResponseMinutes *float64 `json:"avg_response_minutes"`
	// AwaitingReview is the physician queue depth right now.
	AwaitingReview int `json:"awaiting_review"`
	// RefillsDue is boxes held pending a 90-day check-in.
	RefillsDue int `json:"refills_due"`
}

type Repository interface {
	Today(ctx context.Context) (*Today, error)
}

type repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) Repository {
	return &repository{db: db}
}

// hourlyCTE builds 24 midnight-first buckets for one table/timestamp pair. Using
// generate_series means empty hours come back as 0 rather than being missing,
// so the array is always 24 long and the sparkline never shifts.
const todayQuery = `
WITH hours AS (SELECT generate_series(0, 23) AS h),
consults AS (
  SELECT extract(hour FROM created_at)::int AS h, count(*)::int AS n
  FROM intakes WHERE created_at >= date_trunc('day', now()) GROUP BY 1
),
rx AS (
  SELECT extract(hour FROM created_at)::int AS h, count(*)::int AS n
  FROM prescriptions WHERE created_at >= date_trunc('day', now()) GROUP BY 1
),
rev AS (
  SELECT extract(hour FROM paid_at)::int AS h, sum(amount_cents)::bigint AS n
  FROM payments WHERE paid_at >= date_trunc('day', now()) GROUP BY 1
)
SELECT
  (SELECT coalesce(sum(n), 0)::int FROM consults),
  (SELECT coalesce(sum(n), 0)::int FROM rx),
  (SELECT coalesce(sum(n), 0)::bigint FROM rev),
  (SELECT array_agg(coalesce(consults.n, 0) ORDER BY hours.h) FROM hours LEFT JOIN consults ON consults.h = hours.h),
  (SELECT array_agg(coalesce(rx.n, 0) ORDER BY hours.h) FROM hours LEFT JOIN rx ON rx.h = hours.h),
  (SELECT array_agg(coalesce(rev.n, 0) ORDER BY hours.h) FROM hours LEFT JOIN rev ON rev.h = hours.h),
  (SELECT count(*)::int FROM cases WHERE status = 'awaiting_doctor_review'),
  (SELECT count(*)::int FROM cases WHERE status = 'awaiting_checkin'),
  (SELECT count(*)::int FROM cases WHERE decision IS NOT NULL AND reviewed_at >= now() - INTERVAL '30 days'),
  (SELECT count(*)::int FROM cases WHERE decision = 'approved' AND reviewed_at >= now() - INTERVAL '30 days'),
  -- Cast to float8: avg() yields numeric, which pgx will not scan into *float64.
  (SELECT avg(extract(epoch FROM (reviewed_at - submitted_at)) / 60)::float8
     FROM cases WHERE reviewed_at IS NOT NULL AND reviewed_at >= now() - INTERVAL '30 days')
`

func (r *repository) Today(ctx context.Context) (*Today, error) {
	var t Today
	var decided, approved int
	var avgMinutes *float64

	err := r.db.QueryRow(ctx, todayQuery).Scan(
		&t.ConsultsStarted,
		&t.RxApproved,
		&t.RevenueCents,
		&t.ConsultsHourly,
		&t.RxHourly,
		&t.RevenueHourly,
		&t.AwaitingReview,
		&t.RefillsDue,
		&decided,
		&approved,
		&avgMinutes,
	)
	if err != nil {
		return nil, err
	}

	if decided > 0 {
		rate := (float64(approved) / float64(decided)) * 100
		t.ApprovalRate = &rate
	}
	t.AvgResponseMinutes = avgMinutes

	return &t, nil
}
