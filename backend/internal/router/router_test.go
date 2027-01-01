package router

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/crypto/bcrypt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"inverfit-backend/internal/config"
	"inverfit-backend/internal/database"
	"inverfit-backend/internal/handlers"
	"inverfit-backend/internal/modules/payments"
	"inverfit-backend/internal/modules/schedule"
	"inverfit-backend/internal/modules/students"
	"inverfit-backend/internal/modules/terms"
)

type mockPinger struct{}

func (m *mockPinger) Ping(ctx context.Context) error {
	return nil
}

func testConfig() *config.Config {
	return &config.Config{
		AppEnv:             "test",
		HTTPPort:           "8080",
		MongoDBURI:         "mongodb://localhost:27017",
		MongoDBDatabase:    "inverfit_test",
		CORSAllowedOrigins: []string{"http://localhost:5173"},
		LogLevel:           "info",
	}
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestRouterHealthLive(t *testing.T) {
	r := Setup(testConfig(), &mockPinger{}, nil, nil, nil, testLogger())

	req := httptest.NewRequest(http.MethodGet, "/health/live", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("código esperado 200, obtenido %d", w.Code)
	}

	var resp handlers.LiveResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("error al parsear JSON: %v", err)
	}
	if resp.Status != "ok" {
		t.Errorf("status esperado 'ok', obtenido '%s'", resp.Status)
	}
}

func TestRouterNotFound(t *testing.T) {
	r := Setup(testConfig(), &mockPinger{}, nil, nil, nil, testLogger())

	req := httptest.NewRequest(http.MethodGet, "/ruta/inexistente", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("código esperado 404, obtenido %d", w.Code)
	}

	var resp handlers.ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("error al parsear JSON: %v", err)
	}
	if resp.Error.Code != "NOT_FOUND" {
		t.Errorf("código de error esperado 'NOT_FOUND', obtenido '%s'", resp.Error.Code)
	}
}

func TestRouterMethodNotAllowed(t *testing.T) {
	r := Setup(testConfig(), &mockPinger{}, nil, nil, nil, testLogger())

	// /health/live solo acepta GET, enviamos POST
	req := httptest.NewRequest(http.MethodPost, "/health/live", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("código esperado 405, obtenido %d", w.Code)
	}

	var resp handlers.ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("error al parsear JSON: %v", err)
	}
	if resp.Error.Code != "METHOD_NOT_ALLOWED" {
		t.Errorf("código de error esperado 'METHOD_NOT_ALLOWED', obtenido '%s'", resp.Error.Code)
	}
}

func TestPrivateRoutesRequireSession(t *testing.T) {
	r := Setup(testConfig(), &mockPinger{}, students.NewHandler(students.NewService(students.NewRepository(nil))), schedule.NewHandler(nil), payments.NewHandler(nil), testLogger())
	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/v1/students"}, {"POST", "/api/v1/students"}, {"GET", "/api/v1/students/evaluations"}, {"PUT", "/api/v1/students/123"}, {"DELETE", "/api/v1/students/123"},
		{"POST", "/api/v1/students/onboarding/issue"}, {"GET", "/api/v1/schedule/sessions"}, {"POST", "/api/v1/schedule/sessions"}, {"GET", "/api/v1/payments"}, {"POST", "/api/v1/payments"}, {"GET", "/api/v1/payments/export"},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: expected 401, got %d", tc.method, tc.path, w.Code)
		}
	}
}

