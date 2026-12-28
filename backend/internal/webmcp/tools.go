package webmcp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/prabhsharan1/masalamesh/backend/internal/admission"
	"github.com/prabhsharan1/masalamesh/backend/internal/corpus"
	"github.com/prabhsharan1/masalamesh/backend/internal/model"
)

// SearchMenuRequest matches docs/SPEC.md §2.2.
type SearchMenuRequest struct {
	Query         string   `json:"query"`
	DietaryFacets []string `json:"dietary_facets"`
	MaxSpiceLevel *int     `json:"max_spice_level"`
	MaxPriceUSD   *float64 `json:"max_price_usd"`
}

type MenuMatch struct {
	DishID        string   `json:"dish_id"`
	Name          string   `json:"name"`
	Category      string   `json:"category"`
	PriceUSD      float64  `json:"price_usd"`
	SpiceLevel    int      `json:"spice_level"`
	Allergens     []string `json:"allergens"`
	DietaryFacets []string `json:"dietary_facets"`
}

type SearchMenuResponse struct {
	CorpusVersion int         `json:"corpus_version"`
	Matches       []MenuMatch `json:"matches"`
}

// SearchMenu performs deterministic structured filtering over the menu corpus.
func SearchMenu(c *corpus.Corpus, req SearchMenuRequest) SearchMenuResponse {
	q := strings.ToLower(strings.TrimSpace(req.Query))
	qTokens := strings.Fields(q)
	matches := make([]MenuMatch, 0)

	for _, d := range c.Dishes {
		if req.MaxSpiceLevel != nil && d.SpiceLevel > *req.MaxSpiceLevel {
			continue
		}
		if req.MaxPriceUSD != nil && d.PriceUSD > *req.MaxPriceUSD {
			continue
		}
		hasAll := true
		for _, reqFacet := range req.DietaryFacets {
			if !d.HasFacet(strings.TrimSpace(strings.ToLower(reqFacet))) {
				hasAll = false
				break
			}
		}
		if !hasAll {
			continue
		}
		if len(qTokens) > 0 {
			haystack := strings.ToLower(d.Name + " " + d.Category + " " + d.Description + " " + strings.Join(d.Ingredients, " "))
			matched := false
			for _, tok := range qTokens {
				if strings.Contains(haystack, tok) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		matches = append(matches, MenuMatch{
			DishID:        d.DishID,
			Name:          d.Name,
			Category:      d.Category,
			PriceUSD:      d.PriceUSD,
			SpiceLevel:    d.SpiceLevel,
			Allergens:     d.Allergens,
			DietaryFacets: d.DietaryFacets,
		})
	}
	return SearchMenuResponse{
		CorpusVersion: c.CorpusVersion,
		Matches:       matches,
	}
}

// CheckDietaryRequest matches docs/SPEC.md §2.3.
type CheckDietaryRequest struct {
	DishIDs        []string `json:"dish_ids"`
	AvoidAllergens []string `json:"avoid_allergens"`
	RequireFacets  []string `json:"require_facets"`
}

type DietaryResult struct {
	DishID           string   `json:"dish_id"`
	Safe             bool     `json:"safe"`
	MatchedAllergens []string `json:"matched_allergens"`
	MissingFacets    []string `json:"missing_facets"`
	Notes            string   `json:"notes"`
}

type CheckDietaryResponse struct {
	CorpusVersion int             `json:"corpus_version"`
	Results       []DietaryResult `json:"results"`
}

// CheckDietary executes exact allergen & facet verification for requested dishes.
func CheckDietary(c *corpus.Corpus, req CheckDietaryRequest) CheckDietaryResponse {
	results := make([]DietaryResult, 0, len(req.DishIDs))
	for _, rawID := range req.DishIDs {
		id := strings.TrimSpace(strings.ToLower(rawID))
		d, ok := c.DishesByID[id]
		if !ok {
			results = append(results, DietaryResult{
				DishID:           id,
				Safe:             false,
				MatchedAllergens: []string{},
				MissingFacets:    []string{},
				Notes:            "Unknown dish_id; cannot verify safety.",
			})
			continue
		}

		matched := make([]string, 0)
		for _, avoid := range req.AvoidAllergens {
			a := strings.TrimSpace(strings.ToLower(avoid))
			for _, dishAllergen := range d.Allergens {
				if dishAllergen == a || strings.TrimSuffix(a, "s") == dishAllergen || strings.TrimSuffix(dishAllergen, "s") == a {
					matched = append(matched, dishAllergen)
					break
				}
			}
		}

		missing := make([]string, 0)
		for _, f := range req.RequireFacets {
			norm := strings.TrimSpace(strings.ToLower(f))
			if !d.HasFacet(norm) {
				missing = append(missing, norm)
			}
		}

		safe := len(matched) == 0 && len(missing) == 0
		notes := "Verified safe against requested constraints."
		if safe && d.HasFacet("jain_available") {
			notes = "Verified safe. Request Jain prep (no onion, garlic, or root vegetables)."
		} else if !safe {
			parts := make([]string, 0, 2)
			if len(matched) > 0 {
				parts = append(parts, "Contains allergens: "+strings.Join(matched, ", "))
			}
			if len(missing) > 0 {
				parts = append(parts, "Missing dietary facets: "+strings.Join(missing, ", "))
			}
			notes = strings.Join(parts, ". ") + "."
		}

		results = append(results, DietaryResult{
			DishID:           d.DishID,
			Safe:             safe,
			MatchedAllergens: matched,
			MissingFacets:    missing,
			Notes:            notes,
		})
	}
	return CheckDietaryResponse{
		CorpusVersion: c.CorpusVersion,
		Results:       results,
	}
}

// NormalizePhone strips formatting characters and validates a 10-15 digit phone number.
func NormalizePhone(raw string) (string, error) {
	var digits strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	d := digits.String()
	if len(d) < 10 || len(d) > 15 {
		return "", fmt.Errorf("%w: phone_number must contain 10 to 15 digits (e.g. (201) 555-0192)", admission.ErrInvalidRequest)
	}
	if len(d) == 10 {
		return "+1" + d, nil
	}
	if len(d) == 11 && strings.HasPrefix(d, "1") {
		return "+" + d, nil
	}
	return "+" + d, nil
}

// CreateReservationRequest matches docs/SPEC.md §2.4 with phone verification.
type CreateReservationRequest struct {
	GuestName    string `json:"guest_name"`
	PhoneNumber  string `json:"phone_number"`
	PartySize    int    `json:"party_size"`
	SlotTS       string `json:"slot_ts"`
	DietaryNotes string `json:"dietary_notes"`
}

func validateOperatingHours(slot time.Time) error {
	mins := slot.Hour()*60 + slot.Minute()

	var (
		dayGroup   string
		hoursLabel string
		openMins   int
		closeMins  int
	)
	switch slot.Weekday() {
	case time.Sunday:
		dayGroup = "Sunday"
		hoursLabel = "12:00 PM – 9:30 PM"
		openMins = 12 * 60
		closeMins = 21*60 + 30
	case time.Friday, time.Saturday:
		dayGroup = "Fri–Sat"
		hoursLabel = "11:30 AM – 11:00 PM"
		openMins = 11*60 + 30
		closeMins = 23 * 60
	default:
		dayGroup = "Mon–Thu"
		hoursLabel = "11:30 AM – 10:00 PM"
		openMins = 11*60 + 30
		closeMins = 22 * 60
	}

	if mins < openMins || mins > closeMins {
		return fmt.Errorf("%w: %s is outside %s dining hours (%s)", admission.ErrInvalidRequest, slot.Format("3:04 PM"), dayGroup, hoursLabel)
	}
	return nil
}

func parseAndValidateSlot(rawTS string) (time.Time, error) {
	slot, err := time.Parse(time.RFC3339, strings.TrimSpace(rawTS))
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: slot_ts must be valid RFC3339 timestamp", admission.ErrInvalidRequest)
	}
	if slot.Before(time.Now().Add(-1 * time.Minute)) {
		return time.Time{}, fmt.Errorf("%w: reservation date and time cannot be in the past", admission.ErrInvalidRequest)
	}
	if err := validateOperatingHours(slot); err != nil {
		return time.Time{}, err
	}
	return slot, nil
}

// CreateReservation validates inputs and writes/replays atomically via ReservationStore.
func CreateReservation(ctx context.Context, store model.ReservationStore, idempotencyKey string, req CreateReservationRequest, maxCapacity int) (model.Reservation, error) {
	key := strings.TrimSpace(idempotencyKey)
	if key == "" || len(key) > 128 {
		return model.Reservation{}, fmt.Errorf("%w: Idempotency-Key header is required (1-128 chars)", admission.ErrInvalidRequest)
	}
	guest := strings.TrimSpace(req.GuestName)
	if guest == "" || len(guest) > 120 {
		return model.Reservation{}, fmt.Errorf("%w: guest_name is required (1-120 chars)", admission.ErrInvalidRequest)
	}
	phone, err := NormalizePhone(req.PhoneNumber)
	if err != nil {
		return model.Reservation{}, err
	}
	if req.PartySize < 1 || req.PartySize > 20 {
		return model.Reservation{}, fmt.Errorf("%w: party_size must be between 1 and 20", admission.ErrInvalidRequest)
	}
	slot, err := parseAndValidateSlot(req.SlotTS)
	if err != nil {
		return model.Reservation{}, err
	}
	notes := strings.TrimSpace(req.DietaryNotes)
	if len(notes) > 300 {
		notes = notes[:300]
	}
	if store == nil {
		return model.Reservation{}, errors.New("reservation store unavailable")
	}
	return store.CreateOrReplayReservation(ctx, key, guest, phone, req.PartySize, slot.UTC(), notes, maxCapacity)
}

func GetSlotAvailability(ctx context.Context, store model.ReservationStore, rawSlotTS string, maxCapacity int) (model.SlotAvailability, error) {
	slot, err := time.Parse(time.RFC3339, strings.TrimSpace(rawSlotTS))
	if err != nil {
		return model.SlotAvailability{}, fmt.Errorf("%w: slot_ts must be valid RFC3339 timestamp", admission.ErrInvalidRequest)
	}
	if store == nil {
		return model.SlotAvailability{}, errors.New("reservation store unavailable")
	}
	return store.GetSlotAvailability(ctx, slot.UTC(), maxCapacity)
}

type CancelReservationRequest struct {
	VerificationCode string `json:"verification_code"`
	PhoneNumber      string `json:"phone_number"`
}

func CancelReservation(ctx context.Context, store model.ReservationStore, req CancelReservationRequest, maxCapacity int) (model.Reservation, []model.WaitlistEntry, []model.SMSNotification, error) {
	code := strings.ToUpper(strings.TrimSpace(req.VerificationCode))
	if code == "" {
		return model.Reservation{}, nil, nil, fmt.Errorf("%w: verification_code is required (e.g. MM-4K8P)", admission.ErrInvalidRequest)
	}
	phone, err := NormalizePhone(req.PhoneNumber)
	if err != nil {
		return model.Reservation{}, nil, nil, err
	}
	if store == nil {
		return model.Reservation{}, nil, nil, errors.New("reservation store unavailable")
	}
	return store.CancelReservation(ctx, code, phone, maxCapacity)
}

type ModifyReservationRequest struct {
	VerificationCode string  `json:"verification_code"`
	PhoneNumber      string  `json:"phone_number"`
	NewSlotTS        *string `json:"new_slot_ts"`
	NewPartySize     *int    `json:"new_party_size"`
	NewDietaryNotes  *string `json:"new_dietary_notes"`
}

func ModifyReservation(ctx context.Context, store model.ReservationStore, req ModifyReservationRequest, maxCapacity int) (model.Reservation, []model.WaitlistEntry, []model.SMSNotification, error) {
	code := strings.ToUpper(strings.TrimSpace(req.VerificationCode))
	if code == "" {
		return model.Reservation{}, nil, nil, fmt.Errorf("%w: verification_code is required (e.g. MM-4K8P)", admission.ErrInvalidRequest)
	}
	phone, err := NormalizePhone(req.PhoneNumber)
	if err != nil {
		return model.Reservation{}, nil, nil, err
	}
	var parsedSlot *time.Time
	if req.NewSlotTS != nil && strings.TrimSpace(*req.NewSlotTS) != "" {
		s, err := parseAndValidateSlot(*req.NewSlotTS)
		if err != nil {
			return model.Reservation{}, nil, nil, err
		}
		u := s.UTC()
		parsedSlot = &u
	}
	if req.NewPartySize != nil && (*req.NewPartySize < 1 || *req.NewPartySize > 20) {
		return model.Reservation{}, nil, nil, fmt.Errorf("%w: new_party_size must be between 1 and 20", admission.ErrInvalidRequest)
	}
	var notesPtr *string
	if req.NewDietaryNotes != nil {
		n := strings.TrimSpace(*req.NewDietaryNotes)
		if len(n) > 300 {
			n = n[:300]
		}
		notesPtr = &n
	}
	if parsedSlot == nil && req.NewPartySize == nil && notesPtr == nil {
		return model.Reservation{}, nil, nil, fmt.Errorf("%w: provide new_slot_ts, new_party_size, or new_dietary_notes", admission.ErrInvalidRequest)
	}
	if store == nil {
		return model.Reservation{}, nil, nil, errors.New("reservation store unavailable")
	}
	return store.ModifyReservation(ctx, code, phone, parsedSlot, req.NewPartySize, notesPtr, maxCapacity)
}

type JoinWaitlistRequest struct {
	GuestName    string `json:"guest_name"`
	PhoneNumber  string `json:"phone_number"`
	PartySize    int    `json:"party_size"`
	SlotTS       string `json:"slot_ts"`
	DietaryNotes string `json:"dietary_notes"`
}

func JoinWaitlist(ctx context.Context, store model.ReservationStore, req JoinWaitlistRequest) (model.WaitlistEntry, model.SMSNotification, error) {
	guest := strings.TrimSpace(req.GuestName)
	if guest == "" || len(guest) > 120 {
		return model.WaitlistEntry{}, model.SMSNotification{}, fmt.Errorf("%w: guest_name is required (1-120 chars)", admission.ErrInvalidRequest)
	}
	phone, err := NormalizePhone(req.PhoneNumber)
	if err != nil {
		return model.WaitlistEntry{}, model.SMSNotification{}, err
	}
	if req.PartySize < 1 || req.PartySize > 20 {
		return model.WaitlistEntry{}, model.SMSNotification{}, fmt.Errorf("%w: party_size must be between 1 and 20", admission.ErrInvalidRequest)
	}
	slot, err := parseAndValidateSlot(req.SlotTS)
	if err != nil {
		return model.WaitlistEntry{}, model.SMSNotification{}, err
	}
	notes := strings.TrimSpace(req.DietaryNotes)
	if len(notes) > 300 {
		notes = notes[:300]
	}
	if store == nil {
		return model.WaitlistEntry{}, model.SMSNotification{}, errors.New("reservation store unavailable")
	}
	return store.JoinWaitlist(ctx, guest, phone, req.PartySize, slot.UTC(), notes)
}

type ClaimWaitlistRequest struct {
	VerificationCode string `json:"verification_code"`
	PhoneNumber      string `json:"phone_number"`
}

func ClaimWaitlist(ctx context.Context, store model.ReservationStore, req ClaimWaitlistRequest, maxCapacity int) (model.Reservation, model.SMSNotification, error) {
	code := strings.ToUpper(strings.TrimSpace(req.VerificationCode))
	if code == "" {
		return model.Reservation{}, model.SMSNotification{}, fmt.Errorf("%w: verification_code is required (e.g. WL-7Q2M)", admission.ErrInvalidRequest)
	}
	phone, err := NormalizePhone(req.PhoneNumber)
	if err != nil {
		return model.Reservation{}, model.SMSNotification{}, err
	}
	if store == nil {
		return model.Reservation{}, model.SMSNotification{}, errors.New("reservation store unavailable")
	}
	return store.ClaimWaitlist(ctx, code, phone, maxCapacity)
}

type LookupReservationsRequest struct {
	PhoneNumber      string `json:"phone_number"`
	VerificationCode string `json:"verification_code"`
}

func LookupReservations(ctx context.Context, store model.ReservationStore, req LookupReservationsRequest) ([]model.Reservation, []model.WaitlistEntry, []model.SMSNotification, error) {
	phone, err := NormalizePhone(req.PhoneNumber)
	if err != nil {
		return nil, nil, nil, err
	}
	if store == nil {
		return nil, nil, nil, errors.New("reservation store unavailable")
	}
	return store.LookupByPhone(ctx, phone, strings.ToUpper(strings.TrimSpace(req.VerificationCode)))
}
