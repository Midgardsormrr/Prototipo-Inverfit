package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/crypto/bcrypt"
)

type memoryUsers map[string]*User

func (s memoryUsers) GetByID(_ context.Context, id string) (*User, error) {
	if u := s[id]; u != nil {
		copy := *u
		return &copy, nil
	}
	return nil, nil
}

func TestMongoUsersPersistence(t *testing.T) {
	uri := os.Getenv("MONGODB_URI")
	if uri == "" {
		t.Skip("MONGODB_URI no configurado")
	}
	ctx := context.Background()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Disconnect(ctx)
	if err = client.Ping(ctx, nil); err != nil {
		t.Fatal(err)
	}
	db := client.Database("inverfit_users_test_" + primitive.NewObjectID().Hex())
	defer db.Drop(ctx)
	store := NewMongoUsers(db)
	u := &User{ID: "coach@example.test", Email: "coach@example.test", Name: "Coach", Role: "Coach", PasswordHash: "test-hash", Enabled: true, Permissions: []string{"agenda"}}
	if err = store.Create(ctx, u); err != nil {
		t.Fatal(err)
	}
	if err = store.Create(ctx, u); !mongo.IsDuplicateKeyError(err) {
		t.Fatalf("duplicate: %v", err)
	}
	got, err := store.GetByEmail(ctx, u.Email)
	if err != nil || got == nil || !hasPermission(got.Permissions, "agenda") {
		t.Fatalf("get: %+v %v", got, err)
	}
	got.Permissions = []string{"alumnos"}
	got.Enabled = false
	if err = store.Update(ctx, got); err != nil {
		t.Fatal(err)
	}
	got, err = store.GetByID(ctx, u.ID)
	if err != nil || got == nil || got.Enabled || !hasPermission(got.Permissions, "alumnos") {
		t.Fatalf("update: %+v %v", got, err)
	}
	rows, err := store.List(ctx)
	if err != nil || len(rows) != 1 {
		t.Fatalf("list: %d %v", len(rows), err)
	}
}
func (s memoryUsers) GetByEmail(ctx context.Context, email string) (*User, error) {
	return s.GetByID(ctx, email)
}
func (s memoryUsers) List(context.Context) ([]User, error) {
	result := []User{}
	for _, u := range s {
		result = append(result, *u)
	}
	return result, nil
}
func (s memoryUsers) Create(_ context.Context, u *User) error {
	copy := *u
	s[u.ID] = &copy
	return nil
}
func (s memoryUsers) Update(_ context.Context, u *User) error {
	copy := *u
	s[u.ID] = &copy
	return nil
}

func TestCoachPermissionsAndRevocation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	hash, _ := bcrypt.GenerateFromPassword([]byte("administrator-password"), bcrypt.MinCost)
	m := New("pablo@example.test", string(hash), false, []string{"http://frontend.test"})
	users := memoryUsers{}
	m.UseUsers(users)
	r := gin.New()
	r.Use(m.Guard())
	m.Register(r)
	for _, path := range []string{"/api/v1/payments", "/api/v1/students", "/api/v1/schedule/sessions", "/api/v1/students/evaluations"} {
		r.GET(path, func(c *gin.Context) { c.Status(204) })
	}
	call := func(method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		q := httptest.NewRequest(method, path, strings.NewReader(body))
		q.Header.Set("Origin", "http://frontend.test")
		q.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			q.AddCookie(cookie)
		}
		r.ServeHTTP(w, q)
		return w
	}
	admin := call("POST", "/api/v1/auth/login", `{"email":"pablo@example.test","password":"administrator-password"}`, nil)
	if admin.Code != 200 {
		t.Fatal(admin.Code)
	}
	adminCookie := admin.Result().Cookies()[0]
	body := `{"name":"Coach","email":"coach@example.test","password":"coach-password-long","permissions":["agenda"],"enabled":true}`
	created := call("POST", "/api/v1/users", body, adminCookie)
	if created.Code != 201 {
		t.Fatalf("create %d %s", created.Code, created.Body.String())
	}
	if strings.Contains(created.Body.String(), "passwordHash") {
		t.Fatal("hash exposed")
	}
	coach := call("POST", "/api/v1/auth/login", `{"email":"coach@example.test","password":"coach-password-long"}`, nil)
	if coach.Code != 200 {
		t.Fatalf("coach login %d %s", coach.Code, coach.Body.String())
	}
	cookie := coach.Result().Cookies()[0]
	for path, want := range map[string]int{"/api/v1/schedule/sessions": 204, "/api/v1/students": 403, "/api/v1/payments": 403, "/api/v1/students/evaluations": 403, "/api/v1/users": 403} {
		if w := call("GET", path, "", cookie); w.Code != want {
			t.Fatalf("%s got %d", path, w.Code)
		}
	}
	updated := `{"name":"Coach","email":"coach@example.test","permissions":["alumnos"],"enabled":true}`
	if w := call("PUT", "/api/v1/users/coach@example.test", updated, adminCookie); w.Code != 200 {
		t.Fatalf("update %d %s", w.Code, w.Body.String())
	}
	if w := call("GET", "/api/v1/schedule/sessions", "", cookie); w.Code != 403 {
		t.Fatalf("stale permission: %d", w.Code)
	}
	if w := call("GET", "/api/v1/students", "", cookie); w.Code != 204 {
		t.Fatalf("new permission: %d", w.Code)
	}
	var sessionUser User
	if w := call("GET", "/api/v1/auth/session", "", cookie); json.Unmarshal(w.Body.Bytes(), &sessionUser) != nil || !hasPermission(sessionUser.Permissions, "alumnos") {
		t.Fatal("session did not reflect permissions")
	}
	disabled := `{"name":"Coach","email":"coach@example.test","permissions":[],"enabled":false}`
	if w := call("PUT", "/api/v1/users/coach@example.test", disabled, adminCookie); w.Code != 200 {
		t.Fatalf("disable %d", w.Code)
	}
	if w := call("GET", "/api/v1/students", "", cookie); w.Code != 401 {
		t.Fatalf("disabled session: %d", w.Code)
	}
	if w := call("POST", "/api/v1/auth/login", `{"email":"coach@example.test","password":"coach-password-long"}`, nil); w.Code != 401 {
		t.Fatalf("disabled login: %d", w.Code)
	}
}
