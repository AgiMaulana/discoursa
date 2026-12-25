package analytics

import (
	"sort"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/models"
)

// ResolvedCommenter describes a unique commenter identity with resolution provenance.
type ResolvedCommenter struct {
	IdentityKey    string   `json:"identity_key"` // "id:<uid>" or "handle:<lower>"
	UserID         string   `json:"user_id,omitempty"`
	PrimaryHandle  string   `json:"primary_handle,omitempty"`
	Aliases        []string `json:"aliases,omitempty"`
	Confidence     string   `json:"confidence"` // "id", "handle"
	IsVerified     bool     `json:"is_verified"`
	CommentCount   int      `json:"comment_count"`
	TotalLikes     int      `json:"total_likes"`
	Posts          []string `json:"posts,omitempty"`
	SampleComments []string `json:"sample_comments,omitempty"`
	CommentIDs     []string `json:"comment_ids,omitempty"`
}

// IdentityResolution reports resolved commenters alongside unresolved and ambiguous handle counts.
type IdentityResolution struct {
	Commenters          map[string]*ResolvedCommenter
	CommentToIdentity   map[string]string // comment index key -> identity key (empty if unresolved/ambiguous)
	TotalComments       int
	ResolvedComments    int
	ResolvedByID        int
	ResolvedByHandle    int
	UnresolvedComments  int
	AmbiguousHandles    []string
	IdentityCoveragePct float64
}

// ResolveIdentities performs ID-first commenter resolution with safe normalized handle fallback.
// If the same handle appears with two conflicting non-empty UserIDs, handle-only rows for that
// handle are treated as ambiguous/unresolved rather than silently merging distinct people.
func ResolveIdentities(comments []models.Comment) IdentityResolution {
	res := IdentityResolution{
		Commenters:        make(map[string]*ResolvedCommenter),
		CommentToIdentity: make(map[string]string, len(comments)),
		TotalComments:     len(comments),
	}

	// Pass 1: discover handle -> set of observed UserIDs to detect conflicts and safely link handle-only rows
	// when a handle uniquely maps to one known UserID.
	handleToIDs := make(map[string]map[string]struct{})
	for _, c := range comments {
		uid := strings.TrimSpace(c.UserID)
		h := NormalizeHandle(c.Username)
		if uid != "" && h != "" {
			if handleToIDs[h] == nil {
				handleToIDs[h] = make(map[string]struct{})
			}
			handleToIDs[h][uid] = struct{}{}
		}
	}

	ambiguousSet := make(map[string]bool)
	uniqueHandleToUID := make(map[string]string)
	for h, ids := range handleToIDs {
		if len(ids) > 1 {
			ambiguousSet[h] = true
			res.AmbiguousHandles = append(res.AmbiguousHandles, h)
		} else if len(ids) == 1 {
			for uid := range ids {
				uniqueHandleToUID[h] = uid
			}
		}
	}
	sort.Strings(res.AmbiguousHandles)

	// Pass 2: assign each comment to an identity key
	type tracker struct {
		rc       *ResolvedCommenter
		postSet  map[string]bool
		aliasSet map[string]bool
	}
	trackers := make(map[string]*tracker)

	for _, c := range comments {
		uid := strings.TrimSpace(c.UserID)
		h := NormalizeHandle(c.Username)
		var key, conf string

		if uid != "" {
			key = "id:" + uid
			conf = "id"
			res.ResolvedByID++
		} else if h != "" && h != "unknown" && h != "user_unknown" {
			if ambiguousSet[h] {
				// Conflicting UserIDs observed for this handle; refuse unsafe merge.
				res.UnresolvedComments++
				continue
			}
			if mappedUID, ok := uniqueHandleToUID[h]; ok {
				key = "id:" + mappedUID
				conf = "id"
				uid = mappedUID
				res.ResolvedByID++
			} else {
				key = "handle:" + h
				conf = "handle"
				res.ResolvedByHandle++
			}
		} else {
			res.UnresolvedComments++
			continue
		}

		res.ResolvedComments++
		if c.ID != "" {
			res.CommentToIdentity[c.ID] = key
		}

		tr, ok := trackers[key]
		if !ok {
			tr = &tracker{
				rc: &ResolvedCommenter{
					IdentityKey:   key,
					UserID:        uid,
					PrimaryHandle: h,
					Confidence:    conf,
				},
				postSet:  map[string]bool{},
				aliasSet: map[string]bool{},
			}
			trackers[key] = tr
			res.Commenters[key] = tr.rc
		}
		if tr.rc.UserID == "" && uid != "" {
			tr.rc.UserID = uid
			tr.rc.Confidence = "id"
		}
		if h != "" {
			if tr.rc.PrimaryHandle == "" {
				tr.rc.PrimaryHandle = h
			}
			if !tr.aliasSet[h] {
				tr.aliasSet[h] = true
				tr.rc.Aliases = append(tr.rc.Aliases, h)
			}
		}
		if c.IsVerified {
			tr.rc.IsVerified = true
		}
		tr.rc.CommentCount++
		tr.rc.TotalLikes += c.LikeCount
		if c.PostShortcode != "" && !tr.postSet[c.PostShortcode] {
			tr.postSet[c.PostShortcode] = true
			tr.rc.Posts = append(tr.rc.Posts, c.PostShortcode)
		}
		if c.ID != "" {
			tr.rc.CommentIDs = append(tr.rc.CommentIDs, c.ID)
		}
		if len(tr.rc.SampleComments) < 3 && strings.TrimSpace(c.Text) != "" {
			tr.rc.SampleComments = append(tr.rc.SampleComments, strings.TrimSpace(c.Text))
		}
	}

	res.IdentityCoveragePct = pct(res.ResolvedComments, res.TotalComments)
	return res
}
