package payments

import (
	"context"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"io"
	"net/http"
	"strings"
	"testing"
)

type fakeTransport func(*http.Request) (*http.Response, error)

func (f fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPaymentNotification(t *testing.T) {
	for _, tc := range []struct {
		email string
		code  int
		want  string
	}{
		{"student@example.com", 200, "sent"}, {"student@example.com", 500, "failed"}, {"", 0, "invalid_email"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			repo := newMockRepo()
			reader := newMockStudentReader()
			id := primitive.NewObjectID().Hex()
			reader.students[id] = &StudentInfo{ID: id, Email: tc.email}
			mailer := NewPaymentMailer("test", "gym@example.com")
			calls := 0
			mailer.client.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				body, _ := io.ReadAll(r.Body)
				if len(repo.payments) != 1 || !strings.Contains(string(body), tc.email) || !strings.Contains(string(body), "$75.000 CLP") || strings.Contains(string(body), "privado") {
					t.Fatal("unexpected notification")
				}
				return &http.Response{StatusCode: tc.code, Body: http.NoBody}, nil
			})
			amount := int64(75000)
			result, err := NewService(repo, reader, mailer).RegisterPayment(context.Background(), RegisterPaymentRequest{StudentID: id, Amount: &amount, Notes: "privado"})
			if err != nil || result.Notification != tc.want || result.Status != StatusPaid || calls > 1 || (tc.code == 0) != (calls == 0) {
				t.Fatalf("unexpected result %v %v calls=%d", result, err, calls)
			}
		})
	}
}
