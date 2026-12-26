package xsource

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/AgiMaulana/discoursa/internal/models"
	"github.com/AgiMaulana/discoursa/internal/parser"
	"github.com/AgiMaulana/discoursa/internal/session"
)

const (
	defaultAPIBaseURL = "https://x.com/i/api/graphql"
	// DefaultTweetDetailQueryID is X's web GraphQL query ID for TweetDetail.
	// Can be overridden via X_TWEET_DETAIL_QUERY_ID env var or APIEngine.QueryID.
	DefaultTweetDetailQueryID = "nBS-WpgA6ZG0CyNHD517JQ"
)

// AuthError indicates missing, invalid, or expired X auth cookies.
type AuthError struct{ Msg string }

func (e *AuthError) Error() string { return e.Msg }

// RateLimitError indicates X rate-limited requests beyond the retry budget.
type RateLimitError struct{ Msg string }

func (e *RateLimitError) Error() string { return e.Msg }

var defaultTweetDetailFeatures = map[string]bool{
	"rweb_tipjar_consumption_enabled":                                         true,
	"responsive_web_graphql_exclude_directive_enabled":                        true,
	"verified_phone_label_enabled":                                            false,
	"creator_subscriptions_tweet_preview_api_enabled":                         true,
	"responsive_web_graphql_timeline_navigation_enabled":                      true,
	"responsive_web_graphql_skip_user_profile_image_extensions_enabled":       false,
	"communities_web_enable_tweet_community_results_fetch":                    true,
	"c9s_tweet_anatomy_moderator_badge_enabled":                               true,
	"articles_preview_enabled":                                                true,
	"responsive_web_edit_tweet_api_enabled":                                   true,
	"graphql_is_translatable_rweb_tweet_is_translatable_enabled":              true,
	"view_counts_everywhere_api_enabled":                                      true,
	"longform_notetweets_consumption_enabled":                                 true,
	"responsive_web_twitter_article_tweet_consumption_enabled":                true,
	"tweet_awards_web_tipping_enabled":                                        false,
	"creator_subscriptions_quote_tweet_preview_enabled":                       false,
	"freedom_of_speech_not_reach_fetch_enabled":                               true,
	"standardized_nudges_misinfo":                                             true,
	"tweet_with_visibility_results_prefer_gql_limited_actions_policy_enabled": true,
	"rweb_video_timestamps_enabled":                                           true,
	"longform_notetweets_rich_text_read_enabled":                              true,
	"longform_notetweets_inline_media_enabled":                                true,
	"responsive_web_enhance_cards_enabled":                                    false,
}

var defaultTweetDetailFieldToggles = map[string]bool{
	"withArticleRichContentState": true,
	"withArticlePlainText":        false,
	"withGrokAnalyze":             false,
	"withDisallowedReplyControls": false,
}

// APIEngine scrapes X replies via X's web GraphQL TweetDetail endpoint.
type APIEngine struct {
	Session session.Info
	BaseURL string
	QueryID string
	Client  *http.Client
}

// NewAPIEngine constructs an X APIEngine using the provided session.
func NewAPIEngine(sess session.Info) *APIEngine {
	qid := strings.TrimSpace(os.Getenv("X_TWEET_DETAIL_QUERY_ID"))
	if qid == "" {
		qid = DefaultTweetDetailQueryID
	}
	return &APIEngine{
		Session: sess,
		BaseURL: defaultAPIBaseURL,
		QueryID: qid,
	}
}

