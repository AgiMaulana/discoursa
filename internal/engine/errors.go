package engine

import "fmt"

// ScraperError is the base error for scraping failures.
type ScraperError struct {
	Msg string
	Err error
}

func (e *ScraperError) Error() string {
	if e.Err != nil {
		if e.Msg == "" || e.Msg == e.Err.Error() {
			return e.Err.Error()
		}
		return fmt.Sprintf("%s: %v", e.Msg, e.Err)
	}
	return e.Msg
}

func (e *ScraperError) Unwrap() error { return e.Err }

// AuthenticationError indicates missing, invalid, or expired Instagram auth.
type AuthenticationError struct {
	Msg string
}

func (e *AuthenticationError) Error() string { return e.Msg }

// RateLimitError indicates Instagram rate-limited requests beyond retry budget.
type RateLimitError struct {
	Msg string
}

func (e *RateLimitError) Error() string { return e.Msg }
