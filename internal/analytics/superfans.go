package analytics

import (
	"fmt"
	"sort"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/models"
)

// SuperfanProfile classifies a commenter's loyalty tier across posts.
type SuperfanProfile struct {
	IdentityKey         string   `json:"identity_key"`
	Username            string   `json:"username"`
	Tier                string   `json:"tier"` // "core_superfan" (3+ posts), "returning" (2 posts), "new" (1 post)
	PostsEngaged        int      `json:"posts_engaged"`
	TotalComments       int      `json:"total_comments"`
	SubstantiveComments int      `json:"substantive_comments"`
	TotalLikes          int      `json:"total_likes"`
	SampleShortcodes    []string `json:"sample_shortcodes,omitempty"`
}

// SeriesRetentionStep tracks how many commenters returned from one post/episode to the next.
type SeriesRetentionStep struct {
	FromPost       string  `json:"from_post"`
	ToPost         string  `json:"to_post"`
	FromCommenters int     `json:"from_commenters"`
	ToCommenters   int     `json:"to_commenters"`
	RetainedCount  int     `json:"retained_count"`
	RetentionPct   float64 `json:"retention_pct"` // Retained / FromCommenters
	JaccardPct     float64 `json:"jaccard_pct"`   // Retained / Union
}

// SuperfanReport summarizes commenter loyalty tiers and sequential series retention.
type SuperfanReport struct {
	TotalUniqueCommenters int                   `json:"total_unique_commenters"`
	NewCount              int                   `json:"new_count"`
	ReturningCount        int                   `json:"returning_count"`
	CoreSuperfanCount     int                   `json:"core_superfan_count"`
	LoyaltyRatePct        float64               `json:"loyalty_rate_pct"` // (Returning + Core) / Total
	CoreSuperfans         []SuperfanProfile     `json:"core_superfans,omitempty"`
	ReturningFans         []SuperfanProfile     `json:"returning_fans,omitempty"`
	SeriesRetention       []SeriesRetentionStep `json:"series_retention,omitempty"`
	CoverageNote          string                `json:"coverage_note"`
}

