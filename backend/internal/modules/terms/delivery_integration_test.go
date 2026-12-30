package terms

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"inverfit-backend/internal/modules/students"
)

// Only run against a temporary MongoDB. No requests reach the email provider.
func TestDeliveryQueue(t *testing.T) {
	uri := os.Getenv("INVERFIT_TEST_MONGODB_URI")
	if uri == "" {
		t.Skip("requires temporary MongoDB")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Disconnect(ctx)
	db := client.Database("test_terms_" + primitive.NewObjectID().Hex())
	defer db.Drop(ctx)
	reader := students.NewService(students.NewRepository(db))
	svc := New(db, reader, "test", "https://gym.example.org", "test", "team@example.org")
	count := 0
	svc.client.Transport = fakeTransport(func(r *http.Request) (*http.Response, error) {
		count++
		return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
	})
	doc := Document{Number: 2, Version: "V2", Published: time.Now().UTC()}
	for _, status := range []string{students.StatusActive, students.StatusInactive} {
		st, err := reader.Create(ctx, students.CreateStudentRequest{FullName: "Test", Email: "student@example.org", MembershipStatus: status, Frequency: students.Frequency2x})
		if err != nil {
			t.Fatal(err)
		}
		doc.Recipients = append(doc.Recipients, st.ID)
	}
	if _, err := svc.docs.InsertOne(ctx, doc); err != nil {
		t.Fatal(err)
	}
	svc.process(ctx)
	if count != 2 {
		t.Fatalf("expected 2 initial notices, got %d", count)
	}
	update := func(id string, set bson.M) {
		if _, err := svc.requests.UpdateByID(ctx, requestID(doc, id), bson.M{"$set": set}); err != nil {
			t.Fatal(err)
		}
	}
	update(doc.Recipients[0], bson.M{"signed": time.Now(), "next": time.Now().Add(-time.Minute)})
	target := doc.Recipients[1]
	read := func() Request {
		var row Request
		if err := svc.requests.FindOne(ctx, bson.M{"_id": requestID(doc, target)}).Decode(&row); err != nil {
			t.Fatal(err)
		}
		return row
	}
	original := read()
	for i := 1; i <= 3; i++ {
		due := bson.M{"next": time.Now().Add(-time.Minute)}
		if i == 3 {
			due["expires"] = time.Now().Add(-time.Hour)
		}
		update(target, due)
		svc.process(ctx)
		if got := read(); got.Reminders != i || count != 2+i {
			t.Fatalf("reminder %d, total messages %d", got.Reminders, count)
		}
	}
	svc.process(ctx)
	final := read()
	if final.Token == original.Token || !final.Next.IsZero() || count != 5 {
		t.Fatal("token not renewed or extra reminder scheduled")
	}
}
