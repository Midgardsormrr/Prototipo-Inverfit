package auth

import (
	"bytes"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"net/http/httptest"
	"testing"
)

func TestSessionAndCSRF(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h, _ := bcrypt.GenerateFromPassword([]byte("test passphrase"), bcrypt.MinCost)
	m := New("pablo@example.test", string(h), true, []string{"https://example.test"})
	r := gin.New()
	r.Use(m.Guard())
	m.Register(r)
	r.GET("/api/v1/students", func(c *gin.Context) { c.Status(204) })
	r.POST("/api/v1/students", func(c *gin.Context) { c.Status(204) })
	call := func(method, path, body, origin string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		q := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		q.Header.Set("Content-Type", "application/json")
		q.Header.Set("Origin", origin)
		r.ServeHTTP(w, q)
		return w
	}
	if w := call("GET", "/api/v1/students", "", ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	w := call("POST", "/api/v1/auth/login", `{"email":"pablo@example.test","password":"test passphrase"}`, "https://example.test")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	cookie := w.Result().Cookies()[0]
	if !cookie.HttpOnly || !cookie.Secure {
		t.Fatal("cookie insecure")
	}
	w = httptest.NewRecorder()
	q := httptest.NewRequest("POST", "/api/v1/students", nil)
	q.AddCookie(cookie)
	q.Header.Set("Origin", "https://evil.test")
	r.ServeHTTP(w, q)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	w = httptest.NewRecorder()
	q = httptest.NewRequest("POST", "/api/v1/auth/logout", nil)
	q.AddCookie(cookie)
	q.Header.Set("Origin", "https://example.test")
	r.ServeHTTP(w, q)
	if w.Code != 204 {
		t.Fatal(w.Code)
	}
	w = httptest.NewRecorder()
	q = httptest.NewRequest("GET", "/api/v1/students", nil)
	q.AddCookie(cookie)
	r.ServeHTTP(w, q)
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
}
