// Package redact hides values that look like passwords and keys before text
// leaves Athar (Markdown export, the history server for agents). It knows
// common formats only: a secret written in an unusual way stays visible, so
// callers tell the user to check the text.
package redact

import (
	"regexp"
	"strings"
)

// Mark replaces a hidden value.
const Mark = "[hidden]"

// whole are formats that are a secret from start to end.
var whole = []*regexp.Regexp{
	// Private keys, also with escaped line breaks or cut before the end.
	regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----.*?(?:-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----|\z)`),
	regexp.MustCompile(`\bsk-[A-Za-z0-9_-]{16,}`),                            // OpenAI, Anthropic and others
	regexp.MustCompile(`\b(?:sk|rk|whsec)_(?:live_|test_)?[A-Za-z0-9]{16,}`), // Stripe
	regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9]{20,}`),                       // GitHub
	regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{20,}`),
	regexp.MustCompile(`\bglpat-[A-Za-z0-9_.-]{16,}`),  // GitLab
	regexp.MustCompile(`\bxox[a-z]-[A-Za-z0-9-]{10,}`), // Slack
	regexp.MustCompile(`\bxapp-[A-Za-z0-9-]{10,}`),
	regexp.MustCompile(`\bhooks\.slack\.com/services/[A-Za-z0-9/]+`),
	regexp.MustCompile(`\b(?:AKIA|ASIA)[A-Z0-9]{16}\b`), // AWS key id
	regexp.MustCompile(`\bAIza[A-Za-z0-9_-]{30,}`),      // Google
	regexp.MustCompile(`\bya29\.[A-Za-z0-9_-]{20,}`),
	regexp.MustCompile(`\bGOCSPX-[A-Za-z0-9_-]{20,}`),
	regexp.MustCompile(`\bnpm_[A-Za-z0-9]{30,}`),
	regexp.MustCompile(`\bpypi-[A-Za-z0-9_-]{30,}`),
	regexp.MustCompile(`\bhf_[A-Za-z0-9]{20,}`),
	regexp.MustCompile(`\b(?:gsk_|xai-|dop_v1_|shpat_)[A-Za-z0-9]{20,}`),
	regexp.MustCompile(`\bSG\.[A-Za-z0-9_-]{16,}\.[A-Za-z0-9_-]{16,}`),                   // SendGrid
	regexp.MustCompile(`\b[0-9]{8,10}:AA[A-Za-z0-9_-]{30,}`),                             // Telegram bots
	regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}(?:\.[A-Za-z0-9_-]*)?`), // JWT
}

// deco is what Markdown, JSON and shells put around a name or a value.
const deco = "[\"'`*\\\\]*"

// value is a quoted text or one word.
const value = "(?:\\\\?\"[^\"\\\\\\n]+|'[^'\\n]+|`[^`\\n]+|[^\\s\"'`*,;<>|]+)"

// parts are patterns whose groups 1 and 3 stay and whose group 2 is hidden.
var parts = []*regexp.Regexp{
	// scheme://user:password@host
	regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://[^\s/:@"'<>]*:)([^\s/@"'<>]+)(@)`),
	// Authorization: Bearer …
	regexp.MustCompile(`(?i)(\b(?:bearer|basic)\s+)([A-Za-z0-9._~+/=-]{12,})()`),
	// password: x · API_KEY=x · "client_secret": "x" · **token**: `x`
	regexp.MustCompile(`(?i)([\w.-]*(?:passw(?:or)?d|passphrase|passcode|pwd|secret|token|api[_-]?key|access[_-]?key|private[_-]?key|account[_-]?key|credentials?)[\w.-]*` +
		deco + `\s*(?::=|=>|[:=])[*]*\s*[*]*)(` + value + `)()`),
	// --password x
	regexp.MustCompile(`(?i)(--?(?:password|passwd|pass|token|api-key|secret|access-key)\s+)(` + value + `)()`),
	// the password is x
	regexp.MustCompile(`(?i)(\b(?:password|passphrase|passcode|pwd)\s+(?:is|was)\s+[*]*)(` + value + `)()`),
	// كلمة السر: x · الباسورد هو x
	regexp.MustCompile(`((?:كلم[ةه]\s+(?:ال)?(?:سر|مرور)|(?:ال)?باس\s?وورد|(?:ال)?باسورد|(?:ال)?رقم\s+(?:ال)?سري)` + deco + `\s*(?:[:=]|هي|هو)[*]*\s*[*]*)(` + value + `)()`),
}

// plain are values after "token:" and the like that are code, not a secret.
var plain = regexp.MustCompile(`(?i)^(?:string|str|int|bool|boolean|bytes|number|null|nil|none|true|false|undefined|optional|required|\$.*|\{.*|\[.*|\(.*|process\.env.*|os\.(?:environ|getenv).*|\w[\w.]*\(.*)$`)

// Text hides secrets in s and returns how many values it hid.
func Text(s string) (string, int) {
	n := 0
	for _, re := range whole {
		s = re.ReplaceAllStringFunc(s, func(string) string {
			n++
			return Mark
		})
	}
	for _, re := range parts {
		s = replaceGroup(re, s, &n)
	}
	return s, n
}

func replaceGroup(re *regexp.Regexp, s string, n *int) string {
	var b strings.Builder
	last := 0
	for _, m := range re.FindAllStringSubmatchIndex(s, -1) {
		from, to := m[4], m[5]
		// keep the opening quote; the closing one is not part of the match
		for from < to && strings.IndexByte("\\\"'`", s[from]) >= 0 {
			from++
		}
		v := s[from:to]
		if v == "" || strings.HasPrefix(v, strings.TrimSuffix(Mark, "]")) || plain.MatchString(v) {
			continue
		}
		b.WriteString(s[last:from])
		b.WriteString(Mark)
		last = to
		*n++
	}
	if last == 0 {
		return s
	}
	b.WriteString(s[last:])
	return b.String()
}