func TestConfiguredLoginProtectsRealRoutes(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("test-passphrase-only"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ADMIN_EMAIL", "pablo@example.test")
	t.Setenv("ADMIN_PASSWORD_BCRYPT", string(hash))
	r := Setup(testConfig(), &mockPinger{}, students.NewHandler(students.NewService(students.NewRepository(nil))), schedule.NewHandler(nil), payments.NewHandler(nil), testLogger())
	send := func(method, path, body, origin string, cookie *http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			req.AddCookie(cookie)
		}
		r.ServeHTTP(w, req)
		return w
	}
	w := send("GET", "/api/v1/students", "", "", nil)
	if w.Code != 401 {
		t.Fatalf("protected endpoint before login: %d", w.Code)
	}
	w = send("POST", "/api/v1/auth/login", `{"email":"pablo@example.test","password":"test-passphrase-only"}`, "http://localhost:5173", nil)
	if w.Code != 200 {
		t.Fatalf("login: %d %s", w.Code, w.Body.String())
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("session cookie missing")
	}
	cookie := cookies[0]
	w = send("GET", "/api/v1/students", "", "", cookie)
	if w.Code != 503 {
		t.Fatalf("expected database unavailable after authorization, got %d", w.Code)
	}
	w = send("POST", "/api/v1/students", "{}", "https://untrusted.vercel.app", cookie)
	if w.Code != 403 {
		t.Fatalf("untrusted origin: %d", w.Code)
	}
	w = send("POST", "/api/v1/auth/logout", "{}", "http://localhost:5173", cookie)
	if w.Code != 204 {
		t.Fatalf("logout: %d", w.Code)
	}
	w = send("GET", "/api/v1/students", "", "", cookie)
	if w.Code != 401 {
		t.Fatalf("session not revoked: %d", w.Code)
	}
}

func TestEveryRegisteredAdministrativeRouteRejectsAnonymous(t *testing.T) {
	r := Setup(testConfig(), &mockPinger{}, students.NewHandler(students.NewService(students.NewRepository(nil))), schedule.NewHandler(nil), payments.NewHandler(nil), testLogger())
	// Terms is mounted separately by main.go, after the same global middleware.
	r.GET("/api/v1/terms/state", func(c *gin.Context) { c.Status(204) })
	r.POST("/api/v1/terms/publish", func(c *gin.Context) { c.Status(204) })
	public := map[string]bool{
		"POST /api/v1/auth/login": true, "GET /api/v1/auth/session": true, "POST /api/v1/auth/logout": true,
		"POST /api/v1/students/onboarding/preview": true, "POST /api/v1/students/onboarding/complete": true,
	}
	param := regexp.MustCompile(`:[A-Za-z][A-Za-z0-9]*`)
	checked := 0
	for _, route := range r.Routes() {
		key := route.Method + " " + route.Path
		if !strings.HasPrefix(route.Path, "/api/v1/") || public[key] {
			continue
		}
		path := param.ReplaceAllString(route.Path, "test-id")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(route.Method, path, nil))
		checked++
		if w.Code != 401 {
			t.Errorf("%s: got %d, want 401", key, w.Code)
		}
	}
	if checked < 20 {
		t.Fatalf("only %d protected routes checked", checked)
	}
}

