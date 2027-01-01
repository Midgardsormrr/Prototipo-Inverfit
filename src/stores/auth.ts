import { defineStore } from 'pinia'
import { ref } from 'vue'
import { httpClient, HttpClientError } from '@/services/api/httpClient'

export interface AuthUser { id:string; name:string; email:string; role:string; avatarLetter:string; permissions?: string[] }
export const useAuthStore = defineStore('auth', () => {
  const user = ref<AuthUser | null>(null)
  const isAuthenticated = ref(false)
  const authError = ref<string | null>(null)
  function accessChanged(previous: AuthUser | null, current: AuthUser | null) {
    if (!previous || previous.role !== 'Coach') return
    const before = [...(previous.permissions || [])].sort().join(',')
    const after = [...(current?.permissions || [])].sort().join(',')
    if (!current || previous.id !== current.id || previous.role !== current.role || before !== after) {
      window.dispatchEvent(new Event('inverfit:access-changed'))
    }
  }
  function can(section: string): boolean {
    return user.value?.role === 'Administrador' || !!user.value?.permissions?.includes(section)
  }
  function home(): string {
    if (user.value?.role === 'Administrador') return '/inicio'
    for (const [permission, path] of [['agenda','/agenda'],['alumnos','/alumnos'],['evaluaciones','/evaluaciones'],['contratos','/contratos']]) {
      if (permission && path && can(permission)) return path
    }
    return '/sin-acceso'
  }
  async function restore(): Promise<boolean> {
    const previous = user.value
    try {
      user.value = await httpClient.get<AuthUser>('auth/session')
      isAuthenticated.value = true
      accessChanged(previous, user.value)
      return true
    } catch (err) {
      if (err instanceof HttpClientError && err.statusCode === 401) {
        user.value = null
        isAuthenticated.value = false
        accessChanged(previous, null)
        return false
      }
      throw err
    }
  }
  async function login(email:string,password:string):Promise<boolean> {
    authError.value = null
    try { user.value = await httpClient.post<AuthUser>('auth/login',{email,password}); isAuthenticated.value=true; return true }
    catch (err) { user.value=null; isAuthenticated.value=false; authError.value=err instanceof Error ? err.message : 'No se pudo iniciar sesión'; return false }
  }
  async function logout() {
    try { await httpClient.post('auth/logout') } finally {
      const { useGymStore } = await import('@/stores/gym')
      useGymStore().$dispose()
      user.value=null
      isAuthenticated.value=false
    }
  }
  return {user,isAuthenticated,authError,login,logout,restore,can,home}
})
