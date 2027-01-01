import { httpClient } from './api/httpClient'
import { isStudentsApiMode } from './students'
import type { CreateStudentDTO } from '@/types'

const unavailable = 'Para generar enlaces individuales debes conectar la aplicación a la API.'
export const onboardingService = {
  async issue(): Promise<string> {
    if (!isStudentsApiMode()) throw new Error(unavailable)
    const secret = window.prompt('Introduce la clave de administración de INVERFIT para generar el enlace.')
    if (!secret) throw new Error('No se generó el enlace.')
    const result = await httpClient.post<{token:string}>('students/onboarding/issue', {}, secret)
    return `${window.location.origin}/registro-alumno#${result.token}`
  },
  async preview(token: string): Promise<void> {
    if (!isStudentsApiMode()) throw new Error(unavailable)
    await httpClient.post('students/onboarding/preview', { token })
  },
  async complete(token: string, student: CreateStudentDTO): Promise<void> {
    await httpClient.post('students/onboarding/complete', { token, student })
  }
}
