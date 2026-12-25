package monitor

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var ErrSessionBusy = errors.New("instagram account session is currently locked by another running job")

type lockPayload struct {
	Account   string `json:"account"`
	WorkerID  string `json:"worker_id"`
	PID       int    `json:"pid"`
	ExpiresAt string `json:"expires_at"`
}

// AccountLock represents an acquired process-safe filesystem lock for a bound Instagram account.
type AccountLock struct {
	path     string
	workerID string
}

func sanitizeLockName(account string) string {
	a := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(account, "@")))
	if a == "" {
		return "default_account"
	}
	var b strings.Builder
	for _, r := range a {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "default_account"
	}
	return b.String()
}

// AcquireAccountLock atomically acquires a process-safe lock file with a lease TTL.
// If an existing lock's lease has expired (e.g. crashed process), it is safely reclaimed.
func AcquireAccountLock(lockDir, account, workerID string, ttl time.Duration, now time.Time) (*AccountLock, error) {
	if strings.TrimSpace(lockDir) == "" {
		cfgDir, err := os.UserConfigDir()
		if err != nil || cfgDir == "" {
			lockDir = filepath.Join(".ig-scraper", "locks")
		} else {
			lockDir = filepath.Join(cfgDir, "ig-scraper", "locks")
		}
	}
	if err := os.MkdirAll(lockDir, 0o700); err != nil {
		return nil, fmt.Errorf("create lock dir: %w", err)
	}
	if ttl <= 0 {
		ttl = 15 * time.Minute
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}

	lockPath := filepath.Join(lockDir, sanitizeLockName(account)+".lock")
	payload := lockPayload{
		Account:   sanitizeLockName(account),
		WorkerID:  workerID,
		PID:       os.Getpid(),
		ExpiresAt: now.Add(ttl).UTC().Format(time.RFC3339),
	}
	data, _ := json.Marshal(payload)

	for attempt := 0; attempt < 2; attempt++ {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, werr := f.Write(data)
			cerr := f.Close()
			if werr != nil {
				_ = os.Remove(lockPath)
				return nil, werr
			}
			if cerr != nil {
				_ = os.Remove(lockPath)
				return nil, cerr
			}
			return &AccountLock{path: lockPath, workerID: workerID}, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}

		// Inspect existing lock for lease expiration
		raw, rerr := os.ReadFile(lockPath)
		if rerr != nil {
			if errors.Is(rerr, os.ErrNotExist) {
				continue
			}
			return nil, ErrSessionBusy
		}
		var existing lockPayload
		if json.Unmarshal(raw, &existing) == nil && existing.ExpiresAt != "" {
			if exp, perr := time.Parse(time.RFC3339, existing.ExpiresAt); perr == nil && !now.Before(exp) {
				// Stale lease expired; remove and retry once
				_ = os.Remove(lockPath)
				continue
			}
		}
		return nil, ErrSessionBusy
	}
	return nil, ErrSessionBusy
}

// Release frees the acquired account lock if it is still owned by this worker.
func (l *AccountLock) Release() {
	if l == nil || l.path == "" {
		return
	}
	raw, err := os.ReadFile(l.path)
	if err == nil {
		var cur lockPayload
		if json.Unmarshal(raw, &cur) == nil && cur.WorkerID != l.workerID {
			return
		}
	}
	_ = os.Remove(l.path)
}
