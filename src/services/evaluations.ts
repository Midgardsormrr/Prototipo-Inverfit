import { storage } from './storage'
import { isStudentsApiMode } from './students'
import { httpClient } from './api/httpClient'
import type { Evaluation, CreateEvaluationDTO } from '@/types'

export function chronological(a: Evaluation, b: Evaluation) {
  return a.date.localeCompare(b.date) || a.createdAt.localeCompare(b.createdAt) || a.id.localeCompare(b.id)
}

function appendVersion(previous: Evaluation | undefined, next: Evaluation): Evaluation {
  if (!previous) return next
  const { history = [], ...snapshot } = previous
  return { ...next, history: [...history, snapshot] }
}

async function getAll(): Promise<Evaluation[]> {
  const local = storage.getEvaluations()
  if (!isStudentsApiMode()) return local
  const versions = await httpClient.get<Evaluation[]>('students/evaluations')
  const latest = new Map<string, Evaluation>()
  for (const ev of versions.sort((a,b) => a.version! - b.version!)) {
    const key = ev.studentId + ':' + ev.id
    latest.set(key, appendVersion(latest.get(key), ev))
  }
  // Legacy browser records stay local until explicitly corrected.
  for (const ev of local) {
    const key = ev.studentId + ':' + ev.id
    if (!latest.has(key)) latest.set(key, ev)
  }
  return [...latest.values()]
}

async function persist(ev: Evaluation, previous?: Evaluation): Promise<Evaluation> {
  if (isStudentsApiMode()) {
    const endpoint = `students/${encodeURIComponent(ev.studentId)}/evaluations`
    if (previous && !previous.version) {
      await httpClient.post(endpoint, { ...previous, version: 1 })
    }
    return appendVersion(previous, await httpClient.post<Evaluation>(endpoint, ev))
  }
  const list = storage.getEvaluations()
  const match = (row: Evaluation) => row.id === ev.id && row.studentId === ev.studentId
  const current = list.find(match)
  if (previous && (!current || (current.version ?? 1) !== (previous.version ?? 1))) {
    throw new Error('La evaluación cambió. Recarga antes de corregirla.')
  }
  const saved = appendVersion(previous, ev)
  storage.setEvaluations([saved, ...list.filter(row => !match(row) && !(row.studentId === ev.studentId && row.status === 'Pendiente'))])
  return saved
}

export const evaluationService = {
  getAll,
  async create(dto: CreateEvaluationDTO) {
    const now = new Date().toISOString()
    return persist({ ...dto, id: 'eval-' + crypto.randomUUID(), studentName: dto.studentName || 'Alumno',
      createdAt: now, recordedAt: now, status: 'Registrada', version: 1 })
  },
  async update(previous: Evaluation, updates: Partial<Evaluation>) {
    const { history: _, ...base } = previous
    return persist({ ...base, ...updates, id: previous.id, studentId: previous.studentId,
      recordedAt: new Date().toISOString(), version: (previous.version ?? 1) + 1 }, previous)
  }
}
