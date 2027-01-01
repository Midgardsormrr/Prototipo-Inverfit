<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { FileText, PenLine, RefreshCw } from 'lucide-vue-next'
import { useGymStore } from '@/stores/gym'
import { useAuthStore } from '@/stores/auth'
import ManageTermsModal from '@/components/modals/ManageTermsModal.vue'
import { contractService, type RequestAction } from '@/services/contracts'
import { isStudentsApiMode } from '@/services/students'
import type { ContractConsent, TermsRequest } from '@/types'

const gym = useGymStore()
const auth = useAuthStore()
const print = () => window.print()
const api = isStudentsApiMode()
const secret = ref('')
const managing = ref(false)
const search = ref(String(useRoute().query.alumno || ''))
const status = ref('')
const selectedId = ref('')
const version = ref('')
const history = ref<TermsRequest[]>([])
const busy = ref(false)
const fallback = ref('')
const active = computed(() => gym.terms.find(d => d.isCurrent))
const selected = computed(() => gym.contracts.find(c=>c.studentId===selectedId.value))
const student = computed(() => gym.students.find(s=>s.id===selectedId.value))
const document = computed(() => gym.terms.find(d=>d.version===version.value))
const signature = computed(() => {
  const signed = history.value.find(r=>r.version===version.value)
  if (signed) return { image:signed.signature, date:signed.signedAt }
  const o = student.value?.onboarding
  if (o?.consentAccepted && o.digitalSignature && (o.termsVersion===version.value ||
      (document.value?.number===1 && !gym.terms.some(d=>d.version===o.termsVersion)))) {
    return {image:o.digitalSignature,date:o.consentTimestamp}
  }
  return null
})
const filtered = computed(() => {
  const q = (search.value || gym.globalSearch).trim().toLowerCase()
  return gym.contracts.filter(c => (!status.value || c.status===status.value) &&
    (!q || c.studentName.toLowerCase().includes(q) || c.studentId===q))
})
const notified = computed(() => gym.contracts.filter(c=>c.request?.sent).length)
const acceptedPercent = computed(() => gym.contracts.length ? Math.round(100*gym.acceptedContractsCount/gym.contracts.length) : 0)
function delivery(c:ContractConsent) {
  const r = c.request
  if (!api) return 'Modo demo'
  if (!gym.mailReady) return 'Correo sin configurar'
  if (!r) return active.value?.number === 1 ? 'Sin envío' : 'Pendiente de envío'
  return { sent:'Correo enviado', failed:'Error de envío', queued:'En cola', invalid_email:'Revisar correo',idle:'Sin envío' }[r.delivery]
}
function showError(e:unknown) {
  gym.showToast(e instanceof Error ? e.message : 'No se pudo completar la operación.', 'error')
}
function adminReady() {
  if (!api || secret.value) return true
  gym.showToast('Introduce la clave de administración de términos.', 'warning')
  return false
}
async function view(c:ContractConsent) {
  const coach = auth.user?.role === 'Coach'
  if (!coach && !adminReady()) return
  try {
    history.value = await contractService.history(c.studentId,secret.value,coach)
    version.value = c.termsVersion
    selectedId.value = c.studentId
  } catch (e) { showError(e) }
}
async function issue(c:ContractConsent,action:RequestAction,presential=false) {
  if (busy.value || !adminReady()) return
  if (action==='renew' && !confirm('¿Invalidar el enlace anterior y copiar uno nuevo por siete días?')) return
  busy.value = true
  fallback.value = ''
  const tab = presential ? window.open('about:blank','_blank') : null
  if (tab) tab.opener = null
  try {
    const result = await contractService.issue(c.studentId,c.termsVersion,action,secret.value)
    const url = window.location.origin+'/firmar-terminos#'+result.token
    if (action==='send') {
      if (result.mailReady) gym.showToast('Correo en cola para '+c.studentName+'.', 'success')
      else gym.showToast('El envío de correos no está configurado.', 'warning')
    } else if (tab) {
      tab.location.replace(url)
    } else {
      try {
        await navigator.clipboard.writeText(url)
        gym.showToast('Enlace copiado. Vence el '+new Date(result.expires).toLocaleString('es-CL')+'.', 'success')
      } catch { fallback.value = url }
    }
    await gym.refreshTerms()
  } catch(e) { tab?.close(); showError(e) }
  finally {busy.value=false}
}
let timer:number
onMounted(() => {
  gym.loadStudents().catch(showError)
  timer = window.setInterval(()=> {
    if (!window.document.hidden && api) gym.refreshTerms().catch(()=>{})
  },15000)
})
onUnmounted(()=>window.clearInterval(timer))
</script>

