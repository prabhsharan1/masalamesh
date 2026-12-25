package admission

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
	"unicode"

	"github.com/prabhsharan1/masalamesh/backend/internal/corpus"
)

var stopWords = map[string]struct{}{
	"a": {}, "an": {}, "the": {}, "is": {}, "are": {},
	"do": {}, "does": {}, "you": {}, "your": {}, "please": {},
	"me": {}, "tell": {}, "what": {}, "can": {}, "i": {},
}

type symbolicRule struct {
	token    string
	keywords []string
}

// symbolicRules captures dietary facets and allergen questions distinctly so
// high-similarity embeddings (e.g. "nuts" vs "dairy", "jain" vs "vegan") never
// collide in the semantic cache.
var symbolicRules = []symbolicRule{
	{token: "allergen:nuts", keywords: []string{"nut", "nuts", "cashew", "cashews", "almond", "almonds", "pistachio", "pistachios", "peanut", "peanuts", "nut allergic", "nut allergy"}},
	{token: "allergen:dairy", keywords: []string{"dairy", "milk", "cream", "butter", "ghee", "yogurt", "lactose"}},
	{token: "allergen:gluten", keywords: []string{"gluten", "wheat", "celiac"}},
	{token: "allergen:soy", keywords: []string{"soy", "soya"}},
	{token: "diet:nut_free", keywords: []string{"nut free", "nut-free", "no nuts", "without nuts", "nut allergic", "nut allergy"}},
	{token: "diet:dairy_free", keywords: []string{"dairy free", "dairy-free", "no dairy", "without dairy", "lactose free", "lactose-free"}},
	{token: "diet:gluten_free", keywords: []string{"gluten free", "gluten-free", "no gluten", "without gluten"}},
	{token: "diet:egg_free", keywords: []string{"egg free", "egg-free", "no egg", "no eggs", "eggless"}},
	{token: "diet:jain", keywords: []string{"jain", "no onion", "no garlic", "without onion", "without garlic", "bina pyaaz", "bina lahsun", "pyaaz lahsun"}},
	{token: "diet:vegan", keywords: []string{"vegan", "plant based", "plant-based"}},
	{token: "diet:vegetarian", keywords: []string{"vegetarian", "veg ", "veg?"}},
	{token: "diet:halal", keywords: []string{"halal", "zabiha"}},
}

// Canonicalize lowers, strips punctuation, removes filler stopwords, sorts
// remaining tokens, and returns (normalizedText, sha256Hex).
func Canonicalize(query string) (string, string) {
	lower := strings.ToLower(query)
	var b strings.Builder
	b.Grow(len(lower))
	for _, r := range lower {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	rawTokens := strings.Fields(b.String())
	tokens := make([]string, 0, len(rawTokens))
	for _, t := range rawTokens {
		if _, skip := stopWords[t]; skip {
			continue
		}
		tokens = append(tokens, t)
	}
	if len(tokens) == 0 {
		tokens = rawTokens
	}
	sort.Strings(tokens)
	normalized := strings.Join(tokens, " ")
	sum := sha256.Sum256([]byte(normalized))
	return normalized, hex.EncodeToString(sum[:])
}

// ExtractSymbolicConstraints extracts sorted, deduplicated dietary/allergen
// constraint tokens and matching corpus dish_ids from query.
func ExtractSymbolicConstraints(query string, c *corpus.Corpus) ([]string, []string) {
	lower := " " + strings.ToLower(strings.TrimSpace(query)) + " "
	lowerNorm := " " + normalizeSpacesPunct(lower) + " "

	facetSet := make(map[string]struct{})
	for _, rule := range symbolicRules {
		for _, kw := range rule.keywords {
			if strings.Contains(kw, "-") || strings.Contains(kw, "?") {
				if strings.Contains(lower, kw) {
					facetSet[rule.token] = struct{}{}
					break
				}
				continue
			}
			padded := " " + strings.TrimSpace(kw) + " "
			if strings.Contains(lowerNorm, padded) {
				facetSet[rule.token] = struct{}{}
				break
			}
		}
	}

	dishSet := make(map[string]struct{})
	if c != nil {
		for _, d := range c.Dishes {
			nameNorm := normalizeSpacesPunct(strings.ToLower(d.Name))
			idNorm := strings.ReplaceAll(d.DishID, "_", " ")
			if strings.Contains(lowerNorm, " "+nameNorm+" ") || strings.Contains(lowerNorm, " "+idNorm+" ") {
				dishSet[d.DishID] = struct{}{}
			}
		}
	}

	return sortedKeys(facetSet), sortedKeys(dishSet)
}

// EqualStringSets compares two sorted string slices for exact set equality.
func EqualStringSets(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	sa := append([]string(nil), a...)
	sb := append([]string(nil), b...)
	sort.Strings(sa)
	sort.Strings(sb)
	for i := range sa {
		if sa[i] != sb[i] {
			return false
		}
	}
	return true
}

func normalizeSpacesPunct(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func sortedKeys(m map[string]struct{}) []string {
	if len(m) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
