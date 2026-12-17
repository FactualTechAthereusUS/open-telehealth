// Package live serves the admin Live View: who is on the site right now, where
// they are, and how far into the funnel they have got.
//
// Presence is ephemeral state, so it is not stored anywhere. PostHog is already
// capturing every pageview with GeoIP enrichment attached, so it acts as the
// event store and this package is only a read layer over it. That also keeps the
// PostHog personal API key server-side — it must never reach the browser.
package live

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Config carries the PostHog project the Live View reads from. Empty APIKey
// disables the feature: the handler returns an empty snapshot rather than an
// error, so the screen degrades to "nobody online" instead of breaking.
type Config struct {
	APIKey    string
	ProjectID string
	Host      string
}

func (c Config) enabled() bool { return c.APIKey != "" && c.ProjectID != "" }

func (c Config) host() string {
	if c.Host != "" {
		return strings.TrimRight(c.Host, "/")
	}
	return "https://us.posthog.com"
}

// Stage is how far into the funnel a visitor has reached, derived from the last
// path they were seen on. Mirrors the stages the admin globe renders.
type Stage string

const (
	StageBrowsing  Stage = "browsing"
	StageCart      Stage = "cart"
	StageCheckout  Stage = "checkout"
	StagePurchased Stage = "purchased"
)

// stageForPath maps a pathname onto a funnel stage. Order matters: the checkout
// completion page is a prefix match away from checkout itself.
func stageForPath(path string) Stage {
	switch {
	case strings.HasPrefix(path, "/checkout/complete"):
		return StagePurchased
	case strings.HasPrefix(path, "/checkout"):
		return StageCheckout
	case strings.HasPrefix(path, "/intake"), strings.HasPrefix(path, "/approval"):
		return StageCart
	default:
		return StageBrowsing
	}
}

// Session is one visitor currently on the site.
type Session struct {
	ID          string  `json:"id"`
	Stage       Stage   `json:"stage"`
	Lat         float64 `json:"lat"`
	Lng         float64 `json:"lng"`
	City        string  `json:"city"`
	Region      string  `json:"region"`
	Country     string  `json:"country"`
	CountryCode string  `json:"country_code"`
	Path        string  `json:"path"`
	// SeenAt is the last event we saw from this visitor, as epoch milliseconds so
	// the browser can age it out without parsing dates.
	SeenAt int64 `json:"seen_at"`
}

// Counts is the headline row above the globe.
type Counts struct {
	Visitors    int `json:"visitors"`
	Sessions    int `json:"sessions"`
	CartsActive int `json:"carts_active"`
	CheckingOut int `json:"checking_out"`
	Purchased   int `json:"purchased"`
}

// Snapshot is everything the Live View needs for one poll.
type Snapshot struct {
	Sessions []Session `json:"sessions"`
	Counts   Counts    `json:"counts"`
	// Enabled is false when PostHog is not configured, so the UI can say so
	// rather than implying nobody is on the site.
	Enabled bool `json:"enabled"`
	// Today is counted from our own database, independent of PostHog.
	Today *Today `json:"today,omitempty"`
}

// Gateway reads live presence out of PostHog.
type Gateway struct {
	cfg    Config
	client *http.Client
}

func NewGateway(cfg Config) *Gateway {
	return &Gateway{cfg: cfg, client: &http.Client{Timeout: 15 * time.Second}}
}

// hogQL groups the last window of events by session, keeping each visitor's most
// recent path and location. Sessions without GeoIP coordinates are dropped —
// they cannot be placed on the globe, and a session at (0,0) would land in the
// Atlantic.
const hogQL = `
SELECT
  $session_id AS sid,
  argMax(properties.$pathname, timestamp) AS path,
  argMax(properties.$geoip_latitude, timestamp) AS lat,
  argMax(properties.$geoip_longitude, timestamp) AS lng,
  argMax(properties.$geoip_city_name, timestamp) AS city,
  argMax(properties.$geoip_subdivision_1_name, timestamp) AS region,
  argMax(properties.$geoip_country_name, timestamp) AS country,
  argMax(properties.$geoip_country_code, timestamp) AS cc,
  toUnixTimestamp64Milli(max(timestamp)) AS seen_ms
FROM events
WHERE timestamp > now() - INTERVAL %d MINUTE
  AND $session_id IS NOT NULL
  AND properties.$geoip_latitude IS NOT NULL
GROUP BY sid
ORDER BY seen_ms DESC
LIMIT 500
`

type queryResponse struct {
	Results [][]any `json:"results"`
}

// Snapshot returns everyone seen in the last windowMinutes. A disabled or failing
// PostHog yields an empty snapshot rather than an error: the Live View is a
// dashboard, and a blank globe is a better failure than a broken admin page.
func (g *Gateway) Snapshot(ctx context.Context, windowMinutes int) (*Snapshot, error) {
	if !g.cfg.enabled() {
		return &Snapshot{Sessions: []Session{}, Enabled: false}, nil
	}
	if windowMinutes <= 0 {
		windowMinutes = 30
	}

	body, err := json.Marshal(map[string]any{
		"query": map[string]any{
			"kind":  "HogQLQuery",
			"query": fmt.Sprintf(hogQL, windowMinutes),
		},
	})
	if err != nil {
		return nil, err
	}

	url := fmt.Sprintf("%s/api/projects/%s/query/", g.cfg.host(), g.cfg.ProjectID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+g.cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")

	res, err := g.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("posthog query: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("posthog query: status %d", res.StatusCode)
	}

	var parsed queryResponse
	if err := json.NewDecoder(res.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("posthog decode: %w", err)
	}

	snap := &Snapshot{Sessions: make([]Session, 0, len(parsed.Results)), Enabled: true}
	for _, row := range parsed.Results {
		s, ok := rowToSession(row)
		if !ok {
			continue
		}
		snap.Sessions = append(snap.Sessions, s)
		snap.Counts.Sessions++
		switch s.Stage {
		case StagePurchased:
			snap.Counts.Purchased++
		case StageCheckout:
			snap.Counts.CheckingOut++
			snap.Counts.Visitors++
		case StageCart:
			snap.Counts.CartsActive++
			snap.Counts.Visitors++
		default:
			snap.Counts.Visitors++
		}
	}
	return snap, nil
}

// rowToSession maps one positional HogQL row. Rows arrive as a JSON array in the
// SELECT's column order, so the indexes below track the query above.
func rowToSession(row []any) (Session, bool) {
	if len(row) < 9 {
		return Session{}, false
	}
	lat, latOK := toFloat(row[2])
	lng, lngOK := toFloat(row[3])
	if !latOK || !lngOK || (lat == 0 && lng == 0) {
		return Session{}, false
	}
	path := toStr(row[1])
	seen, _ := toFloat(row[8])
	return Session{
		ID:          toStr(row[0]),
		Stage:       stageForPath(path),
		Lat:         lat,
		Lng:         lng,
		City:        toStr(row[4]),
		Region:      toStr(row[5]),
		Country:     toStr(row[6]),
		CountryCode: toStr(row[7]),
		Path:        path,
		SeenAt:      int64(seen),
	}, true
}

func toStr(v any) string {
	s, _ := v.(string)
	return s
}

// PostHog returns numbers as JSON numbers, but geo values can come back as
// strings depending on how the property was written, so accept both.
func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case string:
		var f float64
		if _, err := fmt.Sscanf(n, "%g", &f); err == nil {
			return f, true
		}
	}
	return 0, false
}
