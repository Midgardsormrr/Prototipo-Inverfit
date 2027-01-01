package students

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"inverfit-backend/internal/signature"
)

type onboardingTokenKey struct{}

var errOnboardingLink = errors.New("el enlace no es válido o ya fue utilizado")
var ErrConsentVersionChanged = errors.New("los términos cambiaron")

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// IssueOnboardingLink reserves a student document. Replacing it with the completed
// student is a single atomic MongoDB operation, even on standalone MongoDB.
func (h *Handler) IssueOnboardingLink(c *gin.Context) {
	secret := os.Getenv("TERMS_ADMIN_KEY")
	if secret == "" || subtle.ConstantTimeCompare([]byte(c.GetHeader("Authorization")), []byte("Bearer "+secret)) != 1 {
		c.JSON(403, ErrorResponse{ErrorDetail{"FORBIDDEN", "Clave de administración incorrecta o no configurada"}})
		return
	}
	repo, ok := h.service.(*service)
	if !ok {
		c.Status(503)
		return
	}
	db, ok := repo.repo.(*mongoRepository)
	if !ok || db.collection == nil {
		c.Status(503)
		return
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		c.Status(500)
		return
	}
	token := base64.RawURLEncoding.EncodeToString(random)
	_, err := db.collection.InsertOne(c.Request.Context(), bson.M{"_id": primitive.NewObjectID(), "archivedAt": time.Now().UTC(), "onboardingTokenHash": tokenHash(token)})
	if err != nil {
		c.JSON(503, ErrorResponse{ErrorDetail{"SERVICE_UNAVAILABLE", "No se pudo generar el enlace"}})
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(201, gin.H{"token": token})
}
func (h *Handler) PreviewOnboardingLink(c *gin.Context) {
	var body struct {
		Token string `json:"token"`
	}
	if c.ShouldBindJSON(&body) != nil || strings.TrimSpace(body.Token) == "" {
		c.JSON(400, ErrorResponse{ErrorDetail{"INVALID_LINK", errOnboardingLink.Error()}})
		return
	}
	svc, ok := h.service.(*service)
	if !ok {
		c.Status(503)
		return
	}
	repo, ok := svc.repo.(*mongoRepository)
	if !ok || repo.collection == nil {
		c.Status(503)
		return
	}
	err := repo.collection.FindOne(c.Request.Context(), bson.M{"onboardingTokenHash": tokenHash(body.Token)}, options.FindOne().SetProjection(bson.M{"_id": 1})).Err()
	if errors.Is(err, mongo.ErrNoDocuments) {
		c.JSON(410, ErrorResponse{ErrorDetail{"INVALID_LINK", errOnboardingLink.Error()}})
		return
	}
	if err != nil {
		c.Status(503)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"valid": true})
}
func (h *Handler) CompleteOnboarding(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 600000)
	var body struct {
		Token   string               `json:"token"`
		Student CreateStudentRequest `json:"student"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			c.JSON(413, ErrorResponse{ErrorDetail{"PAYLOAD_TOO_LARGE", "El formulario supera el tamaño permitido"}})
			return
		}
		c.JSON(400, ErrorResponse{ErrorDetail{"INVALID_JSON", "Formulario inválido"}})
		return
	}
	if len(body.Token) != 43 {
		c.JSON(400, ErrorResponse{ErrorDetail{"INVALID_LINK", errOnboardingLink.Error()}})
		return
	}
	o := body.Student.Onboarding
	if o == nil || !o.ConsentAccepted || !o.TruthDeclared || strings.TrimSpace(o.TermsVersion) == "" || !signature.Valid(o.DigitalSignature) {
		c.JSON(400, ErrorResponse{ErrorDetail{"INVALID_CONSENT", "Debes aceptar los términos, declarar la veracidad de los datos y dibujar tu firma"}})
		return
	}
	if h.consent == nil {
		c.JSON(503, ErrorResponse{ErrorDetail{"SERVICE_UNAVAILABLE", "No se pudieron verificar los términos"}})
		return
	}
	// La fecha de aceptación proviene del servidor.
	o.ConsentTimestamp = time.Now().UTC().Format(time.RFC3339Nano)
	body.Student.MembershipStatus = StatusToReview
	ctx := context.WithValue(c.Request.Context(), onboardingTokenKey{}, tokenHash(body.Token))
	var result *StudentResponse
	err := h.consent.AcceptCurrent(ctx, o.TermsVersion, func() error {
		var err error
		result, err = h.service.Create(ctx, body.Student)
		return err
	})
	if errors.Is(err, ErrConsentVersionChanged) {
		c.JSON(409, ErrorResponse{ErrorDetail{"TERMS_CHANGED", "Los términos cambiaron. Revisa la versión vigente y vuelve a firmar."}})
		return
	}
	if errors.Is(err, errOnboardingLink) {
		c.JSON(410, ErrorResponse{ErrorDetail{"INVALID_LINK", errOnboardingLink.Error()}})
		return
	}
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusCreated, gin.H{"success": true, "id": result.ID})
}
