package terms

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/bson"
)

type submission struct {
	Token, Signature string
	Accepted         bool
}

func validSignature(data string) bool {
	raw, ok := strings.CutPrefix(data, "data:image/png;base64,")
	if !ok || len(raw) > 500000 {
		return false
	}
	b, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return false
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width > 2048 || cfg.Height > 1024 {
		return false
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return false
	}
	// Require visible ink, not just a nonempty PNG.
	ink := 0
	for y := 0; y < cfg.Height; y++ {
		for x := 0; x < cfg.Width; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			if a > 20000 && r+g+b < a*2 {
				ink++
				if ink >= 24 {
					return true
				}
			}
		}
	}
	return false
}

func (s *Service) preview(c *gin.Context) { s.resolve(c, false) }
func (s *Service) sign(c *gin.Context)    { s.resolve(c, true) }
func (s *Service) resolve(c *gin.Context, sign bool) {
	c.Header("Cache-Control", "no-store")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 550000)
	var input submission
	if c.ShouldBindJSON(&input) != nil || len(input.Token) != 43 {
		fail(c, 400, "Enlace inválido.")
		return
	}
	ctx := c.Request.Context()
	d, err := s.latest(ctx)
	if err != nil {
		unavailable(c)
		return
	}
	filter := bson.M{"version": d.Version, "token": input.Token, "signed": nil, "expires": bson.M{"$gt": time.Now()}}
	var row Request
	expired := func() {
		fail(c, 410, "Este enlace venció, fue utilizado o ya no está vigente. Solicita uno nuevo en INVERFIT.")
	}
	if s.requests.FindOne(ctx, filter).Decode(&row) != nil {
		expired()
		return
	}
	st, err := s.students.GetByID(ctx, row.StudentID)
	if err != nil || onboardingSigned(st, d) {
		expired()
		return
	}
	if !sign {
		c.JSON(200, gin.H{"document": d, "name": st.FullName, "expires": row.Expires})
		return
	}
	if !input.Accepted || !validSignature(input.Signature) {
		fail(c, 400, "Debes aceptar el documento y dibujar tu firma.")
		return
	}
	filter["expires"] = bson.M{"$gt": time.Now()}
	res, err := s.requests.UpdateOne(ctx, filter, bson.M{"$set": bson.M{"signed": time.Now().UTC(), "signature": input.Signature}, "$unset": bson.M{"token": 1, "next": 1}})
	if err != nil {
		unavailable(c)
		return
	}
	if res.ModifiedCount != 1 {
		expired()
		return
	}
	c.JSON(200, gin.H{"version": d.Version})
}
