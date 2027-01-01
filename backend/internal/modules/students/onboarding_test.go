package students

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestOnboardingRequiresConfiguredAdminKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("TERMS_ADMIN_KEY", "secret-test-only")
	h := NewHandler(NewService(NewRepository(nil)))
	for _, auth := range []string{"", "Bearer wrong"} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/", nil)
		c.Request.Header.Set("Authorization", auth)
		h.IssueOnboardingLink(c)
		if w.Code != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", w.Code)
		}
	}
}
func TestOnboardingRejectsIncompleteConsent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := NewHandler(NewService(NewRepository(nil)))
	for _, payload := range []map[string]any{
		{"token": "abc", "student": map[string]any{"fullName": "Alumno"}},
		{"token": "abc", "student": map[string]any{"onboarding": map[string]any{"consentAccepted": true, "termsVersion": "v1"}}},
	} {
		b, _ := json.Marshal(payload)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(b))
		c.Request.Header.Set("Content-Type", "application/json")
		h.CompleteOnboarding(c)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", w.Code)
		}
	}
}

func TestOnboardingTokenSingleUseMongo(t *testing.T) {
	uri := getTestMongoURI()
	if uri == "" {
		t.Skip("MongoDB de pruebas no configurado")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		t.Skip("MongoDB no disponible")
	}
	defer client.Disconnect(context.Background())
	if err := client.Ping(ctx, nil); err != nil {
		t.Skip("MongoDB no disponible")
	}
	coll := client.Database("inverfit_test").Collection("onboarding_test_" + primitive.NewObjectID().Hex())
	defer coll.Drop(context.Background())
	hash := tokenHash("unique-test-token")
	_, err = coll.InsertOne(ctx, bson.M{"_id": primitive.NewObjectID(), "archivedAt": time.Now(), "onboardingTokenHash": hash})
	if err != nil {
		t.Fatal(err)
	}
	repo := &mongoRepository{collection: coll}
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			results <- repo.Create(context.WithValue(context.Background(), onboardingTokenKey{}, hash), &Student{FullName: "Prueba", Frequency: Frequency2x})
		}()
	}
	successes := 0
	for i := 0; i < 2; i++ {
		err := <-results
		if err == nil {
			successes++
		} else if !errors.Is(err, errOnboardingLink) {
			t.Fatal(err)
		}
	}
	if successes != 1 {
		t.Fatalf("expected one registration, got %d", successes)
	}
	if count, err := coll.CountDocuments(ctx, bson.M{"archivedAt": nil}); err != nil || count != 1 {
		t.Fatalf("expected one student, got %d (%v)", count, err)
	}
}
