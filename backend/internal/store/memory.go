package store

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/prabhsharan1/masalamesh/backend/internal/model"
)

// MemoryStore is a concurrency-safe in-memory implementation of model.FAQStore
// and model.ReservationStore used for unit/race tests and DB-less dev mode.
type MemoryStore struct {
	mu            sync.RWMutex
	corpusVersion int64
	faqs          map[string]model.FAQEntry
	reservations  map[string]model.Reservation // keyed by idempotency_key
	waitlist      []model.WaitlistEntry
	sms           []model.SMSNotification
	failNextUp    bool
}

// NewMemoryStore initializes a MemoryStore pinned to initialVersion.
func NewMemoryStore(initialVersion int64) *MemoryStore {
	if initialVersion < 1 {
		initialVersion = 1
	}
	return &MemoryStore{
		corpusVersion: initialVersion,
		faqs:          make(map[string]model.FAQEntry),
		reservations:  make(map[string]model.Reservation),
	}
}

// SetFailNextUpsert forces the next UpsertPromotedFAQ call to fail (for replay tests).
func (m *MemoryStore) SetFailNextUpsert(fail bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.failNextUp = fail
}

func (m *MemoryStore) GetCorpusVersion(_ context.Context) (int64, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.corpusVersion, nil
}

func (m *MemoryStore) BumpCorpusVersion(_ context.Context) (int64, int64, int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	prev := m.corpusVersion
	next := prev + 1
	m.corpusVersion = next
	var invalidated int64
	for _, f := range m.faqs {
		if f.CorpusVersion == prev {
			invalidated++
		}
	}
	return prev, next, invalidated, nil
}

func (m *MemoryStore) ListPromotedByVersion(_ context.Context, version int64) ([]model.FAQEntry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]model.FAQEntry, 0, len(m.faqs))
	for _, f := range m.faqs {
		if f.CorpusVersion == version {
			out = append(out, f)
		}
	}
	return out, nil
}

func (m *MemoryStore) UpsertPromotedFAQ(_ context.Context, entry model.FAQEntry) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failNextUp {
		m.failNextUp = false
		return false, context.DeadlineExceeded
	}
	if existing, exists := m.faqs[entry.ClusterID]; exists {
		if existing.CorpusVersion >= entry.CorpusVersion {
			return false, nil
		}
	}
	entry.Promoted = true
	if entry.PromotedAt.IsZero() {
		entry.PromotedAt = time.Now().UTC()
	}
	m.faqs[entry.ClusterID] = entry
	return true, nil
}

func (m *MemoryStore) IncrementHitCount(_ context.Context, clusterID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if f, ok := m.faqs[clusterID]; ok {
		f.HitCount++
		m.faqs[clusterID] = f
	}
	return nil
}

func (m *MemoryStore) bookedSeatsLocked(bucket, excludeID string) int {
	total := 0
	for _, r := range m.reservations {
		if r.Status == "CONFIRMED" && SlotBucket(r.SlotTS) == bucket && r.ReservationID != excludeID {
			total += r.PartySize
		}
	}
	return total
}

func (m *MemoryStore) waitlistCountLocked(bucket string) int {
	total := 0
	for _, w := range m.waitlist {
		if SlotBucket(w.SlotTS) == bucket && (w.Status == "WAITING" || w.Status == "NOTIFIED") {
			total++
		}
	}
	return total
}

func (m *MemoryStore) appendSMSLocked(phone, code, kind, msg string) model.SMSNotification {
	n := model.SMSNotification{
		NotificationID:   uuid.NewString(),
		PhoneNumber:      phone,
		VerificationCode: code,
		Kind:             kind,
		Message:          msg,
		DeliveryMode:     "IN_APP_SIMULATED",
		CreatedAt:        time.Now().UTC(),
	}
	m.sms = append(m.sms, n)
	return n
}

