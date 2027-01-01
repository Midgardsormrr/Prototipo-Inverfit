package auth

import (
	"bytes"
	"crypto/sha256"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

func TestHTTPAuthenticationLifecycle(t *testing.T) {
	gin.SetMode(gin.TestMode)
	hashed, err := bcrypt.GenerateFromPassword([]byte("test-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	manager := New("pablo@example.test", string(hashed), false, []string{"http://frontend.test"})
	engine := gin.New()
	engine.Use(manager.Guard())
	manager.Register(engine)
	engine.GET("/api/v1/students", func(c *gin.Context) { c.Status(204) })
	engine.POST("/api/v1/students", func(c *gin.Context) { c.Status(204) })
	engine.POST("/api/v1/students/onboarding/preview", func(c *gin.Context) { c.Status(204) })
	engine.GET("/api/v1/terms/state", func(c *gin.Context) { c.Status(204) })
	server := httptest.NewServer(engine)
	defer server.Close()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 5 * time.Second}
	call := func(method, path, body, origin string) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, server.URL+path, bytes.NewBufferString(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { res.Body.Close() })
		return res
	}
	status := func(res *http.Response, want int) {
		t.Helper()
		if res.StatusCode != want {
			t.Fatalf("%s %s: got %d, want %d", res.Request.Method, res.Request.URL.Path, res.StatusCode, want)
		}
	}
	status(call("GET", "/api/v1/students", "", ""), 401)
	status(call("GET", "/api/v1/terms/state", "", ""), 401)
	status(call("POST", "/api/v1/students/onboarding/preview", "{}", ""), 204)
	status(call("POST", "/api/v1/auth/login", `{"email":"pablo@example.test","password":"incorrect"}`, "http://frontend.test"), 401)
	body := `{"email":"pablo@example.test","password":"test-password"}`
	status(call("POST", "/api/v1/auth/login", body, "http://evil.test"), 403)
	login := call("POST", "/api/v1/auth/login", body, "http://frontend.test")
	status(login, 200)
	cookies := login.Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("unexpected cookie attributes")
	}
	status(call("GET", "/api/v1/auth/session", "", ""), 200)
	status(call("GET", "/api/v1/students", "", ""), 204)
	status(call("POST", "/api/v1/students", "{}", "http://evil.test"), 403)
	status(call("POST", "/api/v1/students", "{}", "http://frontend.test"), 204)
	status(call("POST", "/api/v1/auth/logout", "{}", "http://frontend.test"), 204)
	status(call("GET", "/api/v1/auth/session", "", ""), 401)
	status(call("GET", "/api/v1/students", "", ""), 401)
}
func TestExpiredSessionsAreRejected(t *testing.T) {
	gin.SetMode(gin.TestMode)
	m := New("admin", "", false, nil)
	token := "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	m.sessions[sha256.Sum256([]byte(token))] = session{expires: time.Now().Add(-time.Second)}
	r := gin.New()
	r.Use(m.Guard())
	m.Register(r)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/v1/auth/session", nil)
	req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
	r.ServeHTTP(w, req)
	if w.Code != 401 {
		t.Fatalf("expired session returned %d", w.Code)
	}
}
