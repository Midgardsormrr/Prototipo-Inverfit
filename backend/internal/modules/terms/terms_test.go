package terms

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestReminderLimit(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	r := Request{}
	for i := 0; i <= 3; i++ {
		set := deliveryResult(r, "sent", now)
		r.Sent = true
		r.Reminders = set["reminders"].(int)
		if r.Reminders != i {
			t.Fatal("wrong count", i)
		}
		next := set["next"].(time.Time)
		if i == 3 && !next.IsZero() || i < 3 && next.Sub(now) != 72*time.Hour {
			t.Fatalf("wrong due date %v", next)
		}
		now = next
	}
	r.Manual = true
	if set := deliveryResult(r, "sent", now); set["reminders"] != 3 || !set["next"].(time.Time).IsZero() {
		t.Fatal("manual resend restarted automatic reminders")
	}
}

func TestSignature(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 100, 50))
	encode := func() string {
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
	}
	if validSignature(encode()) || validSignature("invalid") {
		t.Fatal("accepted blank or malformed signature")
	}
	for i := 0; i < 50; i++ {
		img.Set(i, i, color.Black)
	}
	if !validSignature(encode()) {
		t.Fatal("rejected ink")
	}
}

type fakeTransport func(*http.Request) (*http.Response, error)

func (f fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestNotification(t *testing.T) {
	svc := Service{key: "test", from: "gym@example.com", base: "https://gym.example.com"}
	row := Request{Version: "v2", Token: token(), Attempt: token(), Expires: time.Now().Add(7 * 24 * time.Hour)}
	svc.client = &http.Client{Transport: fakeTransport(func(req *http.Request) (*http.Response, error) {
		var body map[string]string
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body["to"] != "student@example.org" || !strings.Contains(body["text"], "/firmar-terminos#"+row.Token) || req.Header.Get("Idempotency-Key") != "terms-"+row.Attempt {
			t.Fatal("incorrect mail")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(""))}, nil
	})}
	if svc.send(context.Background(), row, "student@example.org") != "sent" {
		t.Fatal("send")
	}
	if svc.send(context.Background(), row, "demo@ejemplo.com") != "invalid_email" {
		t.Fatal("placeholder address")
	}
}
