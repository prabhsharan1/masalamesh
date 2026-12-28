package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/prabhsharan1/masalamesh/backend/internal/model"
)

// maybeSendTwilioSMS sends a best-effort live SMS when all 3 Twilio env vars are configured.
// Failures are logged only and never fail the reservation/waitlist API transaction.
func (s *Server) maybeSendTwilioSMS(n model.SMSNotification) {
	if s.cfg.TwilioAccountSID == "" || s.cfg.TwilioAuthToken == "" || s.cfg.TwilioFromNumber == "" {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		endpoint := fmt.Sprintf("https://api.twilio.com/2010-04-01/Accounts/%s/Messages.json", s.cfg.TwilioAccountSID)
		form := url.Values{}
		form.Set("To", n.PhoneNumber)
		form.Set("From", s.cfg.TwilioFromNumber)
		form.Set("Body", n.Message)

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
		if err != nil {
			s.logger.Warn("twilio request build failed", "err", err)
			return
		}
		req.SetBasicAuth(s.cfg.TwilioAccountSID, s.cfg.TwilioAuthToken)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			s.logger.Warn("twilio sms dispatch failed", "err", err)
			return
		}
		_ = resp.Body.Close()
		if resp.StatusCode >= 300 {
			s.logger.Warn("twilio sms non-2xx", "status", resp.StatusCode)
		}
	}()
}

func (s *Server) notifyWaitlistPromotions(promoted []model.WaitlistEntry, notifs []model.SMSNotification) {
	for _, n := range notifs {
		s.maybeSendTwilioSMS(n)
	}
	for _, w := range promoted {
		s.sse.Broadcast(model.TelemetryEvent{
			TS:         time.Now().UTC().Format(time.RFC3339),
			ReplicaID:  s.cfg.ReplicaID,
			Type:       "WAITLIST_NOTIFIED",
			QueryLabel: fmt.Sprintf("Notified %s (%d seats)", w.VerificationCode, w.PartySize),
			Promoted:   true,
			Simulated:  false,
		})
	}
}
