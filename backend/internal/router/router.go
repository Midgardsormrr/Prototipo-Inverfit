package router

import (
	"inverfit-backend/internal/auth"
	"log/slog"
	"net/http"
	"os"

	"inverfit-backend/internal/config"
	"inverfit-backend/internal/database"
	"inverfit-backend/internal/handlers"
	"inverfit-backend/internal/middleware"
	"inverfit-backend/internal/modules/payments"
	"inverfit-backend/internal/modules/schedule"
	"inverfit-backend/internal/modules/students"

	"github.com/gin-gonic/gin"
)

// Setup configura e inicializa el router de Gin con middlewares, rutas y manejadores de error uniformes.
func Setup(cfg *config.Config, db database.Pinger, studentsHandler *students.Handler, scheduleHandler *schedule.Handler, paymentsHandler *payments.Handler, logger *slog.Logger) *gin.Engine {
	if cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()

	// Middlewares globales obligatorios
	r.Use(middleware.Recovery(logger))
	r.Use(middleware.Logging(logger))
	r.Use(middleware.CORS(cfg.CORSAllowedOrigins))

	manager := auth.New(os.Getenv("ADMIN_EMAIL"), os.Getenv("ADMIN_PASSWORD_BCRYPT"), cfg.AppEnv == "production", cfg.CORSAllowedOrigins)
	if mongoDB, ok := db.(*database.MongoDB); ok && mongoDB != nil && mongoDB.Database != nil {
		manager.UseUsers(auth.NewMongoUsers(mongoDB.Database))
	}
	r.Use(manager.Guard())
	manager.Register(r)

	// Manejo uniforme de rutas inexistentes (404)
	r.NoRoute(func(c *gin.Context) {
		c.JSON(http.StatusNotFound, handlers.ErrorResponse{
			Error: handlers.ErrorDetail{
				Code:    "NOT_FOUND",
				Message: "Ruta no encontrada",
			},
		})
	})

	// Manejo uniforme de métodos no permitidos (405)
	r.HandleMethodNotAllowed = true
	r.NoMethod(func(c *gin.Context) {
		c.JSON(http.StatusMethodNotAllowed, handlers.ErrorResponse{
			Error: handlers.ErrorDetail{
				Code:    "METHOD_NOT_ALLOWED",
				Message: "Método HTTP no permitido",
			},
		})
	})

	// Inicializar Handlers de Salud
	healthHandler := handlers.NewHealthHandler(db)

	// Grupo de endpoints de salud y diagnóstico
	healthGroup := r.Group("/health")
	{
		healthGroup.GET("/live", healthHandler.Live)
		healthGroup.GET("/ready", healthHandler.Ready)
	}

	// Grupo de endpoints de API v1
	v1 := r.Group("/api/v1")
	{
		if studentsHandler != nil {
			studentsGroup := v1.Group("/students")
			studentsHandler.RegisterRoutes(studentsGroup)
		}
		if scheduleHandler != nil {
			scheduleGroup := v1.Group("/schedule")
			scheduleHandler.RegisterRoutes(scheduleGroup)
		}
		if paymentsHandler != nil {
			paymentsGroup := v1.Group("/payments")
			paymentsHandler.RegisterRoutes(paymentsGroup)
		}
	}

	return r
}
