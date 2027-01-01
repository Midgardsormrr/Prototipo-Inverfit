import { createRouter, createWebHistory } from 'vue-router'
import InicioView from '@/views/InicioView.vue'
import { useAuthStore } from '@/stores/auth'

const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/',
      redirect: '/inicio'
    },
    {
      path: '/inicio',
      name: 'inicio',
      component: InicioView,
      meta: { title: 'Inicio — Panel del entrenador', admin: true }
    },
    {
      path: '/agenda',
      name: 'agenda',
      component: () => import('@/views/AgendaView.vue'),
      meta: { title: 'Agenda semanal', permission: 'agenda' }
    },
    {
      path: '/alumnos',
      name: 'alumnos',
      component: () => import('@/views/AlumnosView.vue'),
      meta: { title: 'Alumnos', permission: 'alumnos' }
    },
    {
      path: '/alumnos/:id',
      name: 'alumno-detalle',
      component: () => import('@/views/FichaAlumnoView.vue'),
      meta: { title: 'Ficha del alumno', permission: 'alumnos' },
      props: true
    },
    {
      path: '/membresias-pagos',
      name: 'membresias-pagos',
      component: () => import('@/views/MembresiasPagosView.vue'),
      meta: { title: 'Membresías y pagos', admin: true }
    },
    {
      path: '/evaluaciones',
      name: 'evaluaciones',
      component: () => import('@/views/EvaluacionesView.vue'),
      meta: { title: 'Evaluaciones', permission: 'evaluaciones' }
    },
    {
      path: '/contratos',
      name: 'contratos',
      component: () => import('@/views/ContratosView.vue'),
      meta: { title: 'Contratos y consentimientos', permission: 'contratos' }
    },
    {
      path: '/usuarios',
      name: 'usuarios',
      component: () => import('@/views/UsersView.vue'),
      meta: { title: 'Administrar coaches', admin: true }
    },
    {
      path: '/sin-acceso',
      component: () => import('@/views/NoAccessView.vue'),
      meta: { title: 'Acceso a la plataforma' }
    },
    {
      path: '/firmar-terminos',
      name: 'firmar-terminos',
      component: () => import('@/views/TermsSignatureView.vue'),
      meta: { title: 'Firmar términos', public: true }
    },
    {
      path: '/registro-alumno',
      name: 'registro-alumno',
      component: () => import('@/views/PublicOnboardingView.vue'),
      meta: { title: 'Ficha de Ingreso y Consentimiento', public: true }
    },
    {
      path: '/login',
      name: 'login',
      component: () => import('@/views/LoginView.vue'),
      meta: { title: 'Acceso Coach Pablo', public: true }
    },
    {
      path: '/:pathMatch(.*)*',
      redirect: '/inicio'
    }
  ]
})

router.beforeEach(async to => {
  if (to.meta?.title) document.title = `${to.meta.title} | INVERFIT`
  if (to.meta?.public && to.path !== '/login') return true
  const auth = useAuthStore()
  let isAuth = false
  try { isAuth = await auth.restore() } catch { isAuth = false }
  if (to.path === '/login' && isAuth) return auth.home()
  if (!to.meta?.public && !isAuth) return { path: '/login', query: to.path !== '/inicio' ? { redirect: to.fullPath } : undefined }
  const coachApiReady = import.meta.env.VITE_STUDENTS_DATA_SOURCE === 'api'
    && import.meta.env.VITE_PAYMENTS_DATA_SOURCE === 'api'
    && import.meta.env.VITE_SCHEDULE_DATA_SOURCE === 'api'
  if (isAuth && auth.user?.role === 'Coach' && !coachApiReady && to.path !== '/sin-acceso') return '/sin-acceso'
  if (isAuth && to.meta.admin && auth.user?.role !== 'Administrador') return auth.home()
  if (isAuth && typeof to.meta.permission === 'string' && !auth.can(to.meta.permission)) return auth.home()
  return true
})

export default router