<template>
  <div class="space-y-5 max-w-[1150px] mx-auto pb-10">
    <header class="flex justify-between flex-wrap gap-4 items-center">
      <div><h1 class="text-[26px] font-bold">Contratos</h1><p class="text-sm text-stone-500">Términos vigentes, avisos y firmas de los alumnos.</p></div>
      <button v-if="auth.user?.role === 'Administrador'" class="primary" @click="adminReady() && (managing=true)" :disabled="!active"><FileText class="size-4"/>Gestionar términos</button>
    </header>
    <div class="grid grid-cols-2 lg:grid-cols-4 gap-3">
      <div class="panel"><span>Versión vigente</span><strong>{{ active?.version || '—' }}</strong></div>
      <div class="panel"><span>Firmas vigentes</span><strong>{{ gym.acceptedContractsCount }} · {{ acceptedPercent }} %</strong></div>
      <div class="panel"><span>Pendientes de firma</span><strong class="text-amber-700">{{ gym.pendingContractsCount }}</strong></div>
      <div class="panel"><span>Alumnos notificados por correo</span><strong>{{ notified }} / {{ gym.contracts.length }}</strong></div>
    </div>
    <div class="panel space-y-3">
      <div v-if="api && auth.user?.role === 'Administrador'" class="flex gap-3 flex-wrap items-center">
        <label for="terms-key" class="font-bold">Clave de administración de términos</label>
        <input id="terms-key" v-model="secret" type="password" autocomplete="off" placeholder="Solo para esta pantalla"/>
      </div>
      <p v-if="!gym.mailReady && auth.user?.role === 'Administrador'" class="text-amber-800">{{ api ? 'El servidor no tiene configurado el envío de correos. Puedes solicitar firmas presenciales o compartir enlaces.' : 'Modo demo. Los enlaces funcionan en este navegador y no se envían correos.' }}</p>
      <details>
        <summary class="cursor-pointer font-bold">Historial de términos · {{ gym.terms.length }} versiones</summary>
        <details v-for="doc in gym.terms" :key="doc.version" class="mt-3 p-3 bg-stone-50 rounded">
          <summary class="cursor-pointer">{{ doc.version }} · {{ doc.title }} {{ doc.isCurrent ? ' · Vigente' : '' }}</summary>
          <p class="whitespace-pre-wrap leading-relaxed mt-4">{{ doc.content }}</p>
        </details>
      </details>
    </div>
    <div class="panel flex flex-wrap gap-3 items-center">
      <input v-model="search" type="search" class="grow" placeholder="Buscar alumno" aria-label="Buscar alumno"/>
      <select v-model="status" aria-label="Estado"><option value="">Todos los estados</option><option value="Aceptado">Firmado</option><option value="Pendiente">Pendiente</option></select>
      <button class="action" @click="gym.refreshTerms().catch(showError)"><RefreshCw class="size-4"/>Actualizar</button>
    </div>
    <div v-if="fallback" class="panel">Copia el enlace personal <input class="w-full" readonly :value="fallback" @focus="($event.target as HTMLInputElement).select()"/></div>
    <div class="overflow-x-auto rounded-xl border border-stone-200 bg-white">
      <table class="text-left w-full text-xs">
        <thead class="bg-[#232321] text-white"><tr><th>Alumno</th><th>Estado</th><th>Notificaciones</th><th class="text-right">Acciones</th></tr></thead>
        <tbody class="divide-y divide-stone-200">
          <tr v-for="c in filtered" :key="c.id" class="hover:bg-stone-50">
            <td><router-link v-if="auth.can('alumnos')" class="font-bold text-sm hover:underline" :to="'/alumnos/'+c.studentId">{{ c.studentName }}</router-link><span v-else class="font-bold text-sm">{{ c.studentName }}</span><p class="mt-1 text-stone-500">{{ gym.students.find(st=>st.id===c.studentId)?.email }}</p></td>
            <td><span class="font-semibold px-2 py-1 rounded whitespace-nowrap" :class="c.status==='Aceptado'?'bg-green-50 text-green-800':'bg-amber-50 text-amber-800'">{{ c.status==='Aceptado' ? 'Firmado' : 'Pendiente' }}</span>
              <p class="mt-2 text-stone-500">{{ c.termsVersion }} · {{ c.date }}</p></td>
            <td>{{ delivery(c) }}<p class="mt-1 text-stone-500">{{ c.request?.reminders || 0 }} / 3 recordatorios</p></td>
            <td><div class="flex flex-wrap gap-1.5 justify-end min-w-[265px]">
              <template v-if="c.status==='Pendiente' && auth.user?.role === 'Administrador'">
                <button class="action" @click="issue(c,'link',true)"><PenLine class="size-3"/>Firmar presencialmente</button>
                <button class="action" @click="issue(c,'link')">Copiar enlace</button>
                <button v-if="c.request" class="action" @click="issue(c,'renew')">Regenerar</button>
                <button v-if="api" class="action" :disabled="!gym.mailReady || busy" @click="issue(c,'send')">{{ c.request?.sent ? 'Reenviar correo' : 'Enviar correo' }}</button>
              </template>
              <button class="action" @click="view(c)">Ver documento</button>
            </div></td>
          </tr>
          <tr v-if="!filtered.length"><td colspan="4" class="text-center text-stone-500">{{ active ? 'No hay alumnos para mostrar.' : 'No se pudieron cargar los términos.' }}</td></tr>
        </tbody>
      </table>
    </div>
    <ManageTermsModal :open="managing" :secret="secret" @close="managing=false"/>
    <div v-if="selected && document" class="fixed inset-0 z-50 bg-black/50 p-4 flex justify-center items-center" @click.self="selectedId=''">
      <section class="panel max-w-2xl w-full max-h-[90vh] overflow-y-auto space-y-4">
        <div class="flex justify-between items-center gap-3"><h2 class="font-bold text-lg">{{ selected.studentName }}</h2><button class="action" @click="selectedId=''">Cerrar</button></div>
        <select v-model="version" aria-label="Versión del documento"><option v-for="d in gym.terms" :key="d.version" :value="d.version">{{ d.version }} {{ d.isCurrent ? ' · Vigente' : '' }}</option></select>
        <h3 class="font-bold">{{ document.title }}</h3>
        <article class="whitespace-pre-wrap leading-relaxed">{{ document.content }}</article>
        <div v-if="signature" class="border border-[#CEA746] p-3 rounded">
          <p>Firmado · {{ signature.date }}</p><img :src="signature.image" class="max-h-28" alt="Firma del alumno"/>
        </div>
        <p v-else>Sin firma para esta versión.</p>
        <button class="action" @click="print()">Imprimir / PDF</button>
      </section>
    </div>
  </div>
</template>

<style scoped>
.panel{background:white;border:1px solid #e2dfd8;border-radius:10px;padding:18px;font-size:13px}
.panel>span{color:#656567;font-size:12px}
.panel>strong{display:block;font-size:21px;line-height:1.3;margin-top:7px;overflow-wrap:anywhere}
.action,.primary{display:inline-flex;align-items:center;gap:6px;cursor:pointer;border-radius:6px;font-weight:600}
.action{border:1px solid #dcd8cf;padding:7px 9px;background:white}
.action:hover{border-color:#cea746}
.primary{padding:12px 20px;background:#cea746;font-size:14px}
button:disabled{opacity:.5;cursor:default}
input,select{padding:9px 12px;border-radius:6px;background:#faf9f6;border:1px solid #dcd8cf;max-width:100%}
th,td{padding:15px}
</style>
