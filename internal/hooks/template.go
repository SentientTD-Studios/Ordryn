package hooks

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const maxTitleRunes = 120
const maxContentRunes = 2000

var tokenRe = regexp.MustCompile(`\{([a-zA-Z_]+)\}`)
var mentionRe = regexp.MustCompile(`(?i)@(everyone|here)\b`)

// Interpolate replaces {tokens}. Unknown tokens become empty.
func Interpolate(tmpl string, vars map[string]string) string {
	return tokenRe.ReplaceAllStringFunc(tmpl, func(m string) string {
		name := strings.Trim(m, "{}")
		if vars == nil {
			return ""
		}
		return vars[strings.ToLower(name)]
	})
}

func truncateRunes(s string, max int) string {
	if max <= 0 || s == "" {
		return s
	}
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	if max < 1 {
		return ""
	}
	return string(runes[:max]) + "…"
}

func stripBroadcastMentions(s string) string {
	return strings.TrimSpace(mentionRe.ReplaceAllString(s, ""))
}

func prepareContent(s string) string {
	s = stripBroadcastMentions(s)
	s = strings.TrimSpace(s)
	return truncateRunes(s, maxContentRunes)
}

func truncateTitle(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\n", " ")
	return truncateRunes(s, maxTitleRunes)
}

func priorityLabel(p int) string {
	switch p {
	case 1:
		return "Low"
	case 2:
		return "Medium"
	case 3:
		return "High"
	default:
		return "None"
	}
}

// ActorViaLocalAgent is Event.ActorVia for a change a user's local AI agent made as them.
const ActorViaLocalAgent = "local_agent"

// messageVars is vars for rendering message text: a change made through a
// local AI agent reads "{actor} (via AI agent)" wherever a template names the
// actor. Structured fields keep the plain actor and actor_via.
func messageVars(vars map[string]string) map[string]string {
	if vars["actor_via"] != ActorViaLocalAgent || vars["actor"] == "" {
		return vars
	}
	out := make(map[string]string, len(vars))
	for k, v := range vars {
		out[k] = v
	}
	out["actor"] = vars["actor"] + " (via AI agent)"
	return out
}
