package admin

import (
	"context"
	"strings"

	"github.com/FactualTechAthereusUS/open-telehealth/internal/domain"
	"github.com/FactualTechAthereusUS/open-telehealth/internal/dto"
)

// pharmacyEventLimit caps the activity feed. It is a feed, not a log — the full
// history stays in pharmacy_orders.
const pharmacyEventLimit = 60

// throughputDays must match the window in PharmacyThroughput30dAdmin. The series
// is padded to this length so a partner with no orders still renders a flat line
// rather than an empty sparkline.
const throughputDays = 30

func (s *service) ListPharmacies(ctx context.Context) (*dto.AdminPharmacyList, error) {
	rows, err := s.repo.ListPharmacies(ctx)
	if err != nil {
		return nil, err
	}
	countRows, err := s.repo.PharmacyOrderCounts(ctx)
	if err != nil {
		return nil, err
	}
	prepRows, err := s.repo.PharmacyPrepTimes(ctx)
	if err != nil {
		return nil, err
	}
	throughputRows, err := s.repo.PharmacyThroughput(ctx)
	if err != nil {
		return nil, err
	}
	unserved, err := s.repo.PharmacyUnservedStates(ctx)
	if err != nil {
		return nil, err
	}
	eventRows, err := s.repo.ListPharmacyEvents(ctx, pharmacyEventLimit)
	if err != nil {
		return nil, err
	}

	counts := foldPharmacyCounts(countRows)
	prep := make(map[string]PharmacyPrepRow, len(prepRows))
	for _, p := range prepRows {
		prep[p.PharmacyCode] = p
	}
	throughput := make(map[string][]int, len(rows))
	for _, t := range throughputRows {
		throughput[t.PharmacyCode] = append(throughput[t.PharmacyCode], t.Orders)
	}

	items := make([]dto.AdminPharmacy, 0, len(rows))
	for _, r := range rows {
		c := counts[r.Code]
		if c.Transmit == nil {
			c = newPharmacyCounts()
		}

		var avgPrep *float64
		shipped := 0
		if p, ok := prep[r.Code]; ok && p.ShippedOrders > 0 {
			avg := p.PrepHoursSum / float64(p.ShippedOrders)
			avgPrep = &avg
			shipped = p.ShippedOrders
		}

		series := throughput[r.Code]
		for len(series) < throughputDays {
			series = append(series, 0)
		}

		products := r.Products
		if products == nil {
			products = []string{}
		}

		items = append(items, dto.AdminPharmacy{
			Code:          r.Code,
			Name:          r.Name,
			Integration:   r.Integration,
			Status:        r.Status,
			StatesCovered: r.StatesCovered,
			Products:      products,
			IsPrimary:     r.IsPrimary,
			Policy: dto.AdminPharmacyPolicy{
				Configured:      r.HasPolicy,
				HonorsRefills:   r.HonorsRefills,
				SealedBudDays:   r.SealedBudDays,
				PunctureBudDays: r.PunctureBudDays,
				MaxRxPerMonth:   r.MaxRxPerMonth,
			},
			Counts:        c,
			AvgPrepHours:  avgPrep,
			ShippedIn30d:  shipped,
			Throughput30d: series,
		})
	}

	events := make([]dto.AdminPharmacyEvent, 0, len(eventRows))
	for _, e := range eventRows {
		events = append(events, dto.AdminPharmacyEvent{
			PharmacyCode: e.PharmacyCode,
			Kind:         e.Kind,
			At:           e.At,
			ReferenceID:  e.ReferenceID,
			Detail:       truncateDetail(e.Detail),
		})
	}

	if unserved == nil {
		unserved = []string{}
	}
	return &dto.AdminPharmacyList{Items: items, Events: events, UnservedStates: unserved}, nil
}

func (s *service) ListPharmacyOrders(ctx context.Context, code string, limit int32) (*dto.AdminPharmacyOrderList, error) {
	rows, err := s.repo.ListPharmacyOrders(ctx, code, limit)
	if err != nil {
		return nil, err
	}
	items := make([]dto.AdminPharmacyOrder, 0, len(rows))
	for _, r := range rows {
		items = append(items, dto.AdminPharmacyOrder{
			ID:                r.ID.String(),
			ReferenceID:       r.ReferenceID,
			ExternalOrderID:   r.ExternalOrderID,
			TransmitStatus:    r.TransmitStatus,
			FulfillmentStatus: r.FulfillmentStatus,
			TrackingNumber:    r.TrackingNumber,
			TransmitAttempts:  r.TransmitAttempts,
			LastError:         truncateDetail(r.LastError),
			PatientName:       strings.TrimSpace(r.FirstName + " " + r.LastName),
			Medication:        strings.TrimSpace(r.Molecule + " " + r.Strength),
			CreatedAt:         r.CreatedAt,
			TransmittedAt:     r.TransmittedAt,
			ShippedAt:         r.ShippedAt,
			DeliveredAt:       r.DeliveredAt,
		})
	}
	return &dto.AdminPharmacyOrderList{Items: items}, nil
}

// SetPharmacyStatus is the routing kill switch: 'inactive' drops the partner out
// of the coverage and formulation queries the resolver reads, so it stops
// receiving new prescriptions immediately.
func (s *service) SetPharmacyStatus(ctx context.Context, code, status string) (*dto.AdminPharmacy, error) {
	if status != "active" && status != "inactive" {
		return nil, domain.ErrValidationFailed
	}
	if _, err := s.repo.SetPharmacyStatus(ctx, code, status); err != nil {
		return nil, err
	}
	// Re-list so the caller gets the same fully-derived row the console renders,
	// counts and throughput included.
	list, err := s.ListPharmacies(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list.Items {
		if list.Items[i].Code == code {
			return &list.Items[i], nil
		}
	}
	return nil, domain.ErrPharmacyNotFound
}

func newPharmacyCounts() dto.AdminPharmacyCounts {
	return dto.AdminPharmacyCounts{
		Transmit:    map[string]int{},
		Fulfillment: map[string]int{},
	}
}

// foldPharmacyCounts turns the grouped rows into per-partner tallies. The status
// keys come straight from the rows, so adding a fulfillment status in the
// database needs no change here.
func foldPharmacyCounts(rows []PharmacyCountRow) map[string]dto.AdminPharmacyCounts {
	out := map[string]dto.AdminPharmacyCounts{}
	for _, r := range rows {
		c, ok := out[r.PharmacyCode]
		if !ok {
			c = newPharmacyCounts()
		}
		c.Transmit[r.TransmitStatus] += r.Orders
		if r.FulfillmentStatus != "" {
			c.Fulfillment[r.FulfillmentStatus] += r.Orders
		}
		c.Total += r.Orders

		switch {
		case r.TransmitStatus == "failed":
			c.Failed += r.Orders
		case r.TransmitStatus == "pending":
			c.AwaitingTransmit += r.Orders
		case r.TransmitStatus == "sent" && !r.Shipped:
			c.AwaitingDispense += r.Orders
		}
		if r.Shipped {
			c.Shipped += r.Orders
		}
		if r.Delivered {
			c.Delivered += r.Orders
		}
		out[r.PharmacyCode] = c
	}
	return out
}

// truncateDetail keeps event details to a single readable line. last_error can
// carry a whole upstream response body, and the console shows it in a narrow
// rail — the full text stays in pharmacy_orders for anyone debugging.
func truncateDetail(s string) string {
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = s[:i]
	}
	const max = 160
	if len(s) > max {
		return s[:max] + "…"
	}
	return s
}