func (m *MemoryStore) promoteWaitlistLocked(bucket string, maxCapacity int) ([]model.WaitlistEntry, []model.SMSNotification) {
	booked := m.bookedSeatsLocked(bucket, "")
	available := maxCapacity - booked
	if available <= 0 {
		return nil, nil
	}
	var promoted []model.WaitlistEntry
	var notifs []model.SMSNotification
	now := time.Now().UTC()

	for i := range m.waitlist {
		w := &m.waitlist[i]
		if w.Status != "WAITING" || SlotBucket(w.SlotTS) != bucket {
			continue
		}
		if w.PartySize <= available {
			w.Status = "NOTIFIED"
			w.NotifiedAt = &now
			w.Position = 0
			available -= w.PartySize
			promoted = append(promoted, *w)
			msg := fmt.Sprintf("MasalaMesh Waitlist Alert: A table for %d just opened on %s! Open SMS Alerts or tell our host \"claim waitlist %s %s\" to confirm.", w.PartySize, FormatSlotHuman(w.SlotTS), w.VerificationCode, w.PhoneNumber)
			notifs = append(notifs, m.appendSMSLocked(w.PhoneNumber, w.VerificationCode, "WAITLIST_AVAILABLE", msg))
		}
	}
	return promoted, notifs
}

func (m *MemoryStore) CreateOrReplayReservation(
	_ context.Context,
	key, guestName, phoneNumber string,
	partySize int,
	slotTS time.Time,
	dietaryNotes string,
	maxCapacity int,
) (model.Reservation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Always check idempotency replay BEFORE capacity check.
	if existing, ok := m.reservations[key]; ok {
		existing.Replayed = true
		return existing, nil
	}

	bucket := SlotBucket(slotTS)
	booked := m.bookedSeatsLocked(bucket, "")
	if booked+partySize > maxCapacity {
		avail := maxCapacity - booked
		if avail < 0 {
			avail = 0
		}
		return model.Reservation{}, &model.SlotFullError{
			Capacity:       maxCapacity,
			BookedSeats:    booked,
			AvailableSeats: avail,
		}
	}

	code := GenerateVerificationCode("MM")
	res := model.Reservation{
		ReservationID:    uuid.NewString(),
		IdempotencyKey:   key,
		VerificationCode: code,
		Replayed:         false,
		Status:           "CONFIRMED",
		GuestName:        guestName,
		PhoneNumber:      phoneNumber,
		PartySize:        partySize,
		SlotTS:           slotTS.UTC(),
		DietaryNotes:     dietaryNotes,
		CreatedAt:        time.Now().UTC(),
	}
	m.reservations[key] = res
	msg := fmt.Sprintf("MasalaMesh Confirmed! Table for %d (%s) on %s. Verification code: %s. Use this code + your phone to change or cancel.", partySize, guestName, FormatSlotHuman(slotTS), code)
	m.appendSMSLocked(phoneNumber, code, "RESERVATION_CONFIRMED", msg)
	return res, nil
}

func (m *MemoryStore) GetSlotAvailability(_ context.Context, slotTS time.Time, maxCapacity int) (model.SlotAvailability, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	bucket := SlotBucket(slotTS)
	booked := m.bookedSeatsLocked(bucket, "")
	avail := maxCapacity - booked
	if avail < 0 {
		avail = 0
	}
	return model.SlotAvailability{
		SlotTS:         slotTS.UTC(),
		Capacity:       maxCapacity,
		BookedSeats:    booked,
		AvailableSeats: avail,
		WaitlistCount:  m.waitlistCountLocked(bucket),
		IsFull:         avail == 0,
	}, nil
}

func (m *MemoryStore) findReservationKeyByCodeLocked(code string) (string, bool) {
	upper := strings.ToUpper(strings.TrimSpace(code))
	for k, r := range m.reservations {
		if strings.ToUpper(r.VerificationCode) == upper {
			return k, true
		}
	}
	return "", false
}

func (m *MemoryStore) CancelReservation(_ context.Context, verificationCode, phoneNumber string, maxCapacity int) (model.Reservation, []model.WaitlistEntry, []model.SMSNotification, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key, ok := m.findReservationKeyByCodeLocked(verificationCode)
	if !ok {
		return model.Reservation{}, nil, nil, model.ErrReservationNotFound
	}
	r := m.reservations[key]
	if !PhonesMatch(r.PhoneNumber, phoneNumber) {
		return model.Reservation{}, nil, nil, model.ErrPhoneMismatch
	}
	if r.Status == "CANCELLED" {
		return r, nil, nil, nil
	}
	r.Status = "CANCELLED"
	m.reservations[key] = r
	cancelMsg := fmt.Sprintf("MasalaMesh Cancelled: Reservation %s for %d on %s has been cancelled.", r.VerificationCode, r.PartySize, FormatSlotHuman(r.SlotTS))
	cancelNotif := m.appendSMSLocked(r.PhoneNumber, r.VerificationCode, "RESERVATION_CANCELLED", cancelMsg)

	promoted, wlNotifs := m.promoteWaitlistLocked(SlotBucket(r.SlotTS), maxCapacity)
	notifs := append([]model.SMSNotification{cancelNotif}, wlNotifs...)
	return r, promoted, notifs, nil
}

