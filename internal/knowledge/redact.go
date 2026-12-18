package knowledge

import "regexp"

// Entries get committed and synced, so known secret formats are removed on write.
// This is a safety net, not a guarantee: entries still need a human look.
var secretPatterns = []struct {
	label string
	re    *regexp.Regexp
}{
	{"PRIVATE_KEY", regexp.MustCompile(`(?s)-----BEGIN [A-Z ]*PRIVATE KEY-----.*?(-----END [A-Z ]*PRIVATE KEY-----|\z)`)},
	{"API_KEY", regexp.MustCompile(`\bsk-[a-zA-Z0-9_-]{20,}`)},
	{"STRIPE_KEY", regexp.MustCompile(`\b(?:sk|rk|whsec)_(?:live|test)?_?[a-zA-Z0-9]{20,}`)},
	{"NOTION_TOKEN", regexp.MustCompile(`\b(?:secret_|ntn_)[a-zA-Z0-9]{20,}`)},
	{"GITHUB_TOKEN", regexp.MustCompile(`\b(?:gh[pousr]_[a-zA-Z0-9]{20,}|github_pat_[a-zA-Z0-9_]{20,})`)},
	{"SLACK_TOKEN", regexp.MustCompile(`\bxox[abprs]-[a-zA-Z0-9-]{10,}`)},
	{"AWS_ACCESS_KEY", regexp.MustCompile(`\bAKIA[0-9A-Z]{16}\b`)},
	{"BEARER_TOKEN", regexp.MustCompile(`(?i)\bbearer\s+[a-z0-9._-]{20,}`)},
	{"CONNECTION_STRING", regexp.MustCompile(`(?i)\b(?:postgres(?:ql)?|mysql|mongodb|rediss?)(?:\+srv)?://[^\s"'` + "`" + `]+`)},
	{"EMAIL", regexp.MustCompile(`\b[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}\b`)},
}

func redact(s string, found map[string]bool) string {
	for _, p := range secretPatterns {
		if p.re.MatchString(s) {
			found[p.label] = true
			s = p.re.ReplaceAllString(s, "[REDACTED_"+p.label+"]")
		}
	}
	return s
}
