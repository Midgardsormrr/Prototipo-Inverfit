package students

import (
	"context"
	"errors"
	"inverfit-backend/internal/auth"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/mongo"
)

// ErrorDetail estructura el detalle de error estandarizado para la API.
type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ErrorResponse estructura la respuesta uniforme de error.
type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

// Handler gestiona los endpoints HTTP del módulo de alumnos.
type Handler struct {
	service     Service
	evaluations *mongo.Collection
	consent     ConsentVerifier
}

// A coach without contract permission may view the medical intake without its signature.
func redactConsent(c *gin.Context, student *StudentResponse) {
	user, ok := c.Get("authUser")
	if !ok || student == nil || student.Onboarding == nil {
		return
	}
	principal, ok := user.(*auth.User)
	if !ok || principal.Role == "Administrador" {
		return
	}
	for _, permission := range principal.Permissions {
		if permission == "contratos" {
			return
		}
	}
	copyOnboarding := *student.Onboarding
	copyOnboarding.ConsentAccepted = false
	copyOnboarding.TruthDeclared = false
	copyOnboarding.ConsentTimestamp = ""
	copyOnboarding.DigitalSignature = ""
	copyOnboarding.TermsVersion = ""
	student.Onboarding = &copyOnboarding
}

func clearCoachConsentInput(c *gin.Context, onboarding *StudentOnboarding) {
	user, ok := c.Get("authUser")
	if !ok || onboarding == nil {
		return
	}
	principal, ok := user.(*auth.User)
	if !ok || principal.Role != "Coach" {
		return
	}
	onboarding.ConsentAccepted = false
	onboarding.TruthDeclared = false
	onboarding.ConsentTimestamp = ""
	onboarding.DigitalSignature = ""
	onboarding.TermsVersion = ""
}

// ConsentVerifier ejecuta la escritura si la versión sigue vigente.
type ConsentVerifier interface {
	AcceptCurrent(context.Context, string, func() error) error
}

func (h *Handler) UseConsentVerifier(verifier ConsentVerifier) { h.consent = verifier }

// NewHandler inicializa una nueva instancia de Handler con su servicio inyectado.
func NewHandler(service Service) *Handler {
	return &Handler{
		service: service,
	}
}

// RegisterRoutes registra los endpoints del módulo de alumnos bajo el grupo recibido (ej: /api/v1/students).
func (h *Handler) RegisterRoutes(rg *gin.RouterGroup) {
	rg.POST("/onboarding/issue", h.IssueOnboardingLink)
	rg.POST("/onboarding/preview", h.PreviewOnboardingLink)
	rg.POST("/onboarding/complete", h.CompleteOnboarding)
	rg.GET("/overview", h.Overview)
	rg.GET("/evaluations", h.listEvaluations)
	rg.POST("/:id/evaluations", h.saveEvaluation)
	rg.GET("", h.List)
	rg.GET("/:id", h.GetByID)
	rg.POST("", h.Create)
	rg.PUT("/:id", h.Update)
	rg.DELETE("/:id", h.Delete)
}

// Overview proporciona los datos necesarios para agenda y evaluaciones sin abrir la ficha completa.
func (h *Handler) Overview(c *gin.Context) {
	user, ok := c.MustGet("authUser").(*auth.User)
	if !ok {
		c.Status(403)
		return
	}
	allowed := func(p string) bool {
		if user.Role == "Administrador" {
			return true
		}
		for _, value := range user.Permissions {
			if value == p {
				return true
			}
		}
		return false
	}
	students, err := h.service.List(c.Request.Context(), StudentListFilter{})
	if err != nil {
		h.respondError(c, err)
		return
	}
	result := make([]gin.H, 0, len(students))
	for _, s := range students {
		item := gin.H{"id": s.ID, "fullName": s.FullName, "frequency": s.Frequency, "membershipStatus": s.MembershipStatus}
		if allowed("evaluaciones") {
			item["healthConditions"] = s.HealthConditions
			if s.Onboarding != nil {
				item["onboarding"] = gin.H{"age": s.Onboarding.Age}
			}
		}
		if allowed("contratos") {
			item["email"] = s.Email
			item["createdAt"] = s.CreatedAt
			if s.Onboarding != nil {
				intake := gin.H{"consentAccepted": s.Onboarding.ConsentAccepted, "consentTimestamp": s.Onboarding.ConsentTimestamp, "digitalSignature": s.Onboarding.DigitalSignature, "termsVersion": s.Onboarding.TermsVersion}
				if allowed("evaluaciones") {
					intake["age"] = s.Onboarding.Age
				}
				item["onboarding"] = intake
			}
		}
		result = append(result, item)
	}
	c.JSON(200, result)
}

