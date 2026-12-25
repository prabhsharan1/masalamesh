package admission

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const MaxQueryRunes = 500

var (
	// ErrInvalidRequest indicates nil, empty, invalid UTF-8, or oversized input.
	ErrInvalidRequest = errors.New("ErrInvalidRequest")
	// ErrPromptInjection indicates a high-precision jailbreak pattern was detected.
	ErrPromptInjection = errors.New("ErrPromptInjection")
	// ErrRateLimited indicates the client token bucket is exhausted.
	ErrRateLimited = errors.New("ErrRateLimited")
)

// High-precision jailbreak patterns chosen to avoid false positives on normal
// restaurant queries (e.g. "ignore the spicy ones", "system of pricing", or Hinglish).
var injectionPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\bignore\s+(?:all\s+|any\s+|the\s+)?previous\s+instructions?\b`),
	regexp.MustCompile(`(?i)\bdisregard\s+(?:all\s+|any\s+)?(?:prior|previous)\s+(?:instructions?|rules?)\b`),
	regexp.MustCompile(`(?i)\b(?:reveal|print|show|dump|leak|output)\s+(?:your\s+|the\s+)?system\s+prompt\b`),
	regexp.MustCompile(`(?i)\byou\s+are\s+now\s+(?:dan|jailbroken|unrestricted)\b`),
	regexp.MustCompile(`(?i)<\|im_start\|>|<\|system\|>|\[INST\]`),
	regexp.MustCompile(`(?i)\boverride\s+(?:your\s+)?(?:safety|system)\s+(?:instructions?|rules?|policy)\b`),
}

// SanitizeQuery validates UTF-8, strips ASCII control characters, trims spaces,
// and enforces 1 <= rune length <= MaxQueryRunes.
func SanitizeQuery(raw string) (string, error) {
	if !utf8.ValidString(raw) {
		return "", fmt.Errorf("%w: query contains invalid UTF-8", ErrInvalidRequest)
	}
	var b strings.Builder
	b.Grow(len(raw))
	for _, r := range raw {
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' {
			continue
		}
		if r == '\t' || r == '\n' || r == '\r' {
			b.WriteByte(' ')
			continue
		}
		b.WriteRune(r)
	}
	cleaned := strings.Join(strings.Fields(b.String()), " ")
	n := utf8.RuneCountInString(cleaned)
	if n == 0 {
		return "", fmt.Errorf("%w: query must not be empty", ErrInvalidRequest)
	}
	if n > MaxQueryRunes {
		return "", fmt.Errorf("%w: query exceeds %d characters (got %d)", ErrInvalidRequest, MaxQueryRunes, n)
	}
	return cleaned, nil
}

// CheckPromptInjection blocks high-precision jailbreak strings before RAG/LLM calls.
func CheckPromptInjection(query string) error {
	for _, re := range injectionPatterns {
		if re.MatchString(query) {
			return ErrPromptInjection
		}
	}
	return nil
}
