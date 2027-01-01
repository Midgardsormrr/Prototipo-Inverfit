package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

const cookieName = "inverfit_session"

type session struct {
	expires time.Time
	userID  string
}
type Manager struct {
	mu                  sync.Mutex
	sessions            map[[32]byte]session
	attempts            []time.Time
	email, passwordHash string
	secure              bool
	origins             map[string]bool
	users               UserStore
}

func (m *Manager) UseUsers(store UserStore) { m.users = store }

func New(email, hash string, secure bool, origins []string) *Manager {
	m := &Manager{sessions: make(map[[32]byte]session), email: strings.ToLower(strings.TrimSpace(email)), passwordHash: hash, secure: secure, origins: make(map[string]bool)}
	for _, origin := range origins {
		if origin != "*" {
			m.origins[strings.TrimRight(origin, "/")] = true
		}
	}
	return m
}
func fail(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": gin.H{"code": code, "message": message}})
}
func (m *Manager) originAllowed(c *gin.Context) bool {
	origin := strings.TrimRight(c.GetHeader("Origin"), "/")
	return origin != "" && m.origins[origin]
}
func (m *Manager) cookie(c *gin.Context, value string, maxAge int) {
	http.SetCookie(c.Writer, &http.Cookie{Name: cookieName, Value: value, Path: "/", MaxAge: maxAge, HttpOnly: true, Secure: m.secure, SameSite: http.SameSiteStrictMode})
}
func (m *Manager) active(c *gin.Context) bool {
	_, err := m.principal(c)
	return err == nil
}
func (m *Manager) principal(c *gin.Context) (*User, error) {
	raw, err := c.Cookie(cookieName)
	if err != nil || len(raw) != 43 {
		return nil, errNoSession
	}
	digest := sha256.Sum256([]byte(raw))
	m.mu.Lock()
	s, ok := m.sessions[digest]
	if !ok {
		m.mu.Unlock()
		return nil, errNoSession
	}
	if time.Now().After(s.expires) {
		delete(m.sessions, digest)
		m.mu.Unlock()
		return nil, errNoSession
	}
	m.mu.Unlock()
	if s.userID == "" || s.userID == "admin" {
		return &User{ID: "admin", Name: "Pablo", Email: m.email, Role: "Administrador"}, nil
	}
	if m.users == nil {
		return nil, errNoSession
	}
	user, err := m.users.GetByID(c.Request.Context(), s.userID)
	if err != nil {
		return nil, err
	}
	if user == nil || !user.Enabled {
		return nil, errNoSession
	}
	return user, nil
}
func (m *Manager) Register(r *gin.Engine) {
	r.POST("/api/v1/auth/login", m.login)
	r.GET("/api/v1/auth/session", m.me)
	r.POST("/api/v1/auth/logout", m.logout)
	r.GET("/api/v1/users", m.listUsers)
	r.POST("/api/v1/users", m.createUser)
	r.PUT("/api/v1/users/:id", m.updateUser)
}
func (m *Manager) login(c *gin.Context) {
	if !m.originAllowed(c) {
		fail(c, 403, "ORIGIN", "Origen no autorizado")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if c.ShouldBindJSON(&input) != nil || len(input.Password) > 72 {
		fail(c, 400, "INVALID_REQUEST", "Datos inválidos")
		return
	}
	now := time.Now()
	m.mu.Lock()
	valid := m.attempts[:0]
	for _, t := range m.attempts {
		if now.Sub(t) < time.Minute {
			valid = append(valid, t)
		}
	}
	m.attempts = valid
	if len(valid) >= 10 {
		m.mu.Unlock()
		fail(c, 429, "RATE_LIMIT", "Intenta nuevamente más tarde")
		return
	}
	m.attempts = append(m.attempts, now)
	m.mu.Unlock()
	if m.email == "" || m.passwordHash == "" {
		fail(c, 503, "AUTH_UNAVAILABLE", "El acceso no está configurado")
		return
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	user := &User{ID: "admin", Name: "Pablo", Email: m.email, Role: "Administrador"}
	hash := m.passwordHash
	if email != m.email {
		if m.users == nil {
			fail(c, 401, "INVALID_CREDENTIALS", "Correo o contraseña incorrectos")
			return
		}
		var err error
		user, err = m.users.GetByEmail(c.Request.Context(), email)
		if err != nil {
			fail(c, 503, "AUTH_UNAVAILABLE", "No se pudo verificar el acceso")
			return
		}
		if user == nil || !user.Enabled {
			fail(c, 401, "INVALID_CREDENTIALS", "Correo o contraseña incorrectos")
			return
		}
		hash = user.PasswordHash
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(input.Password)) != nil {
		fail(c, 401, "INVALID_CREDENTIALS", "Correo o contraseña incorrectos")
		return
	}
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		fail(c, 503, "AUTH_UNAVAILABLE", "No se pudo iniciar sesión")
		return
	}
	raw := base64.RawURLEncoding.EncodeToString(b[:])
	digest := sha256.Sum256([]byte(raw))
	m.mu.Lock()
	for k, s := range m.sessions {
		if now.After(s.expires) {
			delete(m.sessions, k)
		}
	}
	m.sessions[digest] = session{expires: now.Add(8 * time.Hour), userID: user.ID}
	m.mu.Unlock()
	m.cookie(c, raw, 8*3600)
	c.Header("Cache-Control", "no-store")
	c.JSON(200, user.public())
}
func (m *Manager) user() gin.H {
	return gin.H{"id": "admin", "name": "Pablo", "email": m.email, "role": "Administrador", "avatarLetter": "P"}
}
func (m *Manager) me(c *gin.Context) {
	user, err := m.principal(c)
	if err != nil {
		if err != errNoSession {
			fail(c, 503, "AUTH_UNAVAILABLE", "No se pudo verificar el acceso")
			return
		}
		fail(c, 401, "UNAUTHENTICATED", "Inicia sesión")
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, user.public())
}
func (m *Manager) logout(c *gin.Context) {
	if !m.originAllowed(c) {
		fail(c, 403, "ORIGIN", "Origen no autorizado")
		return
	}
	if raw, err := c.Cookie(cookieName); err == nil {
		digest := sha256.Sum256([]byte(raw))
		m.mu.Lock()
		delete(m.sessions, digest)
		m.mu.Unlock()
	}
	m.cookie(c, "", -1)
	c.Status(204)
}
func (m *Manager) Guard() gin.HandlerFunc {
	return func(c *gin.Context) {
		p := c.Request.URL.Path
		method := c.Request.Method
		public := (method == "GET" && (p == "/health/live" || p == "/health/ready" || p == "/api/v1/terms/current")) || (method == "POST" && (p == "/api/v1/auth/login" || p == "/api/v1/students/onboarding/preview" || p == "/api/v1/students/onboarding/complete" || p == "/api/v1/terms/preview" || p == "/api/v1/terms/sign")) || p == "/api/v1/auth/session" || p == "/api/v1/auth/logout"
		if public {
			c.Next()
			return
		}
		if !strings.HasPrefix(p, "/api/v1/") {
			c.Next()
			return
		}
		user, err := m.principal(c)
		if err != nil {
			if err != errNoSession {
				fail(c, 503, "AUTH_UNAVAILABLE", "No se pudo verificar el acceso")
				return
			}
			fail(c, 401, "UNAUTHENTICATED", "Inicia sesión")
			return
		}
		if method != "GET" && method != "HEAD" && !m.originAllowed(c) {
			fail(c, 403, "ORIGIN", "Origen no autorizado")
			return
		}
		if user.Role != "Administrador" && !coachAllowed(user.Permissions, method, p) {
			fail(c, 403, "FORBIDDEN", "No tienes acceso a esta sección")
			return
		}
		c.Set("authUser", user)
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}