func (m *MemoryStore) ModifyReservation(
	_ context.Context,
	verificationCode, phoneNumber string,
	newSlotTS *time.Time,
	newPartySize *int,
	newDietaryNotes *string,
	maxCapacity int,
) (model.Reservation, []model.WaitlistEntry, []model.SMSNotification, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key, ok := m.findReservationKeyByCodeLocked(verificationCode)
	if !ok {
		return model.Reservation{}, nil, nil, model.ErrReservationNotFound
	}
	r := m.reservations[key]
	if !PhonesMatch(r.PhoneNumber, phoneNumber) {
		return model.Reservation{}, nil, nil, model.ErrPhoneMismatch
	}
	if r.Status != "CONFIRMED" {
		return model.Reservation{}, nil, nil, model.ErrReservationNotFound
	}

	oldBucket := SlotBucket(r.SlotTS)
	targetSlot := r.SlotTS
	if newSlotTS != nil {
		targetSlot = newSlotTS.UTC()
	}
	targetParty := r.PartySize
	if newPartySize != nil {
		targetParty = *newPartySize
	}
	targetBucket := SlotBucket(targetSlot)

	booked := m.bookedSeatsLocked(targetBucket, r.ReservationID)
	if booked+targetParty > maxCapacity {
		avail := maxCapacity - booked
		if avail < 0 {
			avail = 0
		}
		return model.Reservation{}, nil, nil, &model.SlotFullError{
			Capacity:       maxCapacity,
			BookedSeats:    booked,
			AvailableSeats: avail,
		}
	}

	r.SlotTS = targetSlot
	r.PartySize = targetParty
	if newDietaryNotes != nil {
		r.DietaryNotes = *newDietaryNotes
	}
	m.reservations[key] = r
	modMsg := fmt.Sprintf("MasalaMesh Updated: Reservation %s is now for %d on %s.", r.VerificationCode, r.PartySize, FormatSlotHuman(r.SlotTS))
	modNotif := m.appendSMSLocked(r.PhoneNumber, r.VerificationCode, "RESERVATION_MODIFIED", modMsg)

	var promoted []model.WaitlistEntry
	var wlNotifs []model.SMSNotification
	if oldBucket != targetBucket || targetParty < booked {
		promoted, wlNotifs = m.promoteWaitlistLocked(oldBucket, maxCapacity)
	} else {
		promoted, wlNotifs = m.promoteWaitlistLocked(oldBucket, maxCapacity)
	}
	notifs := append([]model.SMSNotification{modNotif}, wlNotifs...)
	return r, promoted, notifs, nil
}

func (m *MemoryStore) JoinWaitlist(_ context.Context, guestName, phoneNumber string, partySize int, slotTS time.Time, dietaryNotes string) (model.WaitlistEntry, model.SMSNotification, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	bucket := SlotBucket(slotTS)
	pos := 1
	for _, w := range m.waitlist {
		if SlotBucket(w.SlotTS) == bucket && (w.Status == "WAITING" || w.Status == "NOTIFIED") {
			pos++
		}
	}
	code := GenerateVerificationCode("WL")
	entry := model.WaitlistEntry{
		WaitlistID:       uuid.NewString(),
		VerificationCode: code,
		GuestName:        guestName,
		PhoneNumber:      phoneNumber,
		PartySize:        partySize,
		SlotTS:           slotTS.UTC(),
		DietaryNotes:     dietaryNotes,
		Status:           "WAITING",
		Position:         pos,
		CreatedAt:        time.Now().UTC(),
	}
	m.waitlist = append(m.waitlist, entry)
	msg := fmt.Sprintf("MasalaMesh Waitlist #%d: %s for %d on %s. Code: %s. We'll message this number as soon as a table opens!", pos, guestName, partySize, FormatSlotHuman(slotTS), code)
	notif := m.appendSMSLocked(phoneNumber, code, "WAITLIST_JOINED", msg)
	return entry, notif, nil
}

