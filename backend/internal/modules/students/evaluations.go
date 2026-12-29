package students

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

func (h *Handler) UseEvaluationCollection(db *mongo.Database) {
	h.evaluations = db.Collection("evaluation_versions")
}

// A deterministic primary key prevents two edits from claiming the same revision.
type evaluationVersion struct {
	ID        string `bson:"_id"`
	StudentID string `bson:"studentId"`
	Data      string `bson:"data"`
}

var validEvaluationID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,100}$`)

func (h *Handler) saveEvaluation(c *gin.Context) {
	if h.evaluations == nil {
		h.respondError(c, ErrDatabaseUnavailable)
		return
	}
	ctx := c.Request.Context()
	st, err := h.service.GetByID(ctx, c.Param("id"))
	if err != nil {
		h.respondError(c, err)
		return
	}
	var data map[string]json.RawMessage
	var meta struct {
		ID, Date, Status, StudentID string
		Version                     int
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 256<<10)
	err = c.ShouldBindJSON(&data)
	raw, _ := json.Marshal(data)
	if err != nil || json.Unmarshal(raw, &meta) != nil || !validEvaluationID.MatchString(meta.ID) || meta.StudentID != st.ID || meta.Status != "Registrada" || meta.Version < 1 {
		c.JSON(400, ErrorResponse{ErrorDetail{"INVALID_EVALUATION", "Evaluación inválida"}})
		return
	}
	if _, err = time.Parse("2006-01-02", meta.Date); err != nil {
		c.JSON(400, ErrorResponse{ErrorDetail{"INVALID_DATE", "Fecha inválida"}})
		return
	}
	key := func(version int) string { return fmt.Sprintf("%s:%s:%d", st.ID, meta.ID, version) }
	if meta.Version > 1 {
		err = h.evaluations.FindOne(ctx, bson.M{"_id": key(meta.Version - 1)}).Err()
		if err == mongo.ErrNoDocuments {
			h.respondError(c, ErrStaleRecord)
			return
		}
		if err != nil {
			h.respondError(c, err)
			return
		}
	}
	delete(data, "history")
	data["recordedAt"], _ = json.Marshal(time.Now().UTC())
	data["studentName"], _ = json.Marshal(st.FullName)
	raw, _ = json.Marshal(data)
	_, err = h.evaluations.InsertOne(ctx, evaluationVersion{key(meta.Version), st.ID, string(raw)})
	if mongo.IsDuplicateKeyError(err) {
		h.respondError(c, ErrStaleRecord)
		return
	}
	if err != nil {
		h.respondError(c, err)
		return
	}
	c.JSON(201, data)
}

func (h *Handler) listEvaluations(c *gin.Context) {
	if h.evaluations == nil {
		h.respondError(c, ErrDatabaseUnavailable)
		return
	}
	ctx := c.Request.Context()
	cursor, err := h.evaluations.Find(ctx, bson.M{})
	if err != nil {
		h.respondError(c, err)
		return
	}
	defer cursor.Close(ctx)
	out := []json.RawMessage{}
	for cursor.Next(ctx) {
		var v evaluationVersion
		if err = cursor.Decode(&v); err != nil {
			h.respondError(c, err)
			return
		}
		out = append(out, json.RawMessage(v.Data))
	}
	if cursor.Err() != nil {
		h.respondError(c, cursor.Err())
		return
	}
	c.JSON(200, out)
}
