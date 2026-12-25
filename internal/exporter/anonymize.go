package exporter

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/AgiMaulana/discoursa/internal/models"
)

var mentionPattern = regexp.MustCompile(`@([A-Za-z0-9._]+)`)

// AnonymizeComments returns a deep copy of comments with usernames, full names,
// user IDs, and in-text @mentions of known commenters deterministically replaced
// with sequential pseudonyms (user_001, user_002, ...).
func AnonymizeComments(comments []models.Comment) []models.Comment {
	if len(comments) == 0 {
		return nil
	}

	handleMap := make(map[string]string, len(comments))
	nextIdx := 1

	aliasFor := func(username string) string {
		key := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(username, "@")))
		if key == "" {
			return "user_unknown"
		}
		if alias, ok := handleMap[key]; ok {
			return alias
		}
		alias := fmt.Sprintf("user_%03d", nextIdx)
		nextIdx++
		handleMap[key] = alias
		return alias
	}

	// First pass: assign deterministic aliases in encounter order so @mentions
	// referencing any commenter anywhere in the thread map consistently.
	for _, c := range comments {
		if strings.TrimSpace(c.Username) != "" {
			_ = aliasFor(c.Username)
		}
	}

	out := make([]models.Comment, len(comments))
	for i, c := range comments {
		cloned := c
		cloned.Username = aliasFor(c.Username)
		cloned.FullName = ""
		cloned.UserID = ""
		if cloned.Text != "" {
			cloned.Text = mentionPattern.ReplaceAllStringFunc(cloned.Text, func(match string) string {
				handle := strings.ToLower(strings.TrimPrefix(match, "@"))
				if alias, ok := handleMap[handle]; ok {
					return "@" + alias
				}
				return match
			})
		}
		out[i] = cloned
	}
	return out
}

var (
	emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	phonePattern = regexp.MustCompile(`\b(?:\+?\d[\d\-\s]{7,}\d)\b`)
)

// RedactTextForLLM replaces all @mentions (known or external), email addresses, and phone numbers
// using handleMap when known or deterministic @mentioned_NNN aliases otherwise.
func RedactTextForLLM(text string, handleMap map[string]string) string {
	if text == "" {
		return ""
	}
	redacted := emailPattern.ReplaceAllString(text, "[email_redacted]")
	redacted = phonePattern.ReplaceAllString(redacted, "[phone_redacted]")
	extIdx := 1
	extMap := map[string]string{}
	redacted = mentionPattern.ReplaceAllStringFunc(redacted, func(match string) string {
		handle := strings.ToLower(strings.TrimPrefix(match, "@"))
		if handle == "" {
			return match
		}
		if alias, ok := handleMap[handle]; ok {
			return "@" + alias
		}
		if alias, ok := extMap[handle]; ok {
			return "@" + alias
		}
		alias := fmt.Sprintf("mentioned_%03d", extIdx)
		extIdx++
		extMap[handle] = alias
		return "@" + alias
	})
	return redacted
}

// AnonymizeCommentsForLLM produces a strictly redacted copy safe for LLM prompts,
// replacing every username, full name, user ID, @mention (including external mentions),
// email address, and phone number while returning the handle->alias map for quote redaction.
func AnonymizeCommentsForLLM(comments []models.Comment) ([]models.Comment, map[string]string) {
	if len(comments) == 0 {
		return nil, map[string]string{}
	}
	handleMap := make(map[string]string, len(comments))
	nextIdx := 1
	aliasFor := func(username string) string {
		key := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(username, "@")))
		if key == "" {
			return "user_unknown"
		}
		if alias, ok := handleMap[key]; ok {
			return alias
		}
		alias := fmt.Sprintf("user_%03d", nextIdx)
		nextIdx++
		handleMap[key] = alias
		return alias
	}
	for _, c := range comments {
		if strings.TrimSpace(c.Username) != "" {
			_ = aliasFor(c.Username)
		}
	}
	out := make([]models.Comment, len(comments))
	for i, c := range comments {
		cloned := c
		cloned.Username = aliasFor(c.Username)
		cloned.FullName = ""
		cloned.UserID = ""
		cloned.Text = RedactTextForLLM(cloned.Text, handleMap)
		out[i] = cloned
	}
	return out, handleMap
}
