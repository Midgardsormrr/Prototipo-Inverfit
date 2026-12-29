package terms

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func (s *Service) ready() bool {
	u, err := url.Parse(s.base)
	return err == nil && u.Hostname() != "" && (u.Scheme == "https" || u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1") && s.key != "" && s.from != ""
}
func (s *Service) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	s.signal()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-s.wake:
		}
		s.process(ctx)
	}
}
func (s *Service) process(ctx context.Context) {
	d, err := s.latest(ctx)
	if err != nil {
		return
	}
	// Publication stores the whole audience atomically. Recover unfinished queue creation after a restart.
	if len(d.Recipients) > 0 {
		for _, id := range d.Recipients {
			if _, err := s.ensure(ctx, d, id, true); err != nil {
				return
			}
		}
		if _, err = s.docs.UpdateByID(ctx, d.Number, bson.M{"$unset": bson.M{"recipients": 1}}); err != nil {
			return
		}
	}
	if !s.ready() {
		return
	}
	for ctx.Err() == nil {
		now := time.Now().UTC()
		var row Request
		// The lease and provider idempotency key also cover simultaneous API replicas.
		err = s.requests.FindOneAndUpdate(ctx, bson.M{"version": d.Version, "signed": nil, "next": bson.M{"$gt": time.Time{}, "$lte": now}},
			bson.M{"$set": bson.M{"next": now.Add(2 * time.Minute)}}, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&row)
		if err != nil {
			return
		}
		fresh, err := s.latest(ctx)
		if err != nil || fresh.Number != d.Number {
			return
		}
		st, err := s.students.GetByID(ctx, row.StudentID)
		if err != nil {
			continue
		}
		filter := bson.M{"_id": row.ID, "signed": nil, "attempt": row.Attempt, "token": row.Token}
		if onboardingSigned(st, d) {
			s.requests.UpdateOne(ctx, filter, bson.M{"$unset": bson.M{"next": 1}})
			continue
		}
		if !row.Expires.After(now) {
			row.Token = token()
			row.Expires = now.Add(7 * 24 * time.Hour)
			res, err := s.requests.UpdateOne(ctx, filter, bson.M{"$set": bson.M{"token": row.Token, "expires": row.Expires}})
			if err != nil || res.ModifiedCount != 1 {
				continue
			}
			filter["token"] = row.Token
		}
		state := s.send(ctx, row, st.Email)
		set := deliveryResult(row, state, time.Now().UTC())
		s.requests.UpdateOne(ctx, filter, bson.M{"$set": set})
		select {
		case <-ctx.Done():
			return
		case <-time.After(550 * time.Millisecond):
		}
	}
}

func deliveryResult(row Request, state string, now time.Time) bson.M {
	set := bson.M{"delivery": state, "next": time.Time{}}
	if state == "failed" {
		set["next"] = now.Add(time.Hour)
	}
	if state != "sent" {
		return set
	}
	if row.Sent && !row.Manual {
		row.Reminders++
	}
	set["sent"] = true
	set["manual"] = false
	set["reminders"] = row.Reminders
	set["attempt"] = token()
	if row.Reminders < 3 {
		set["next"] = now.Add(72 * time.Hour)
	}
	return set
}
func (s *Service) send(ctx context.Context, row Request, address string) string {
	recipient, err := mail.ParseAddress(strings.TrimSpace(address))
	if err != nil || strings.HasSuffix(strings.ToLower(recipient.Address), "@ejemplo.com") {
		return "invalid_email"
	}
	subject := "INVERFIT | Firma de términos y condiciones"
	if row.Sent {
		subject = "INVERFIT | Firma pendiente"
	}
	message := "Revisa y firma los términos de INVERFIT (" + row.Version + ") desde el enlace personal. Tus datos de ingreso se conservan y tu agenda sigue disponible.\n\n" + s.base + "/firmar-terminos#" + row.Token + "\n\nEl enlace es personal y vence el " + row.Expires.Format("02/01/2006 15:04 UTC") + ". Si necesitas otro, contacta al gimnasio."
	payload, _ := json.Marshal(map[string]string{"from": s.from, "to": recipient.Address, "subject": subject, "text": message})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(payload))
	if err != nil {
		return "failed"
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.key)
	req.Header.Set("Idempotency-Key", "terms-"+row.Attempt)
	res, err := s.client.Do(req)
	if err != nil {
		return "failed"
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return "failed"
	}
	return "sent"
}
