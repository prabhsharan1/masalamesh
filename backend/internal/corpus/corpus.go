package corpus

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

// Nutrition captures macro estimates for a dish.
type Nutrition struct {
	Calories int `json:"calories"`
	ProteinG int `json:"protein_g"`
	CarbsG   int `json:"carbs_g"`
	FatG     int `json:"fat_g"`
}

// Dish represents a single menu item from menu-corpus.json.
type Dish struct {
	DishID        string    `json:"dish_id"`
	Name          string    `json:"name"`
	Category      string    `json:"category"`
	PriceUSD      float64   `json:"price_usd"`
	SpiceLevel    int       `json:"spice_level"`
	Description   string    `json:"description"`
	Ingredients   []string  `json:"ingredients"`
	Allergens     []string  `json:"allergens"`
	DietaryFacets []string  `json:"dietary_facets"`
	Nutrition     Nutrition `json:"nutrition"`
}

// Policy represents a restaurant policy entry from menu-corpus.json.
type Policy struct {
	DocKey  string `json:"doc_key"`
	Title   string `json:"title"`
	Content string `json:"content"`
}

// SimulatorPrompt represents one vetted prompt allowed on /v1/demo/simulate.
type SimulatorPrompt struct {
	PromptID        string   `json:"prompt_id"`
	Query           string   `json:"query"`
	Category        string   `json:"category"`
	ExpectedFacets  []string `json:"expected_facets"`
	ExpectedDishIDs []string `json:"expected_dish_ids"`
}

// Chunk is the normalized retrieval document stored in Postgres/memory RAG.
type Chunk struct {
	ID            string    `json:"id"`
	DocKey        string    `json:"doc_key"`
	Category      string    `json:"category"`
	Title         string    `json:"title"`
	Content       string    `json:"content"`
	DietaryFacets []string  `json:"dietary_facets"`
	DishIDs       []string  `json:"dish_ids"`
	Embedding     []float32 `json:"embedding,omitempty"`
}

// Corpus holds the single-source-of-truth restaurant dataset and indexes.
type Corpus struct {
	CorpusVersion      int               `json:"corpus_version"`
	ValidDietaryFacets []string          `json:"valid_dietary_facets"`
	Dishes             []Dish            `json:"dishes"`
	Policies           []Policy          `json:"policies"`
	SimulatorPrompts   []SimulatorPrompt `json:"simulator_prompts"`

	DishesByID      map[string]Dish            `json:"-"`
	PoliciesByKey   map[string]Policy          `json:"-"`
	SimulatorByID   map[string]SimulatorPrompt `json:"-"`
	ValidFacetIndex map[string]struct{}        `json:"-"`
}

// embeddedCorpus is a build-time copy of frontend/public/data/menu-corpus.json so the
// Docker image / Render deploy (build context = backend/) never depends on a bind mount.
// The frontend file remains the single source of truth; TestEmbeddedCorpusMatchesFrontend
// and `make check-phase1` fail if the copies drift. Refresh with `make sync-corpus`.
//
//go:embed data/menu-corpus.json
var embeddedCorpus []byte

// Load parses menu-corpus.json. Precedence:
//  1. explicitPath (CORPUS_PATH). If set, failure is fatal: a typo must not silently fall back.
//  2. repo-relative frontend copy (local dev always sees the freshest data).
//  3. the copy embedded in the binary (container / Render).
func Load(explicitPath string) (*Corpus, error) {
	if p := strings.TrimSpace(explicitPath); p != "" {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, fmt.Errorf("corpus: CORPUS_PATH %q unreadable: %w", p, err)
		}
		return Parse(data)
	}
	for _, p := range []string{
		"../frontend/public/data/menu-corpus.json",
		"../../frontend/public/data/menu-corpus.json",
		"../../../frontend/public/data/menu-corpus.json",
		"frontend/public/data/menu-corpus.json",
	} {
		if data, err := os.ReadFile(p); err == nil {
			return Parse(data)
		}
	}
	return Parse(embeddedCorpus)
}

// Parse unmarshals and indexes a menu-corpus.json byte slice.
func Parse(data []byte) (*Corpus, error) {
	var c Corpus
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("corpus: decode json: %w", err)
	}
	if c.CorpusVersion < 1 {
		return nil, fmt.Errorf("corpus: corpus_version must be >= 1")
	}
	c.DishesByID = make(map[string]Dish, len(c.Dishes))
	c.PoliciesByKey = make(map[string]Policy, len(c.Policies))
	c.SimulatorByID = make(map[string]SimulatorPrompt, len(c.SimulatorPrompts))
	c.ValidFacetIndex = make(map[string]struct{}, len(c.ValidDietaryFacets))

	for _, f := range c.ValidDietaryFacets {
		c.ValidFacetIndex[f] = struct{}{}
	}
	for _, d := range c.Dishes {
		if d.DishID == "" {
			return nil, fmt.Errorf("corpus: dish missing dish_id")
		}
		if _, dup := c.DishesByID[d.DishID]; dup {
			return nil, fmt.Errorf("corpus: duplicate dish_id %q", d.DishID)
		}
		sort.Strings(d.DietaryFacets)
		sort.Strings(d.Allergens)
		c.DishesByID[d.DishID] = d
	}
	for _, p := range c.Policies {
		c.PoliciesByKey[p.DocKey] = p
	}
	for _, sp := range c.SimulatorPrompts {
		c.SimulatorByID[sp.PromptID] = sp
	}
	return &c, nil
}

// Chunks flattens dishes and policies into normalized retrieval chunks.
func (c *Corpus) Chunks() []Chunk {
	out := make([]Chunk, 0, len(c.Dishes)+len(c.Policies))
	for _, d := range c.Dishes {
		facets := append([]string(nil), d.DietaryFacets...)
		sort.Strings(facets)
		allergens := "none"
		if len(d.Allergens) > 0 {
			allergens = strings.Join(d.Allergens, ", ")
		}
		content := fmt.Sprintf(
			"%s ($%.2f, %s, spice level %d/5). %s Ingredients: %s. Allergens: %s. Dietary: %s. Nutrition: %d kcal, %dg protein, %dg carbs, %dg fat.",
			d.Name,
			d.PriceUSD,
			d.Category,
			d.SpiceLevel,
			d.Description,
			strings.Join(d.Ingredients, ", "),
			allergens,
			strings.Join(facets, ", "),
			d.Nutrition.Calories,
			d.Nutrition.ProteinG,
			d.Nutrition.CarbsG,
			d.Nutrition.FatG,
		)
		out = append(out, Chunk{
			ID:            "dish:" + d.DishID,
			DocKey:        d.DishID,
			Category:      "dish",
			Title:         d.Name,
			Content:       content,
			DietaryFacets: facets,
			DishIDs:       []string{d.DishID},
		})
	}
	for _, p := range c.Policies {
		out = append(out, Chunk{
			ID:       "policy:" + p.DocKey,
			DocKey:   p.DocKey,
			Category: "policy",
			Title:    p.Title,
			Content:  p.Content,
		})
	}
	return out
}

// HasFacet reports whether a dish contains the given dietary facet.
func (d Dish) HasFacet(facet string) bool {
	for _, f := range d.DietaryFacets {
		if f == facet {
			return true
		}
	}
	return false
}
