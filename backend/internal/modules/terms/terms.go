package terms

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"inverfit-backend/internal/modules/students"
)

//go:embed initial.txt
var initialText string

type Document struct {
	Number     int       `bson:"_id" json:"number"`
	Version    string    `json:"version"`
	Title      string    `json:"title"`
	Content    string    `json:"content"`
	Published  time.Time `json:"effectiveDate"`
	Recipients []string  `json:"-"`
}

var initial = Document{Number: 1, Version: "v1.0 (2026)", Title: "Términos y Condiciones del Servicio de Entrenamiento — INVERFIT", Content: initialText}

type Request struct {
	ID        string     `bson:"_id" json:"-"`
	StudentID string     `bson:"student" json:"studentId"`
	Version   string     `json:"version"`
	Token     string     `json:"-"`
	Expires   time.Time  `json:"expires"`
	SignedAt  *time.Time `bson:"signed,omitempty" json:"signedAt,omitempty"`
	Signature string     `bson:"signature,omitempty" json:"signature,omitempty"`
	Delivery  string     `json:"delivery"`
	Reminders int        `json:"reminders"`
	Sent      bool       `json:"sent"`
	Next      time.Time  `json:"-"`
	Manual    bool       `json:"-"`
	Attempt   string     `json:"-"`
}

type Service struct {
	publication            sync.RWMutex
	docs, requests         *mongo.Collection
	students               students.Service
	admin, base, key, from string
	client                 *http.Client
	wake                   chan struct{}
}

// AcceptCurrent coordina el registro con las publicaciones de esta instancia.
func (s *Service) AcceptCurrent(ctx context.Context, version string, persist func() error) error {
	s.publication.RLock()
	defer s.publication.RUnlock()
	doc, err := s.latest(ctx)
	if err != nil {
		return students.ErrDatabaseUnavailable
	}
	if version != doc.Version {
		return students.ErrConsentVersionChanged
	}
	return persist()
}

func New(db *mongo.Database, reader students.Service, admin, base, key, from string) *Service {
	return &Service{docs: db.Collection("terms_versions"), requests: db.Collection("terms_requests"), students: reader,
		admin: admin, base: strings.TrimRight(base, "/"), key: key, from: from, client: &http.Client{Timeout: 8 * time.Second}, wake: make(chan struct{}, 1)}
}

func (s *Service) Register(r *gin.Engine) {
	g := r.Group("/api/v1/terms")
	g.GET("/current", s.current)
	g.GET("/state", s.state)
	g.POST("/preview", s.preview)
	g.POST("/sign", s.sign)
	g.POST("/read-history", s.history)
	admin := g.Group("", func(c *gin.Context) {
		if s.admin == "" || subtle.ConstantTimeCompare([]byte(c.GetHeader("Authorization")), []byte("Bearer "+s.admin)) != 1 {
			fail(c, 403, "Configura o verifica la clave de administración de términos.")
			c.Abort()
			return
		}
		c.Next()
	})
	admin.POST("/publish", s.publish)
	admin.POST("/request", s.issue)
	admin.POST("/history", s.history)
}

func fail(c *gin.Context, status int, msg string) {
	c.JSON(status, gin.H{"error": gin.H{"code": "TERMS", "message": msg}})
}
func unavailable(c *gin.Context) {
	fail(c, 503, "No se pudieron consultar los términos. Intenta nuevamente.")
}
func (s *Service) documents(ctx context.Context) ([]Document, error) {
	cur, err := s.docs.Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "_id", Value: -1}}).SetProjection(bson.M{"recipients": 0}))
	if err != nil {
		return nil, err
	}
	var docs []Document
	if err = cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	return append(docs, initial), nil
}
func (s *Service) latest(ctx context.Context) (Document, error) {
	var doc Document
	err := s.docs.FindOne(ctx, bson.M{}, options.FindOne().SetSort(bson.D{{Key: "_id", Value: -1}})).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return initial, nil
	}
	return doc, err
}
func (s *Service) current(c *gin.Context) {
	d, err := s.latest(c.Request.Context())
	if err != nil {
		unavailable(c)
		return
	}
	c.JSON(200, d)
}
func (s *Service) state(c *gin.Context) {
	ctx := c.Request.Context()
	docs, err := s.documents(ctx)
	if err != nil {
		unavailable(c)
		return
	}
	cur, err := s.requests.Find(ctx, bson.M{"version": docs[0].Version}, options.Find().SetProjection(bson.M{"signature": 0, "token": 0}))
	if err != nil {
		unavailable(c)
		return
	}
	requests := []Request{}
	if cur.All(ctx, &requests) != nil {
		unavailable(c)
		return
	}
	c.JSON(200, gin.H{"documents": docs, "requests": requests, "mailReady": s.ready()})
}

