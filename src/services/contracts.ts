import type { ContractConsent, Student, TermsRequest, TermsVersion } from '@/types'
import { storage } from './storage'
import { isStudentsApiMode } from './students'
import { httpClient } from './api/httpClient'

interface TermsState {
  documents: TermsVersion[]
  requests: TermsRequest[]
  mailReady: boolean
}
interface Preview {
  document: TermsVersion
  name: string
  expires: string
}
export type RequestAction = 'link' | 'renew' | 'send'
const key = 'inverfit_terms_requests_v1'
const localRequests = () => storage.get<TermsRequest[]>(key, [])
const localDocuments = () => {
  const docs = storage.getTerms()
  return docs.map((doc,i) => ({...doc, number:doc.number ?? docs.length-i}))
}
const localCurrent = () => localDocuments().find(t => t.isCurrent) || localDocuments()[0]
const expired = 'El enlace venció, ya se utilizó o corresponde a otra versión. Solicita uno nuevo en INVERFIT.'

export function contractFor(st: Student, doc: TermsVersion, requests: TermsRequest[]): ContractConsent {
  const request = requests.find(r => r.studentId === st.id && r.version === doc.version)
  const o = st.onboarding
  const original = o?.consentAccepted && o.digitalSignature &&
    ((doc.number ?? 1) === 1 || (o.termsVersion === doc.version && Date.parse(st.createdAt) >= Math.floor(Date.parse(doc.effectiveDate)/1000)*1000))
  const signed = !!(request?.signedAt || original)
  const date = request?.signedAt || (original && o?.consentTimestamp)
  return {
    id: 'cnt-' + st.id, studentId: st.id, studentName: st.fullName,
    status: signed ? 'Aceptado' : 'Pendiente', documentType: 'Términos y condiciones',
    termsVersion: doc.version, signedCopyAvailable: signed, request,
    date: date ? date.split('T')[0] : 'Por firmar'
  }
}

function resolveLocal(token: string) {
  const requests = localRequests()
  const document = localCurrent()
  const row = requests.find(r => token && r.token === token && r.version === document.version)
  const student = storage.getStudents().find(st => st.id === row?.studentId)
  if (!row || !student || row.signedAt || Date.parse(row.expires) <= Date.now()) throw new Error(expired)
  return { requests, document, row, student }
}

export const contractService = {
  async state(): Promise<TermsState> {
    if (isStudentsApiMode()) {
      const state = await httpClient.get<TermsState>('terms/state')
      state.documents.forEach((d,i) => { d.isCurrent = i === 0 })
      return state
    }
    return { documents: localDocuments(), requests: localRequests(), mailReady: false }
  },
  async getCurrentTerms() {
    return isStudentsApiMode() ? httpClient.get<TermsVersion>('terms/current') : localCurrent()
  },
  async publish(version: string,title: string,content: string,previous: string,secret: string) {
    if (isStudentsApiMode()) return httpClient.post<TermsVersion>('terms/publish',{version,title,content,previous},secret)
    const docs = storage.getTerms()
    if (previous !== localCurrent().version) throw new Error('La versión vigente cambió. Actualiza la página.')
    if (docs.some(doc => doc.version.toLowerCase() === version.toLowerCase())) throw new Error('Indica una versión nueva.')
    const doc = { version,title,content,number:docs.length+1,isCurrent:true,effectiveDate:new Date().toISOString() }
    storage.setTerms([doc,...docs.map(t => ({...t,isCurrent:false}))])
    return doc
  },
  async issue(studentId: string, version: string, action: RequestAction, secret: string) {
    if (isStudentsApiMode()) return httpClient.post<{token:string,expires:string,mailReady:boolean}>('terms/request',{studentId,version,action},secret)
    const requests = localRequests()
    const found = requests.find(r => r.studentId === studentId && r.version === version)
    if (localCurrent().version !== version || found?.signedAt) throw new Error(expired)
    if (found?.token && action !== 'renew' && Date.parse(found.expires) > Date.now()) return { token: found.token, expires:found.expires, mailReady:false }
    const token = crypto.randomUUID()
    const expires = new Date(Date.now()+7*86400000).toISOString()
    storage.set(key,[...requests.filter(r=>r!==found),{studentId,version,token,expires,delivery:'idle',sent:false,reminders:0}])
    return { token, expires, mailReady:false }
  },
  async history(studentId:string,secret:string,coach = false) {
    if (isStudentsApiMode()) return httpClient.post<TermsRequest[]>(coach ? 'terms/read-history' : 'terms/history',{studentId},coach ? undefined : secret)
    return localRequests().filter(r => r.studentId === studentId && r.signedAt)
  },
  async preview(token:string):Promise<Preview> {
    if (isStudentsApiMode()) return httpClient.post<Preview>('terms/preview',{token})
    const {document,student,row}=resolveLocal(token)
    return {document,name:student.fullName,expires:row.expires}
  },
  async sign(token:string,signature:string,accepted:boolean) {
    if (isStudentsApiMode()) return httpClient.post('terms/sign',{token,signature,accepted})
    const {requests,row}=resolveLocal(token)
    if (!accepted || !signature) throw new Error('Falta aceptar o firmar.')
    row.signedAt = new Date().toISOString()
    row.signature = signature
    delete row.token
    storage.set(key,requests)
  }
}
