package store

import (
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"math/big"
	"strings"
	"time"
	_ "time/tzdata"
)

var restaurantLocation = loadRestaurantLocation()

func loadRestaurantLocation() *time.Location {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		return time.FixedZone("EST", -5*3600)
	}
	return loc
}

const codeAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

// GenerateVerificationCode builds a human-friendly unique code (e.g. MM-4K8P or WL-7Q2M).
func GenerateVerificationCode(prefix string) string {
	var b strings.Builder
	b.WriteString(strings.ToUpper(strings.TrimSpace(prefix)))
	b.WriteByte('-')
	max := big.NewInt(int64(len(codeAlphabet)))
	for i := 0; i < 4; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			b.WriteByte(codeAlphabet[(time.Now().UnixNano()+int64(i)*7)%int64(len(codeAlphabet))])
			continue
		}
		b.WriteByte(codeAlphabet[n.Int64()])
	}
	return b.String()
}

// SlotBucket normalizes a seating timestamp to minute precision in UTC for capacity grouping.
func SlotBucket(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04Z")
}

// PhonesMatch compares two normalized phone numbers in constant time.
func PhonesMatch(a, b string) bool {
	na := strings.TrimSpace(a)
	nb := strings.TrimSpace(b)
	if len(na) == 0 || len(na) != len(nb) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(na), []byte(nb)) == 1
}

// FormatSlotHuman returns a clean restaurant-local (America/New_York) display time for SMS bodies.
func FormatSlotHuman(t time.Time) string {
	local := t.In(restaurantLocation)
	return fmt.Sprintf("%s at %s %s", local.Format("Mon Jan 2"), local.Format("3:04 PM"), local.Format("MST"))
}