func (m *MemoryStore) ClaimWaitlist(_ context.Context, verificationCode, phoneNumber string, maxCapacity int) (model.Reservation, model.SMSNotification, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	upper := strings.ToUpper(strings.TrimSpace(verificationCode))
	idx := -1
	for i := range m.waitlist {
		if strings.ToUpper(m.waitlist[i].VerificationCode) == upper {
			idx = i
			break
		}
	}
	if idx == -1 {
		return model.Reservation{}, model.SMSNotification{}, model.ErrReservationNotFound
	}
	w := &m.waitlist[idx]
	if !PhonesMatch(w.PhoneNumber, phoneNumber) {
		return model.Reservation{}, model.SMSNotification{}, model.ErrPhoneMismatch
	}
	if w.Status != "NOTIFIED" {
		return model.Reservation{}, model.SMSNotification{}, model.ErrWaitlistNotReady
	}
	bucket := SlotBucket(w.SlotTS)
	booked := m.bookedSeatsLocked(bucket, "")
	if booked+w.PartySize > maxCapacity {
		avail := maxCapacity - booked
		if avail < 0 {
			avail = 0
		}
		return model.Reservation{}, model.SMSNotification{}, &model.SlotFullError{
			Capacity:       maxCapacity,
			BookedSeats:    booked,
			AvailableSeats: avail,
		}
	}
	w.Status = "CLAIMED"
	resCode := GenerateVerificationCode("MM")
	res := model.Reservation{
		ReservationID:    uuid.NewString(),
		IdempotencyKey:   "wl_claim_" + w.WaitlistID,
		VerificationCode: resCode,
		Replayed:         false,
		Status:           "CONFIRMED",
		GuestName:        w.GuestName,
		PhoneNumber:      w.PhoneNumber,
		PartySize:        w.PartySize,
		SlotTS:           w.SlotTS,
		DietaryNotes:     w.DietaryNotes,
		CreatedAt:        time.Now().UTC(),
	}
	m.reservations[res.IdempotencyKey] = res
	msg := fmt.Sprintf("MasalaMesh Waitlist Claimed! Table confirmed for %d (%s) on %s. New booking code: %s.", res.PartySize, res.GuestName, FormatSlotHuman(res.SlotTS), resCode)
	notif := m.appendSMSLocked(res.PhoneNumber, resCode, "WAITLIST_CLAIMED", msg)
	return res, notif, nil
}

func (m *MemoryStore) LookupByPhone(_ context.Context, phoneNumber, verificationCode string) ([]model.Reservation, []model.WaitlistEntry, []model.SMSNotification, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	codeUpper := strings.ToUpper(strings.TrimSpace(verificationCode))
	resOut := make([]model.Reservation, 0)
	for _, r := range m.reservations {
		if phoneNumber != "" && !PhonesMatch(r.PhoneNumber, phoneNumber) {
			continue
		}
		if codeUpper != "" && strings.ToUpper(r.VerificationCode) != codeUpper {
			continue
		}
		resOut = append(resOut, r)
	}
	sort.Slice(resOut, func(i, j int) bool { return resOut[i].CreatedAt.After(resOut[j].CreatedAt) })

	wlOut := make([]model.WaitlistEntry, 0)
	for _, w := range m.waitlist {
		if phoneNumber != "" && !PhonesMatch(w.PhoneNumber, phoneNumber) {
			continue
		}
		if codeUpper != "" && strings.ToUpper(w.VerificationCode) != codeUpper {
			continue
		}
		wlOut = append(wlOut, w)
	}
	sort.Slice(wlOut, func(i, j int) bool { return wlOut[i].CreatedAt.After(wlOut[j].CreatedAt) })

	smsOut := make([]model.SMSNotification, 0)
	for _, s := range m.sms {
		if phoneNumber != "" && !PhonesMatch(s.PhoneNumber, phoneNumber) {
			continue
		}
		smsOut = append(smsOut, s)
	}
	sort.Slice(smsOut, func(i, j int) bool { return smsOut[i].CreatedAt.After(smsOut[j].CreatedAt) })
	return resOut, wlOut, smsOut, nil
}

// FAQCount returns total promoted FAQs stored (for assertions in tests).
func (m *MemoryStore) FAQCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.faqs)
}

// ReservationCount returns total unique reservations stored (for idempotency tests).
func (m *MemoryStore) ReservationCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.reservations)
}
