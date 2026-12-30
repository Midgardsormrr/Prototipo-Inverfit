package students

import "testing"

func TestMedicalVersions(t *testing.T) {
	s := Student{Onboarding: &StudentOnboarding{DigitalSignature: "original", ChronicDiseases: "A"}}
	before := s.medicalBaseline()
	if err := s.recordMedicalChange(before, UpdateStudentRequest{}); err != nil || len(s.MedicalHistory) != 0 {
		t.Fatal("unchanged form")
	}
	req := UpdateStudentRequest{Clinical: &ClinicalFields{ChronicDiseases: "B"}}
	if err := s.recordMedicalChange(before, req); err != nil {
		t.Fatal(err)
	}
	if len(s.MedicalHistory) != 2 || s.MedicalHistory[0].ChronicDiseases != "A" || s.medicalBaseline().ChronicDiseases != "B" || s.Onboarding.DigitalSignature != "original" || s.Onboarding.ChronicDiseases != "A" {
		t.Fatal("lost original")
	}
	count := 0
	if err := s.recordMedicalChange(s.medicalBaseline(), UpdateStudentRequest{ExpectedMedicalCount: &count, Clinical: &ClinicalFields{}}); err != ErrStaleRecord {
		t.Fatal("stale update")
	}
}