func TestLoginAndOneUseRegistrationWithMongo(t *testing.T) {
	uri := os.Getenv("MONGODB_URI")
	if uri == "" {
		t.Skip("MONGODB_URI no configurado")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Disconnect(context.Background())
	if err = client.Ping(ctx, nil); err != nil {
		t.Fatalf("MongoDB de prueba no disponible: %v", err)
	}
	db := client.Database("inverfit_auth_test_" + primitive.NewObjectID().Hex())
	defer db.Drop(context.Background())
	hashed, err := bcrypt.GenerateFromPassword([]byte("test-only-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ADMIN_EMAIL", "pablo@example.test")
	t.Setenv("ADMIN_PASSWORD_BCRYPT", string(hashed))
	t.Setenv("TERMS_ADMIN_KEY", "test-only-key")
	studentService := students.NewService(students.NewRepository(db))
	studentHandler := students.NewHandler(studentService)
	studentHandler.UseConsentVerifier(terms.New(db, studentService, "", "", "", ""))
	router := Setup(testConfig(), &mockPinger{}, studentHandler, nil, nil, testLogger())
	request := func(method, path, body, origin, authorization string, cookie *http.Cookie) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		q := httptest.NewRequest(method, path, strings.NewReader(body))
		q.Header.Set("Content-Type", "application/json")
		q.Header.Set("Origin", origin)
		if authorization != "" {
			q.Header.Set("Authorization", authorization)
		}
		if cookie != nil {
			q.AddCookie(cookie)
		}
		router.ServeHTTP(w, q)
		return w
	}
	origin := "http://localhost:5173"
	login := request("POST", "/api/v1/auth/login", `{"email":"pablo@example.test","password":"test-only-password"}`, origin, "", nil)
	if login.Code != 200 {
		t.Fatalf("login: %d", login.Code)
	}
	cookie := login.Result().Cookies()[0]
	issue := request("POST", "/api/v1/students/onboarding/issue", `{}`, origin, "Bearer test-only-key", cookie)
	if issue.Code != 201 {
		t.Fatalf("issue: %d %s", issue.Code, issue.Body.String())
	}
	var invitation struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(issue.Body.Bytes(), &invitation); err != nil || invitation.Token == "" {
		t.Fatal("missing token")
	}
	previewBody, _ := json.Marshal(map[string]string{"token": invitation.Token})
	preview := request("POST", "/api/v1/students/onboarding/preview", string(previewBody), "", "", nil)
	if preview.Code != 200 {
		t.Fatalf("preview: %d", preview.Code)
	}
	img := image.NewRGBA(image.Rect(0, 0, 12, 12))
	for x := 0; x < 12; x++ {
		img.Set(x, 5, color.Black)
		img.Set(x, 6, color.Black)
	}
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, img); err != nil {
		t.Fatal(err)
	}
	sig := "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes.Bytes())
	makePayload := func(consent map[string]any) []byte {
		b, err := json.Marshal(map[string]any{"token": invitation.Token, "student": map[string]any{"fullName": "Alumno prueba", "frequency": "2 veces/sem.", "onboarding": consent}})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	valid := func() map[string]any {
		return map[string]any{"consentAccepted": true, "truthDeclared": true, "termsVersion": "v1.0 (2026)", "digitalSignature": sig, "consentTimestamp": "1900-01-01"}
	}
	for _, tc := range []struct {
		field  string
		value  any
		status int
	}{
		{"consentAccepted", false, 400}, {"truthDeclared", false, 400},
		{"digitalSignature", "test-signature", 400}, {"termsVersion", "", 400},
		{"termsVersion", "v0", 409},
	} {
		input := valid()
		input[tc.field] = tc.value
		w := request("POST", "/api/v1/students/onboarding/complete", string(makePayload(input)), "", "", nil)
		if w.Code != tc.status {
			t.Fatalf("%s: expected %d got %d: %s", tc.field, tc.status, w.Code, w.Body.String())
		}
	}
	payload := makePayload(valid())
	results := make(chan int, 2)
	for i := 0; i < 2; i++ {
		go func() {
			results <- request("POST", "/api/v1/students/onboarding/complete", string(payload), "", "", nil).Code
		}()
	}
	a, b := <-results, <-results
	if !((a == 201 && b == 410) || (a == 410 && b == 201)) {
		t.Fatalf("expected one 201 and one 410, got %d and %d", a, b)
	}
	preview = request("POST", "/api/v1/students/onboarding/preview", string(previewBody), "", "", nil)
	if preview.Code != 410 {
		t.Fatalf("used link preview: %d", preview.Code)
	}
	list := request("GET", "/api/v1/students", "", "", "", cookie)
	if list.Code != 200 {
		t.Fatalf("authenticated list: %d", list.Code)
	}
	var rows []json.RawMessage
	if err := json.Unmarshal(list.Body.Bytes(), &rows); err != nil || len(rows) != 1 {
		t.Fatalf("expected exactly one student, got %d", len(rows))
	}
	var saved struct {
		Onboarding struct {
			ConsentTimestamp string `json:"consentTimestamp"`
			TruthDeclared    bool   `json:"truthDeclared"`
		} `json:"onboarding"`
	}
	if err := json.Unmarshal(rows[0], &saved); err != nil {
		t.Fatal(err)
	}
	stamp, err := time.Parse(time.RFC3339Nano, saved.Onboarding.ConsentTimestamp)
	if err != nil || time.Since(stamp) > time.Minute || !saved.Onboarding.TruthDeclared {
		t.Fatalf("invalid server consent metadata: %+v", saved.Onboarding)
	}
	if w := request("GET", "/api/v1/students", "", "", "", nil); w.Code != 401 {
		t.Fatalf("anonymous list: %d", w.Code)
	}
	// Una versión publicada después de abrir el formulario invalida la aceptación anterior.
	issue = request("POST", "/api/v1/students/onboarding/issue", `{}`, origin, "Bearer test-only-key", cookie)
	if issue.Code != 201 {
		t.Fatalf("second issue: %d", issue.Code)
	}
	if err := json.Unmarshal(issue.Body.Bytes(), &invitation); err != nil {
		t.Fatal(err)
	}
	_, err = db.Collection("terms_versions").InsertOne(ctx, terms.Document{
		Number: 2, Version: "v2", Title: "Términos", Content: "Nueva versión", Published: time.Now().UTC(),
	})
	if err != nil {
		t.Fatal(err)
	}
	w := request("POST", "/api/v1/students/onboarding/complete", string(makePayload(valid())), "", "", nil)
	if w.Code != 409 {
		t.Fatalf("old terms: %d %s", w.Code, w.Body.String())
	}
	updated := valid()
	updated["termsVersion"] = "v2"
	w = request("POST", "/api/v1/students/onboarding/complete", string(makePayload(updated)), "", "", nil)
	if w.Code != 201 {
		t.Fatalf("current terms: %d %s", w.Code, w.Body.String())
	}
}

func TestVoucherMongoAndAuthentication(t *testing.T) {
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
	if err := client.Ping(ctx, nil); err != nil {
		t.Fatal(err)
	}
	db := client.Database("inverfit_voucher_test_" + primitive.NewObjectID().Hex())
	defer db.Drop(ctx)
	hash, err := bcrypt.GenerateFromPassword([]byte("test-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ADMIN_EMAIL", "test@example.test")
	t.Setenv("ADMIN_PASSWORD_BCRYPT", string(hash))
	service := payments.NewService(payments.NewRepository(db), nil, nil)
	r := Setup(testConfig(), &mockPinger{}, nil, nil, payments.NewHandler(service), testLogger())
	call := func(method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		q := httptest.NewRequest(method, path, strings.NewReader(body))
		q.Header.Set("Origin", "http://localhost:5173")
		q.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			q.AddCookie(cookie)
		}
		r.ServeHTTP(w, q)
		return w
	}
	login := call("POST", "/api/v1/auth/login", `{"email":"test@example.test","password":"test-password"}`, nil)
	if login.Code != 200 {
		t.Fatalf("login: %d", login.Code)
	}
	cookie := login.Result().Cookies()[0]
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	voucher := "data:image/png;base64," + base64.StdEncoding.EncodeToString(out.Bytes())
	payload, _ := json.Marshal(map[string]any{"studentId": primitive.NewObjectID().Hex(), "amount": 45000, "voucherUrl": voucher, "voucherFileName": "comprobante.png"})
	created := call("POST", "/api/v1/payments", string(payload), cookie)
	if created.Code != 201 {
		t.Fatalf("create: %d %s", created.Code, created.Body.String())
	}
	var payment payments.PaymentResponse
	if err := json.Unmarshal(created.Body.Bytes(), &payment); err != nil {
		t.Fatal(err)
	}
	if payment.VoucherURL != voucher {
		t.Fatal("comprobante ausente en creación")
	}
	path := "/api/v1/payments/" + payment.ID
	for _, endpoint := range []string{path, "/api/v1/payments"} {
		w := call("GET", endpoint, "", nil)
		if w.Code != 401 || strings.Contains(w.Body.String(), voucher) {
			t.Fatalf("anonymous access %s: %d", endpoint, w.Code)
		}
	}
	fetched := call("GET", path, "", cookie)
	if fetched.Code != 200 {
		t.Fatalf("fetch: %d %s", fetched.Code, fetched.Body.String())
	}
	var restored payments.PaymentResponse
	if err := json.Unmarshal(fetched.Body.Bytes(), &restored); err != nil {
		t.Fatal(err)
	}
	if restored.VoucherURL != voucher || restored.VoucherFileName != "comprobante.png" {
		t.Fatal("comprobante no coincide tras recuperar de MongoDB")
	}
}

func TestCoachAccessWithMongo(t *testing.T) {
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
	db := client.Database("inverfit_roles_test_" + primitive.NewObjectID().Hex())
	defer db.Drop(ctx)
	hash, _ := bcrypt.GenerateFromPassword([]byte("administrator-password"), bcrypt.MinCost)
	t.Setenv("ADMIN_EMAIL", "pablo@example.test")
	t.Setenv("ADMIN_PASSWORD_BCRYPT", string(hash))
	studentHandler := students.NewHandler(students.NewService(students.NewRepository(db)))
	r := Setup(testConfig(), &database.MongoDB{Client: client, Database: db}, studentHandler, nil, payments.NewHandler(payments.NewService(payments.NewRepository(db), nil, nil)), testLogger())
	call := func(method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		q := httptest.NewRequest(method, path, strings.NewReader(body))
		q.Header.Set("Origin", "http://localhost:5173")
		q.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			q.AddCookie(cookie)
		}
		r.ServeHTTP(w, q)
		return w
	}
	admin := call("POST", "/api/v1/auth/login", `{"email":"pablo@example.test","password":"administrator-password"}`, nil)
	if admin.Code != 200 {
		t.Fatalf("admin login: %d", admin.Code)
	}
	cookie := admin.Result().Cookies()[0]
	student := call("POST", "/api/v1/students", `{"fullName":"Alumno test","frequency":"2 veces/sem.","email":"private@example.test","healthConditions":"private health"}`, cookie)
	if student.Code != 201 {
		t.Fatalf("student: %d %s", student.Code, student.Body.String())
	}
	coach := call("POST", "/api/v1/users", `{"name":"Coach","email":"coach@example.test","password":"coach-password-long","permissions":["agenda"],"enabled":true}`, cookie)
	if coach.Code != 201 {
		t.Fatalf("coach: %d %s", coach.Code, coach.Body.String())
	}
	login := call("POST", "/api/v1/auth/login", `{"email":"coach@example.test","password":"coach-password-long"}`, nil)
	if login.Code != 200 {
		t.Fatalf("coach login: %d %s", login.Code, login.Body.String())
	}
	coachCookie := login.Result().Cookies()[0]
	for _, path := range []string{"/api/v1/payments", "/api/v1/students", "/api/v1/users"} {
		if w := call("GET", path, "", coachCookie); w.Code != 403 {
			t.Fatalf("%s: %d", path, w.Code)
		}
	}
	overview := call("GET", "/api/v1/students/overview", "", coachCookie)
	if overview.Code != 200 || !strings.Contains(overview.Body.String(), "Alumno test") || strings.Contains(overview.Body.String(), "private") {
		t.Fatalf("overview: %d %s", overview.Code, overview.Body.String())
	}
}

