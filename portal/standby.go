package main

import (
	"context"
	"time"
)

const (
	reconnectBudget = 30 * time.Second
	idleDelay       = 30 * time.Second
	retryPeriod     = 60 * time.Second
)

// All accesses during HTTP service are protected by portal.mu.
type setupClock struct {
	lastActivity time.Time
	nextCheck    time.Time
	cancelCheck  context.CancelFunc
}

// Called with p.mu held. Stop waiting on background nmcli commands when
// a phone starts using the portal.
func (p *portal) recordActivity() {
	p.lastActivity = time.Now()
	if p.cancelCheck != nil {
		p.cancelCheck()
	}
}

func (p *portal) idle(now time.Time) bool {
	return !p.busy && now.Sub(p.lastActivity) >= idleDelay
}

func visible(clients []profile, nets []network) []profile {
	seen := make(map[string]bool, len(nets))
	for _, n := range nets {
		seen[n.SSID] = true
	}
	var result []profile
	for _, c := range clients {
		if seen[c.SSID] {
			result = append(result, c)
		}
	}
	return result
}

// Keep the AP up while looking for a reason to switch. Some drivers cannot
// scan in AP mode. An empty result (or only our AP) needs a station-mode scan.
func (r radio) shouldRetry(ctx context.Context) bool {
	r.ctx = ctx
	clients := r.clients()
	if len(clients) == 0 || ctx.Err() != nil {
		return false
	}
	nets := r.scan()
	if ctx.Err() != nil {
		return false
	}
	if len(visible(clients, nets)) > 0 {
		return true
	}
	for _, n := range nets {
		if n.SSID != apName {
			return false
		}
	}
	return true
}

// Never hold the HTTP lock across nmcli. Claim the switch atomically with
// respect to a new page visit, activity notification or submitted form.
func (p *portal) poll(parent context.Context, now time.Time, check func(context.Context) bool) (phase, bool) {
	p.mu.Lock()
	if !p.idle(now) {
		p.mu.Unlock()
		return setup, false
	}
	if now.Before(p.nextCheck) {
		p.mu.Unlock()
		return standby, false
	}
	p.nextCheck = now.Add(retryPeriod)
	ctx, cancel := context.WithTimeout(parent, 18*time.Second)
	defer cancel()
	p.cancelCheck = cancel
	p.mu.Unlock()

	retry := check(ctx) && ctx.Err() == nil
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cancelCheck = nil
	if !p.idle(now) {
		return setup, false
	}
	if retry {
		p.busy = true
		return offline, true
	}
	return standby, false
}