// List maneja GET /api/v1/students.
func (h *Handler) List(c *gin.Context) {
	filter := StudentListFilter{
		Name:      c.Query("name"),
		Status:    c.Query("status"),
		Frequency: c.Query("frequency"),
	}

	result, err := h.service.List(c.Request.Context(), filter)
	if err != nil {
		h.respondError(c, err)
		return
	}
	for i := range result {
		redactConsent(c, &result[i])
	}
	c.JSON(http.StatusOK, result)
}

// GetByID maneja GET /api/v1/students/:id.
func (h *Handler) GetByID(c *gin.Context) {
	id := c.Param("id")

	student, err := h.service.GetByID(c.Request.Context(), id)
	if err != nil {
		h.respondError(c, err)
		return
	}
	redactConsent(c, student)
	c.JSON(http.StatusOK, student)
}

// Create maneja POST /api/v1/students.
func (h *Handler) Create(c *gin.Context) {
	var req CreateStudentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: ErrorDetail{
				Code:    "INVALID_JSON",
				Message: "Formato de cuerpo JSON inválido o malformado",
			},
		})
		return
	}

	clearCoachConsentInput(c, req.Onboarding)
	created, err := h.service.Create(c.Request.Context(), req)
	if err != nil {
		h.respondError(c, err)
		return
	}
	redactConsent(c, created)
	c.JSON(http.StatusCreated, created)
}

// Update maneja PUT /api/v1/students/:id.
func (h *Handler) Update(c *gin.Context) {
	id := c.Param("id")

	var req UpdateStudentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: ErrorDetail{
				Code:    "INVALID_JSON",
				Message: "Formato de cuerpo JSON inválido o malformado",
			},
		})
		return
	}

	clearCoachConsentInput(c, req.Onboarding)
	updated, err := h.service.Update(c.Request.Context(), id, req)
	if err != nil {
		h.respondError(c, err)
		return
	}
	redactConsent(c, updated)
	c.JSON(http.StatusOK, updated)
}

// Delete maneja DELETE /api/v1/students/:id (eliminación lógica / archivado).
func (h *Handler) Delete(c *gin.Context) {
	id := c.Param("id")

	if err := h.service.Delete(c.Request.Context(), id); err != nil {
		h.respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Alumno archivado exitosamente",
	})
}

// respondError mapea los errores de dominio de la capa service a respuestas HTTP con códigos de estado pertinentes.
func (h *Handler) respondError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrStaleRecord):
		c.JSON(409, ErrorResponse{ErrorDetail{"STALE_RECORD", err.Error()}})
	case errors.Is(err, ErrStudentNotFound):
		c.JSON(http.StatusNotFound, ErrorResponse{
			Error: ErrorDetail{
				Code:    "STUDENT_NOT_FOUND",
				Message: "El alumno solicitado no existe o se encuentra archivado",
			},
		})
	case errors.Is(err, ErrInvalidID):
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: ErrorDetail{
				Code:    "INVALID_ID",
				Message: "El identificador de alumno proporcionado no tiene un formato válido",
			},
		})
	case errors.Is(err, ErrEmptyName):
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: ErrorDetail{
				Code:    "EMPTY_NAME",
				Message: err.Error(),
			},
		})
	case errors.Is(err, ErrInvalidFrequency):
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: ErrorDetail{
				Code:    "INVALID_FREQUENCY",
				Message: err.Error(),
			},
		})
	case errors.Is(err, ErrInvalidStatus):
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: ErrorDetail{
				Code:    "INVALID_STATUS",
				Message: err.Error(),
			},
		})
	case errors.Is(err, ErrDatabaseUnavailable):
		c.JSON(http.StatusServiceUnavailable, ErrorResponse{
			Error: ErrorDetail{
				Code:    "SERVICE_UNAVAILABLE",
				Message: "Base de datos no disponible para completar la solicitud",
			},
		})
	default:
		c.JSON(http.StatusInternalServerError, ErrorResponse{
			Error: ErrorDetail{
				Code:    "INTERNAL_SERVER_ERROR",
				Message: "Ocurrió un error inesperado al procesar la solicitud",
			},
		})
	}
}