func TestCoachPermissionMatrixWithMongo(t *testing.T) {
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
	db := client.Database("inverfit_permissions_test_" + primitive.NewObjectID().Hex())
	defer db.Drop(ctx)
	hash, _ := bcrypt.GenerateFromPassword([]byte("administrator-password"), bcrypt.MinCost)
	t.Setenv("ADMIN_EMAIL", "pablo@example.test")
	t.Setenv("ADMIN_PASSWORD_BCRYPT", string(hash))
	studentService := students.NewService(students.NewRepository(db))
	studentHandler := students.NewHandler(studentService)
	studentHandler.UseEvaluationCollection(db)
	r := Setup(testConfig(), &database.MongoDB{Client: client, Database: db}, studentHandler, nil, payments.NewHandler(payments.NewService(payments.NewRepository(db), nil, nil)), testLogger())
	terms.New(db, studentService, "test-key", "", "", "").Register(r)
	call := func(method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		q := httptest.NewRequest(method, path, strings.NewReader(body))
		q.Header.Set("Origin", "http://localhost:5173")
		q.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			q.AddCookie(cookie)
		}
		r.ServeHTTP(w, q)
		return w
	}
	adminLogin := call("POST", "/api/v1/auth/login", `{"email":"pablo@example.test","password":"administrator-password"}`, nil)
	if adminLogin.Code != 200 {
		t.Fatalf("admin login %d", adminLogin.Code)
	}
	admin := adminLogin.Result().Cookies()[0]
	created := call("POST", "/api/v1/students", `{"fullName":"Alumno","frequency":"2 veces/sem.","email":"private@example.test","healthConditions":"private health","onboarding":{"age":40,"consentAccepted":true,"digitalSignature":"private signature","termsVersion":"v1.0 (2026)"}}`, admin)
	if created.Code != 201 {
		t.Fatalf("student %d %s", created.Code, created.Body.String())
	}
	var student struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &student); err != nil {
		t.Fatal(err)
	}
	coach := call("POST", "/api/v1/users", `{"name":"Coach","email":"coach@example.test","password":"coach-password-long","permissions":["alumnos"],"enabled":true}`, admin)
	if coach.Code != 201 {
		t.Fatalf("coach %d %s", coach.Code, coach.Body.String())
	}
	login := call("POST", "/api/v1/auth/login", `{"email":"coach@example.test","password":"coach-password-long"}`, nil)
	if login.Code != 200 {
		t.Fatalf("coach login %d", login.Code)
	}
	session := login.Result().Cookies()[0]
	permission := func(section string) {
		body := `{"name":"Coach","email":"coach@example.test","permissions":["` + section + `"],"enabled":true}`
		w := call("PUT", "/api/v1/users/coach@example.test", body, admin)
		if w.Code != 200 {
			t.Fatalf("change %s: %d %s", section, w.Code, w.Body.String())
		}
	}
	expect := func(method, path, body string, status int) *httptest.ResponseRecorder {
		w := call(method, path, body, session)
		if w.Code != status {
			t.Fatalf("%s %s got %d, want %d: %s", method, path, w.Code, status, w.Body.String())
		}
		return w
	}
	studentsList := expect("GET", "/api/v1/students", "", 200)
	if strings.Contains(studentsList.Body.String(), "private signature") || strings.Contains(studentsList.Body.String(), "v1.0 (2026)") {
		t.Fatal("signature exposed without contract permission")
	}
	detail := expect("GET", "/api/v1/students/"+student.ID, "", 200)
	if strings.Contains(detail.Body.String(), "private signature") {
		t.Fatal("signature exposed in student detail")
	}
	forged := expect("POST", "/api/v1/students", `{"fullName":"Creado por coach","frequency":"2 veces/sem.","onboarding":{"consentAccepted":true,"truthDeclared":true,"digitalSignature":"forged-signature","termsVersion":"v1.0 (2026)"}}`, 201)
	var forgedStudent struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(forged.Body.Bytes(), &forgedStudent); err != nil {
		t.Fatal(err)
	}
	forgedAdmin := call("GET", "/api/v1/students/"+forgedStudent.ID, "", admin)
	if strings.Contains(forgedAdmin.Body.String(), "forged-signature") || strings.Contains(forgedAdmin.Body.String(), `"consentAccepted":true`) {
		t.Fatalf("coach was able to forge consent: %s", forgedAdmin.Body.String())
	}
	expect("GET", "/api/v1/students/evaluations", "", 403)
	expect("GET", "/api/v1/terms/state", "", 403)
	expect("GET", "/api/v1/payments", "", 403)
	permission("evaluaciones")
	expect("GET", "/api/v1/students", "", 403)
	expect("GET", "/api/v1/students/evaluations", "", 200)
	evaluationBody := `{"id":"eval-test","date":"2026-12-01","status":"Registrada","studentId":"` + student.ID + `","version":1}`
	expect("POST", "/api/v1/students/"+student.ID+"/evaluations", evaluationBody, 201)
	overview := expect("GET", "/api/v1/students/overview", "", 200)
	if !strings.Contains(overview.Body.String(), "private health") || strings.Contains(overview.Body.String(), "private signature") || strings.Contains(overview.Body.String(), "private@example.test") {
		t.Fatalf("evaluation overview: %s", overview.Body.String())
	}
	expect("GET", "/api/v1/terms/state", "", 403)
	permission("contratos")
	expect("GET", "/api/v1/students", "", 403)
	expect("GET", "/api/v1/students/evaluations", "", 403)
	expect("GET", "/api/v1/terms/state", "", 200)
	expect("POST", "/api/v1/terms/read-history", `{"studentId":"`+student.ID+`"}`, 200)
	expect("POST", "/api/v1/terms/publish", `{}`, 403)
	overview = expect("GET", "/api/v1/students/overview", "", 200)
	if !strings.Contains(overview.Body.String(), "private signature") || strings.Contains(overview.Body.String(), "private health") || strings.Contains(overview.Body.String(), `"age"`) {
		t.Fatalf("contracts overview: %s", overview.Body.String())
	}
	expect("GET", "/api/v1/payments", "", 403)
	permission("alumnos")
	expect("GET", "/api/v1/terms/state", "", 403)
	expect("POST", "/api/v1/terms/read-history", `{"studentId":"`+student.ID+`"}`, 403)
	adminDetail := call("GET", "/api/v1/students/"+student.ID, "", admin)
	if !strings.Contains(adminDetail.Body.String(), "private signature") {
		t.Fatal("redaction changed stored signature")
	}
}
