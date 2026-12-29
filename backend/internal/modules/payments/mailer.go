package payments

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/mail"
	"strings"
	"time"
)

type PaymentMailer struct {
	key, from string
	client    *http.Client
}

func NewPaymentMailer(key, from string) *PaymentMailer {
	return &PaymentMailer{strings.TrimSpace(key), strings.TrimSpace(from), &http.Client{Timeout: 5 * time.Second}}
}

// Only registration triggers this message. Never forward vouchers or staff notes.
func (m *PaymentMailer) notify(ctx context.Context, email string, payment *Payment) string {
	if m == nil || m.key == "" || m.from == "" {
		return "unconfigured"
	}
	recipient, err := mail.ParseAddress(strings.TrimSpace(email))
	if err != nil {
		return "invalid_email"
	}
	message := "Hemos recibido tu pago"
	if payment.Amount != nil {
		digits := fmt.Sprint(*payment.Amount)
		for i := len(digits) - 3; i > 0; i -= 3 {
			digits = digits[:i] + "." + digits[i:]
		}
		message += " de $" + digits + " CLP"
	}
	if payment.PaymentDate != nil {
		message += " con fecha " + *payment.PaymentDate
	}
	payload, _ := json.Marshal(map[string]string{"from": m.from, "to": recipient.Address, "subject": "INVERFIT | Pago recibido", "text": message + ".\n\nGracias,\nEquipo INVERFIT"})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(payload))
	if err != nil {
		return "failed"
	}
	req.Header.Set("Authorization", "Bearer "+m.key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "payment-"+payment.ID.Hex())
	resp, err := m.client.Do(req)
	if err != nil {
		return "failed"
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return "failed"
	}
	return "sent"
}
