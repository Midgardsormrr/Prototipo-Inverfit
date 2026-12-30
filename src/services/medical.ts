import type { Student } from '@/types'

export const questions = {
  chronicDiseases: 'Enfermedades crónicas',
  surgeriesInjuries: 'Cirugías y lesiones',
  injuriesPreventExercise: '¿Las lesiones impiden entrenar?',
  currentDifficulties: 'Dificultades actuales',
  hadCovid: '¿Tuvo COVID-19?',
  covidSequelae: 'Secuelas de COVID-19',
  frequentConsumption: 'Consumo frecuente'
}
export type ClinicalFields = Record<keyof typeof questions, string>
export const medicalLabels = {healthConditions: 'Antecedentes de salud', emergencyContact: 'Contacto de emergencia', ...questions}
export type MedicalVersion = ClinicalFields & {
  healthConditions: string
  emergencyContact: string
  author: string
  recordedAt: string
}

export function clinicalFields(source?: Partial<ClinicalFields>): ClinicalFields {
  return Object.fromEntries(Object.keys(questions).map(k => [k, source?.[k as keyof ClinicalFields] || ''])) as ClinicalFields
}

export function medicalVersions(st: Student): MedicalVersion[] {
  return st.medicalHistory?.length ? st.medicalHistory : [{
    ...clinicalFields(st.onboarding), healthConditions: st.healthConditions || '',
    emergencyContact: st.emergencyContact || '', recordedAt: st.createdAt, author: 'Registro inicial'
  }]
}

export function updateMedicalHistory(st: Student, changes: Partial<Student>) {
  const history = medicalVersions(st)
  const before = history[history.length - 1]!
  const next = { ...before, ...changes.clinical,
    healthConditions: changes.healthConditions ?? before.healthConditions,
    emergencyContact: changes.emergencyContact ?? before.emergencyContact }
  if (!Object.keys(medicalLabels).some(k => before[k as keyof MedicalVersion] !== next[k as keyof MedicalVersion])) return st.medicalHistory
  if (changes.expectedMedicalCount != null && changes.expectedMedicalCount !== (st.medicalHistory?.length || 0)) {
    throw new Error('La ficha cambió. Recarga antes de volver a guardar.')
  }
  return [...history, { ...next, recordedAt: new Date().toISOString(), author: changes.medicalAuthor || 'Entrenador' }]
}
