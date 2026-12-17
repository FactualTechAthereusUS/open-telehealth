// Package meta sends server-side Conversions API (CAPI) events to Meta. Every send
// is gated behind the SendConversions flag, so the integration can be wired
// everywhere yet stay completely inert until it's deliberately turned on.
package meta

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
)

// Tracker is the one operation callers need: fire a conversion event. The default
// impl no-ops when conversions are off; tests use a fake.
type Tracker interface {
	Track(ctx context.Context, e Event) error
}

type Config struct {
	PixelID       string
	AccessToken   string
	APIVersion    string
	TestEventCode string
	Enabled       bool // the META_SEND_CONVERSIONS master switch
}

type client struct {
	cfg  Config
	http *http.Client
	now  func() time.Time
}

func NewTracker(cfg Config) Tracker {
	if cfg.APIVersion == "" {
		cfg.APIVersion = "v21.0"
	}
	return &client{cfg: cfg, http: &http.Client{Timeout: 10 * time.Second}, now: time.Now}
}

// Track POSTs one event to Meta. It is a no-op — returns nil without any network
// call — unless conversions are enabled AND the pixel/token are configured. So it
// is always safe to call from the checkout and webhook paths.
func (c *client) Track(ctx context.Context, e Event) error {
	if !c.cfg.Enabled || c.cfg.PixelID == "" || c.cfg.AccessToken == "" {
		return nil
	}

	payload := buildPayload(e, c.now().Unix(), c.cfg.TestEventCode)
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	url := fmt.Sprintf("https://graph.facebook.com/%s/%s/events?access_token=%s",
		c.cfg.APIVersion, c.cfg.PixelID, c.cfg.AccessToken)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(resp.Body)
		// event_id/name are non-PHI; the body may echo hashed ids but no clinical data.
		log.Printf("meta capi: event=%s id=%s http=%d body=%s", e.Name, e.EventID, resp.StatusCode, string(respBody))
		return fmt.Errorf("meta capi http %d", resp.StatusCode)
	}
	return nil
}
