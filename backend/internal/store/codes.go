package store

import (
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"math/big"
	"strings"
	"time"
)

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

// FormatSlotHuman returns a clean UTC/offset-preserving display time for SMS bodies.
func FormatSlotHuman(t time.Time) string {
	return fmt.Sprintf("%s at %s", t.Format("Mon Jan 2"), t.Format("3:04 PM"))
}