func (s *Service) publish(c *gin.Context) {
	ctx := c.Request.Context()
	var input struct{ Version, Title, Content, Previous string }
	if c.ShouldBindJSON(&input) != nil {
		fail(c, 400, "Revisa el documento.")
		return
	}
	doc := Document{Version: strings.TrimSpace(input.Version), Title: strings.TrimSpace(input.Title), Content: strings.TrimSpace(input.Content)}
	if doc.Version == "" || doc.Title == "" || doc.Content == "" || len(doc.Version) > 128 || len(doc.Title) > 512 || len(doc.Content) > 200000 || strings.ContainsAny(doc.Version, "\r\n") {
		fail(c, 400, "Indica una versión, un título y un contenido válidos.")
		return
	}
	s.publication.Lock()
	defer s.publication.Unlock()
	docs, err := s.documents(ctx)
	if err != nil {
		unavailable(c)
		return
	}
	if docs[0].Version != input.Previous {
		fail(c, 409, "La versión vigente cambió. Recarga antes de publicar.")
		return
	}
	for _, d := range docs {
		if strings.EqualFold(d.Version, doc.Version) {
			fail(c, 409, "Ya se usó esa versión. Indica una nueva.")
			return
		}
	}
	list, err := s.students.List(ctx, students.StudentListFilter{})
	if err != nil {
		unavailable(c)
		return
	}
	for _, st := range list {
		doc.Recipients = append(doc.Recipients, st.ID)
	}
	doc.Number = docs[0].Number + 1
	doc.Published = time.Now().UTC()
	if _, err = s.docs.InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			fail(c, 409, "Ya se publicó otra versión.")
			return
		}
		unavailable(c)
		return
	}
	s.signal()
	c.JSON(201, doc)
}

func requestID(d Document, id string) string { return fmt.Sprintf("%d:%s", d.Number, id) }
func token() string {
	var buf [32]byte
	rand.Read(buf[:])
	return base64.RawURLEncoding.EncodeToString(buf[:])
}
func onboardingSigned(st *students.StudentResponse, d Document) bool {
	o := st.Onboarding
	if o == nil || !o.ConsentAccepted || o.DigitalSignature == "" {
		return false
	}
	if d.Number == 1 {
		return true
	}
	created, err := time.Parse(time.RFC3339, st.CreatedAt)
	return err == nil && !created.Before(d.Published.Truncate(time.Second)) && o.TermsVersion == d.Version
}
func (s *Service) history(c *gin.Context) {
	var in struct{ StudentID string }
	if c.ShouldBindJSON(&in) != nil || in.StudentID == "" {
		fail(c, 400, "Falta el alumno.")
		return
	}
	ctx := c.Request.Context()
	cur, err := s.requests.Find(ctx, bson.M{"student": in.StudentID, "signed": bson.M{"$exists": true}})
	if err != nil {
		unavailable(c)
		return
	}
	rows := []Request{}
	if cur.All(ctx, &rows) != nil {
		unavailable(c)
		return
	}
	c.JSON(200, rows)
}

func (s *Service) ensure(ctx context.Context, d Document, id string, notify bool) (Request, error) {
	now := time.Now().UTC()
	row := Request{ID: requestID(d, id), StudentID: id, Version: d.Version, Token: token(), Expires: now.Add(7 * 24 * time.Hour), Delivery: "idle", Attempt: token()}
	if notify {
		row.Delivery = "queued"
		row.Next = now
	}
	var saved Request
	err := s.requests.FindOneAndUpdate(ctx, bson.M{"_id": row.ID}, bson.M{"$setOnInsert": row}, options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)).Decode(&saved)
	return saved, err
}
func (s *Service) issue(c *gin.Context) {
	var in struct{ StudentID, Action, Version string }
	if c.ShouldBindJSON(&in) != nil || (in.Action != "link" && in.Action != "renew" && in.Action != "send") {
		fail(c, 400, "Solicitud inválida.")
		return
	}
	ctx := c.Request.Context()
	d, err := s.latest(ctx)
	if err != nil {
		unavailable(c)
		return
	}
	st, err := s.students.GetByID(ctx, in.StudentID)
	if err != nil || d.Version != in.Version || onboardingSigned(st, d) {
		fail(c, 409, "Revisa el alumno y la versión vigente.")
		return
	}
	row, err := s.ensure(ctx, d, st.ID, d.Number > 1)
	if err != nil {
		unavailable(c)
		return
	}
	if row.SignedAt != nil {
		fail(c, 409, "Esta versión ya fue firmada.")
		return
	}
	now := time.Now().UTC()
	set := bson.M{}
	if in.Action == "renew" || !row.Expires.After(now) {
		set["token"] = token()
		set["expires"] = now.Add(7 * 24 * time.Hour)
	}
	if in.Action == "send" {
		set["delivery"] = "queued"
		set["next"] = now
		set["manual"] = row.Sent
		set["attempt"] = token()
	}
	if len(set) > 0 {
		err = s.requests.FindOneAndUpdate(ctx, bson.M{"_id": row.ID, "signed": nil, "token": row.Token}, bson.M{"$set": set}, options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&row)
		if err != nil {
			fail(c, 409, "La solicitud cambió. Vuelve a intentarlo.")
			return
		}
	}
	if in.Action == "send" {
		s.signal()
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"token": row.Token, "expires": row.Expires, "mailReady": s.ready()})
}
