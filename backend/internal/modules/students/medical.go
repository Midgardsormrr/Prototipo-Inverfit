package students

import (
	"errors"
	"time"
)

var ErrStaleRecord = errors.New("La ficha cambió. Recarga antes de volver a guardar")

// The signed onboarding remains intact. Subsequent clinical updates have no signature.
type ClinicalFields struct {
	HadCovid                string `json:"hadCovid"`
	CovidSequelae           string `json:"covidSequelae"`
	ChronicDiseases         string `json:"chronicDiseases"`
	SurgeriesInjuries       string `json:"surgeriesInjuries"`
	InjuriesPreventExercise string `json:"injuriesPreventExercise"`
	CurrentDifficulties     string `json:"currentDifficulties"`
	FrequentConsumption     string `json:"frequentConsumption"`
}
type MedicalData struct {
	ClinicalFields   `bson:",inline"`
	HealthConditions string `json:"healthConditions"`
	EmergencyContact string `json:"emergencyContact"`
}
type MedicalVersion struct {
	MedicalData `bson:",inline"`
	RecordedAt  time.Time `json:"recordedAt"`
	Author      string    `json:"author"`
}

func (s *Student) medicalBaseline() MedicalVersion {
	if n := len(s.MedicalHistory); n > 0 {
		return s.MedicalHistory[n-1]
	}
	v := MedicalVersion{RecordedAt: s.CreatedAt, Author: "Registro inicial"}
	v.HealthConditions = s.HealthConditions
	v.EmergencyContact = s.EmergencyContact
	if o := s.Onboarding; o != nil {
		v.ClinicalFields = ClinicalFields{o.HadCovid, o.CovidSequelae, o.ChronicDiseases, o.SurgeriesInjuries, o.InjuriesPreventExercise, o.CurrentDifficulties, o.FrequentConsumption}
	}
	return v
}
func (s *Student) recordMedicalChange(before MedicalVersion, req UpdateStudentRequest) error {
	data := before.MedicalData
	data.HealthConditions = s.HealthConditions
	data.EmergencyContact = s.EmergencyContact
	if req.Clinical != nil {
		data.ClinicalFields = *req.Clinical
	}
	if data == before.MedicalData {
		return nil
	}
	if req.ExpectedMedicalCount != nil && *req.ExpectedMedicalCount != len(s.MedicalHistory) {
		return ErrStaleRecord
	}
	if len(s.MedicalHistory) == 0 {
		s.MedicalHistory = []MedicalVersion{before}
	}
	author := req.MedicalAuthor
	if author == "" {
		author = "Entrenador"
	}
	s.MedicalHistory = append(s.MedicalHistory, MedicalVersion{data, time.Now().UTC(), author})
	return nil
}