func (e *APIEngine) httpClient(cfg models.ScrapeConfig) (*http.Client, error) {
	if e.Client != nil {
		return e.Client, nil
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if cfg.Proxy != "" {
		proxyURL, err := url.Parse(cfg.Proxy)
		if err != nil {
			return nil, fmt.Errorf("invalid proxy URL %q: %w", cfg.Proxy, err)
		}
		transport.Proxy = http.ProxyURL(proxyURL)
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, nil
}

// Scrape fetches replies for target using TweetDetail cursor pagination.
func (e *APIEngine) Scrape(
	ctx context.Context,
	target Target,
	cfg models.ScrapeConfig,
	onProgress models.ProgressFunc,
) (*models.ScrapeResult, error) {
	startTime := time.Now()
	client, err := e.httpClient(cfg)
	if err != nil {
		return nil, err
	}

	baseURL := strings.TrimRight(e.BaseURL, "/")
	if baseURL == "" {
		baseURL = defaultAPIBaseURL
	}
	queryID := e.QueryID
	if queryID == "" {
		queryID = DefaultTweetDetailQueryID
	}

	headers := BuildAPIHeaders(e.Session, target.CanonicalURL)
	dedup := parser.NewDeduplicator()
	var (
		totalReported *int
		postMeta      *models.PostMetadata
		cursor        string
		stopReason    = "completed"
		warnings      []string
	)

	seenCursors := make(map[string]struct{})
	featuresJSON, _ := json.Marshal(defaultTweetDetailFeatures)
	togglesJSON, _ := json.Marshal(defaultTweetDetailFieldToggles)

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if cfg.Limit > 0 && dedup.Len() >= cfg.Limit {
			stopReason = "limit_reached"
			break
		}

		vars := map[string]any{
			"focalTweetId":                           target.TweetID,
			"with_rux_injections":                    false,
			"rankingMode":                            "Relevance",
			"includePromotedContent":                 false,
			"withCommunity":                          true,
			"withQuickPromoteEligibilityTweetFields": true,
			"withBirdwatchNotes":                     true,
			"withVoice":                              true,
		}
		if cursor != "" {
			vars["cursor"] = cursor
		}
		varsJSON, _ := json.Marshal(vars)

		params := url.Values{}
		params.Set("variables", string(varsJSON))
		params.Set("features", string(featuresJSON))
		params.Set("fieldToggles", string(togglesJSON))
		endpoint := fmt.Sprintf("%s/%s/TweetDetail?%s", baseURL, queryID, params.Encode())

		payload, err := e.requestJSON(ctx, client, endpoint, headers, cfg)
		if err != nil {
			if dedup.Len() > 0 && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
				warnings = append(warnings, fmt.Sprintf("Stopped early after %d replies: %v", dedup.Len(), err))
				stopReason = "partial"
				break
			}
			return nil, err
		}

		page := ParseTweetDetailPayload(payload, target.TweetID, target.CanonicalURL, "api")
		if page.PostMetadata != nil && postMeta == nil {
			postMeta = page.PostMetadata
			postMeta.OriginalURL = target.OriginalURL
		}
		if page.TotalCount != nil && totalReported == nil {
			tc := *page.TotalCount
			totalReported = &tc
		}

		added := 0
		for _, c := range page.Comments {
			if !cfg.IncludeReplies && c.IsReply {
				continue
			}
			if dedup.Add(c) {
				added++
			}
		}

		if onProgress != nil {
			tr := 0
			if totalReported != nil {
				tr = *totalReported
			}
			onProgress(models.ProgressEvent{
				ScrapedCount:  dedup.Len(),
				TotalReported: tr,
				Stage:         "replies",
			})
		}

		// Expand module-level ShowMore / ShowMoreThreads cursors for nested replies when IncludeReplies is enabled.
		if cfg.IncludeReplies && len(page.ReplyCursors) > 0 && (cfg.Limit <= 0 || dedup.Len() < cfg.Limit) {
			replyQueue := append([]string(nil), page.ReplyCursors...)
			for len(replyQueue) > 0 {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				if cfg.Limit > 0 && dedup.Len() >= cfg.Limit {
					stopReason = "limit_reached"
					break
				}
				rc := replyQueue[0]
				replyQueue = replyQueue[1:]
				if rc == "" {
					continue
				}
				if _, seen := seenCursors[rc]; seen {
					continue
				}
				seenCursors[rc] = struct{}{}

				rVars := map[string]any{
					"focalTweetId":                           target.TweetID,
					"with_rux_injections":                    false,
					"rankingMode":                            "Relevance",
					"includePromotedContent":                 false,
					"withCommunity":                          true,
					"withQuickPromoteEligibilityTweetFields": true,
					"withBirdwatchNotes":                     true,
					"withVoice":                              true,
					"cursor":                                 rc,
				}
				rVarsJSON, _ := json.Marshal(rVars)
				rParams := url.Values{}
				rParams.Set("variables", string(rVarsJSON))
				rParams.Set("features", string(featuresJSON))
				rParams.Set("fieldToggles", string(togglesJSON))
				rEndpoint := fmt.Sprintf("%s/%s/TweetDetail?%s", baseURL, queryID, rParams.Encode())

				rPayload, rErr := e.requestJSON(ctx, client, rEndpoint, headers, cfg)
				if rErr != nil {
					if errors.Is(rErr, context.Canceled) || errors.Is(rErr, context.DeadlineExceeded) {
						return nil, rErr
					}
					warnings = append(warnings, fmt.Sprintf("Skipped nested reply thread cursor: %v", rErr))
					continue
				}
				rPage := ParseTweetDetailPayload(rPayload, target.TweetID, target.CanonicalURL, "api")
				rAdded := 0
				for _, c := range rPage.Comments {
					if dedup.Add(c) {
						rAdded++
					}
				}
				if rAdded > 0 {
					for _, deeper := range rPage.ReplyCursors {
						if _, seen := seenCursors[deeper]; !seen {
							replyQueue = append(replyQueue, deeper)
						}
					}
					if onProgress != nil {
						tr := 0
						if totalReported != nil {
							tr = *totalReported
						}
						onProgress(models.ProgressEvent{
							ScrapedCount:  dedup.Len(),
							TotalReported: tr,
							Stage:         "replies",
						})
					}
				}
				if err := sleepJitter(ctx, cfg.DelayMin, cfg.DelayMax); err != nil {
					return nil, err
				}
			}
		}

		if cfg.Limit > 0 && dedup.Len() >= cfg.Limit {
			stopReason = "limit_reached"
			break
		}
		if !page.HasNextPage || page.NextCursor == "" || added == 0 {
			break
		}
		if _, seen := seenCursors[page.NextCursor]; seen {
			break
		}
		seenCursors[page.NextCursor] = struct{}{}
		cursor = page.NextCursor

		if err := sleepJitter(ctx, cfg.DelayMin, cfg.DelayMax); err != nil {
			return nil, err
		}
	}

	return &models.ScrapeResult{
		Platform:           "x",
		PostURL:            target.CanonicalURL,
		OriginalURL:        target.OriginalURL,
		Shortcode:          target.TweetID,
		MediaID:            target.TweetID,
		EngineUsed:         "api",
		RequestLimit:       cfg.Limit,
		IncludeReplies:     cfg.IncludeReplies,
		StopReason:         stopReason,
		Comments:           dedup.ToSlice(cfg.Limit),
		TotalReportedCount: totalReported,
		ElapsedSeconds:     time.Since(startTime).Seconds(),
		Warnings:           warnings,
		PostMetadata:       postMeta,
	}, nil
}