// AnalyzeSuperfansAndRetention classifies commenters into New (1 post), Returning (2 posts),
// and Core Superfans (3+ posts), and computes sequential series retention across posts.
func AnalyzeSuperfansAndRetention(comments []models.Comment, postOrder []string) SuperfanReport {
	rep := SuperfanReport{}

	type userAgg struct {
		key      string
		username string
		posts    map[string]struct{}
		total    int
		subst    int
		likes    int
	}
	users := map[string]*userAgg{}
	postUsers := map[string]map[string]struct{}{}
	discoveredOrder := []string{}
	seenPost := map[string]bool{}

	for _, c := range comments {
		sc := strings.TrimSpace(c.PostShortcode)
		if sc == "" {
			sc = "general"
		}
		if !seenPost[sc] {
			seenPost[sc] = true
			discoveredOrder = append(discoveredOrder, sc)
		}

		key, _ := resolveIdentityKey(c.UserID, c.Username)
		if key == "" {
			continue
		}
		u, ok := users[key]
		if !ok {
			uname := strings.TrimPrefix(strings.TrimSpace(c.Username), "@")
			if uname == "" {
				uname = key
			}
			u = &userAgg{
				key:      key,
				username: uname,
				posts:    map[string]struct{}{},
			}
			users[key] = u
		}
		u.posts[sc] = struct{}{}
		u.total++
		u.likes += c.LikeCount
		if isNoise, _ := ClassifyNoise(c.Text); !isNoise {
			u.subst++
		}

		if postUsers[sc] == nil {
			postUsers[sc] = map[string]struct{}{}
		}
		postUsers[sc][key] = struct{}{}
	}

	var coreList, retList []SuperfanProfile
	for _, u := range users {
		nPosts := len(u.posts)
		tier := "new"
		switch {
		case nPosts >= 3:
			tier = "core_superfan"
			rep.CoreSuperfanCount++
		case nPosts == 2:
			tier = "returning"
			rep.ReturningCount++
		default:
			rep.NewCount++
		}
		if tier == "new" {
			continue
		}
		scs := make([]string, 0, nPosts)
		for sc := range u.posts {
			scs = append(scs, sc)
		}
		sort.Strings(scs)
		if len(scs) > 5 {
			scs = scs[:5]
		}
		prof := SuperfanProfile{
			IdentityKey:         u.key,
			Username:            u.username,
			Tier:                tier,
			PostsEngaged:        nPosts,
			TotalComments:       u.total,
			SubstantiveComments: u.subst,
			TotalLikes:          u.likes,
			SampleShortcodes:    scs,
		}
		if tier == "core_superfan" {
			coreList = append(coreList, prof)
		} else {
			retList = append(retList, prof)
		}
	}

	sortFans := func(list []SuperfanProfile) {
		sort.Slice(list, func(i, j int) bool {
			if list[i].PostsEngaged != list[j].PostsEngaged {
				return list[i].PostsEngaged > list[j].PostsEngaged
			}
			if list[i].SubstantiveComments != list[j].SubstantiveComments {
				return list[i].SubstantiveComments > list[j].SubstantiveComments
			}
			return list[i].TotalLikes > list[j].TotalLikes
		})
	}
	sortFans(coreList)
	sortFans(retList)
	if len(coreList) > 25 {
		coreList = coreList[:25]
	}
	if len(retList) > 25 {
		retList = retList[:25]
	}

	rep.TotalUniqueCommenters = len(users)
	rep.CoreSuperfans = coreList
	rep.ReturningFans = retList
	if rep.TotalUniqueCommenters > 0 {
		rep.LoyaltyRatePct = pct(rep.CoreSuperfanCount+rep.ReturningCount, rep.TotalUniqueCommenters)
	}

	// Build sequential series retention across ordered posts
	order := postOrder
	if len(order) == 0 {
		order = discoveredOrder
	} else {
		filtered := make([]string, 0, len(order))
		for _, sc := range order {
			if len(postUsers[sc]) > 0 {
				filtered = append(filtered, sc)
			}
		}
		if len(filtered) >= 2 {
			order = filtered
		} else {
			order = discoveredOrder
		}
	}

	for i := 0; i+1 < len(order); i++ {
		fromSC := order[i]
		toSC := order[i+1]
		fromSet := postUsers[fromSC]
		toSet := postUsers[toSC]
		if len(fromSet) == 0 || len(toSet) == 0 {
			continue
		}
		retained := 0
		for k := range fromSet {
			if _, ok := toSet[k]; ok {
				retained++
			}
		}
		union := len(fromSet) + len(toSet) - retained
		rep.SeriesRetention = append(rep.SeriesRetention, SeriesRetentionStep{
			FromPost:       fromSC,
			ToPost:         toSC,
			FromCommenters: len(fromSet),
			ToCommenters:   len(toSet),
			RetainedCount:  retained,
			RetentionPct:   pct(retained, len(fromSet)),
			JaccardPct:     pct(retained, union),
		})
	}

	rep.CoverageNote = fmt.Sprintf("%d unique commenters: %d Core Superfans (3+ posts), %d Returning (2 posts), %d New (1 post) — %.1f%% repeat loyalty.",
		rep.TotalUniqueCommenters, rep.CoreSuperfanCount, rep.ReturningCount, rep.NewCount, rep.LoyaltyRatePct)
	return rep
}

func resolveIdentityKey(userID, username string) (string, string) {
	uid := strings.TrimSpace(userID)
	if uid != "" {
		return "id:" + uid, "id"
	}
	h := NormalizeHandle(username)
	if h != "" && h != "unknown" && h != "user_unknown" {
		return "handle:" + h, "handle"
	}
	return "", "unresolved"
}
