export type DocumentType = 'Términos y condiciones' | 'Consentimiento informado' | 'Contrato de servicios' | 'Consentimiento informado y reglamento'
export type ContractStatus = 'Aceptado' | 'Pendiente'

export interface ContractConsent {
  request?: TermsRequest
  id: string
  studentId: string
  studentName: string
  documentType: DocumentType
  status: ContractStatus
  date: string
  termsVersion: string
  signedCopyAvailable: boolean
  notes?: string
}

export interface TermsVersion {
  number?: number
  version: string
  title: string
  effectiveDate: string
  content: string
  isCurrent: boolean
}

export interface TermsRequest {
  studentId: string
  version: string
  token?: string
  expires: string
  signedAt?: string
  signature?: string
  delivery: 'idle' | 'queued' | 'sent' | 'failed' | 'invalid_email'
  reminders: number
  sent: boolean
}