func (e *APIEngine) requestJSON(
	ctx context.Context,
	client *http.Client,
	endpoint string,
	headers http.Header,
	cfg models.ScrapeConfig,
) (map[string]any, error) {
	maxRetries := cfg.MaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}

	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, fmt.Errorf("build X request: %w", err)
		}
		req.Header = headers.Clone()

		resp, err := client.Do(req)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil, err
			}
			lastErr = err
			if attempt < maxRetries {
				if err := backoff(ctx, attempt, 0); err != nil {
					return nil, err
				}
				continue
			}
			return nil, fmt.Errorf("network error requesting X GraphQL API: %w", err)
		}

		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
		resp.Body.Close()

		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, &AuthError{
				Msg: fmt.Sprintf("X API returned HTTP %d. Check auth_token/ct0 — run `discoursa login --platform x` or set X_AUTH_TOKEN and X_CT0.", resp.StatusCode),
			}
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			if attempt < maxRetries {
				retryAfter := parseRetryAfter(resp.Header.Get("Retry-After"))
				if err := backoff(ctx, attempt, retryAfter); err != nil {
					return nil, err
				}
				continue
			}
			return nil, &RateLimitError{
				Msg: "X rate-limited requests (HTTP 429). Wait a few minutes or increase --delay-min / --delay-max.",
			}
		}
		if resp.StatusCode >= 500 {
			if attempt < maxRetries {
				if err := backoff(ctx, attempt, 0); err != nil {
					return nil, err
				}
				continue
			}
			return nil, fmt.Errorf("X server error (HTTP %d)", resp.StatusCode)
		}
		if resp.StatusCode != http.StatusOK {
			snippet := string(body)
			if len(snippet) > 200 {
				snippet = snippet[:200]
			}
			return nil, fmt.Errorf("unexpected HTTP %d from X API: %s", resp.StatusCode, snippet)
		}
		if readErr != nil {
			return nil, fmt.Errorf("read X response body: %w", readErr)
		}

		var data map[string]any
		if err := json.Unmarshal(body, &data); err != nil {
			return nil, fmt.Errorf("X returned non-JSON response (possible login wall or query ID drift): %w", err)
		}
		return data, nil
	}
	return nil, fmt.Errorf("X request failed after %d retries: %w", maxRetries, lastErr)
}

func parseRetryAfter(header string) time.Duration {
	if header == "" {
		return 0
	}
	secs, err := strconv.ParseFloat(strings.TrimSpace(header), 64)
	if err != nil {
		return 0
	}
	if secs < 1 {
		secs = 1
	}
	return time.Duration(secs * float64(time.Second))
}

func backoff(ctx context.Context, attempt int, override time.Duration) error {
	delay := override
	if delay <= 0 {
		secs := math.Min(30.0, math.Pow(2, float64(attempt))+0.2+rand.Float64()*0.8)
		delay = time.Duration(secs * float64(time.Second))
	}
	return sleepContext(ctx, delay)
}

func sleepJitter(ctx context.Context, minD, maxD time.Duration) error {
	if maxD <= 0 {
		return nil
	}
	if minD < 0 {
		minD = 0
	}
	if maxD < minD {
		maxD = minD
	}
	delay := minD
	if maxD > minD {
		delay += time.Duration(rand.Int64N(int64(maxD - minD)))
	}
	return sleepContext(ctx, delay)
}

func sleepContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
