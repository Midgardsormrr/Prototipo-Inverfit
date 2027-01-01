package auth

import (
	"context"
	"errors"
	"net/http"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"golang.org/x/crypto/bcrypt"
)

var errNoSession = errors.New("no active session")

type User struct {
	ID           string   `bson:"_id" json:"id"`
	Name         string   `bson:"name" json:"name"`
	Email        string   `bson:"email" json:"email"`
	Role         string   `bson:"role" json:"role"`
	PasswordHash string   `bson:"passwordHash" json:"-"`
	Permissions  []string `bson:"permissions" json:"permissions"`
	Enabled      bool     `bson:"enabled" json:"enabled"`
}

func (u *User) public() gin.H {
	letter := ""
	for _, r := range u.Name {
		letter = strings.ToUpper(string(r))
		break
	}
	return gin.H{"id": u.ID, "name": u.Name, "email": u.Email, "role": u.Role, "avatarLetter": letter, "permissions": u.Permissions}
}

type UserStore interface {
	GetByID(context.Context, string) (*User, error)
	GetByEmail(context.Context, string) (*User, error)
	List(context.Context) ([]User, error)
	Create(context.Context, *User) error
	Update(context.Context, *User) error
}

type MongoUsers struct{ coll *mongo.Collection }

func NewMongoUsers(db *mongo.Database) *MongoUsers {
	return &MongoUsers{coll: db.Collection("coach_users")}
}
func (s *MongoUsers) GetByID(ctx context.Context, id string) (*User, error) {
	var u User
	err := s.coll.FindOne(ctx, bson.M{"_id": id}).Decode(&u)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	return &u, err
}
func (s *MongoUsers) GetByEmail(ctx context.Context, email string) (*User, error) {
	return s.GetByID(ctx, email)
}
func (s *MongoUsers) List(ctx context.Context) ([]User, error) {
	cur, err := s.coll.Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "name", Value: 1}}))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := []User{}
	err = cur.All(ctx, &out)
	return out, err
}
func (s *MongoUsers) Create(ctx context.Context, u *User) error {
	_, err := s.coll.InsertOne(ctx, u)
	return err
}
func (s *MongoUsers) Update(ctx context.Context, u *User) error {
	res, err := s.coll.ReplaceOne(ctx, bson.M{"_id": u.ID}, u)
	if err == nil && res.MatchedCount == 0 {
		return mongo.ErrNoDocuments
	}
	return err
}

func hasPermission(permissions []string, value string) bool {
	for _, p := range permissions {
		if p == value {
			return true
		}
	}
	return false
}

// Restricción por defecto. Las rutas financieras y de administración son exclusivas del administrador.
func coachAllowed(perms []string, method, p string) bool {
	if p == "/api/v1/students/overview" && method == "GET" {
		return hasPermission(perms, "agenda") || hasPermission(perms, "evaluaciones") || hasPermission(perms, "contratos") || hasPermission(perms, "alumnos")
	}
	if strings.HasPrefix(p, "/api/v1/schedule/") {
		return hasPermission(perms, "agenda")
	}
	if p == "/api/v1/students/evaluations" || (strings.HasPrefix(p, "/api/v1/students/") && strings.HasSuffix(p, "/evaluations")) {
		return hasPermission(perms, "evaluaciones")
	}
	if strings.HasPrefix(p, "/api/v1/students/onboarding/") {
		return false
	}
	if p == "/api/v1/students" || strings.HasPrefix(p, "/api/v1/students/") {
		return hasPermission(perms, "alumnos")
	}
	if p == "/api/v1/terms/state" {
		return hasPermission(perms, "contratos")
	}
	if p == "/api/v1/terms/read-history" && method == "POST" {
		return hasPermission(perms, "contratos")
	}
	return false
}

type userInput struct {
	Name        string   `json:"name"`
	Email       string   `json:"email"`
	Password    string   `json:"password"`
	Permissions []string `json:"permissions"`
	Enabled     *bool    `json:"enabled"`
}

func validateUserInput(in *userInput, creating bool) bool {
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	address, err := mail.ParseAddress(in.Email)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 100 || err != nil || address.Address != in.Email || len(in.Email) > 254 {
		return false
	}
	if (creating || in.Password != "") && (utf8.RuneCountInString(in.Password) < 16 || len(in.Password) > 72) {
		return false
	}
	seen := map[string]bool{}
	for _, p := range in.Permissions {
		if (p != "agenda" && p != "alumnos" && p != "evaluaciones" && p != "contratos") || seen[p] {
			return false
		}
		seen[p] = true
	}
	return true
}
func (m *Manager) listUsers(c *gin.Context) {
	if m.users == nil {
		fail(c, 503, "AUTH_UNAVAILABLE", "No se pudieron consultar las cuentas")
		return
	}
	users, err := m.users.List(c.Request.Context())
	if err != nil {
		fail(c, 503, "AUTH_UNAVAILABLE", "No se pudieron consultar las cuentas")
		return
	}
	c.JSON(200, users)
}
func (m *Manager) createUser(c *gin.Context) {
	if m.users == nil {
		fail(c, 503, "AUTH_UNAVAILABLE", "No se pudieron administrar las cuentas")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	var in userInput
	if c.ShouldBindJSON(&in) != nil || !validateUserInput(&in, true) || in.Email == m.email {
		fail(c, 400, "INVALID_USER", "Revisa nombre, correo, permisos y contraseña de al menos 16 caracteres")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		fail(c, 503, "AUTH_UNAVAILABLE", "No se pudo crear la cuenta")
		return
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	u := &User{ID: in.Email, Email: in.Email, Name: in.Name, Role: "Coach", PasswordHash: string(hash), Permissions: in.Permissions, Enabled: enabled}
	if err = m.users.Create(c.Request.Context(), u); mongo.IsDuplicateKeyError(err) {
		fail(c, 409, "DUPLICATE_USER", "Ya existe una cuenta con ese correo")
		return
	} else if err != nil {
		fail(c, 503, "AUTH_UNAVAILABLE", "No se pudo crear la cuenta")
		return
	}
	c.JSON(201, u)
}
func (m *Manager) updateUser(c *gin.Context) {
	if m.users == nil {
		fail(c, 503, "AUTH_UNAVAILABLE", "No se pudieron administrar las cuentas")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	var in userInput
	if c.ShouldBindJSON(&in) != nil || !validateUserInput(&in, false) || in.Email != c.Param("id") || in.Enabled == nil {
		fail(c, 400, "INVALID_USER", "Revisa los datos de la cuenta")
		return
	}
	u, err := m.users.GetByID(c.Request.Context(), in.Email)
	if err != nil {
		fail(c, 503, "AUTH_UNAVAILABLE", "No se pudo consultar la cuenta")
		return
	}
	if u == nil {
		fail(c, 404, "NOT_FOUND", "Cuenta no encontrada")
		return
	}
	u.Name, u.Permissions, u.Enabled = in.Name, in.Permissions, *in.Enabled
	if in.Password != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			fail(c, 503, "AUTH_UNAVAILABLE", "No se pudo actualizar la cuenta")
			return
		}
		u.PasswordHash = string(hash)
	}
	if err = m.users.Update(c.Request.Context(), u); err != nil {
		fail(c, 503, "AUTH_UNAVAILABLE", "No se pudo actualizar la cuenta")
		return
	}
	if in.Password != "" || !u.Enabled {
		m.mu.Lock()
		for key, session := range m.sessions {
			if session.userID == u.ID {
				delete(m.sessions, key)
			}
		}
		m.mu.Unlock()
	}
	c.JSON(200, u)
}
