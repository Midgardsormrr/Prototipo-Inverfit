<script setup lang="ts">
import { ref, computed, watch, onMounted } from 'vue'
import { useGymStore } from '@/stores/gym'
import { studentService } from '@/services/students'
import { Send, Edit, AlertCircle, ArrowLeft, Loader2, RefreshCw, AlertTriangle, Check, ShieldCheck, Heart, Activity, FileCheck2 } from 'lucide-vue-next'
import SimulatedActionModal from '@/components/modals/SimulatedActionModal.vue'
import RegisterPaymentModal from '@/components/modals/RegisterPaymentModal.vue'
import { questions, medicalVersions, clinicalFields } from '@/services/medical'
import { useAuthStore } from '@/stores/auth'
import MedicalHistory from '@/components/evaluations/MedicalHistory.vue'
import StudentProgress from '@/components/evaluations/StudentProgress.vue'
import { chronological } from '@/services/evaluations'
import PabloEvaluationWorkbook from '@/components/evaluations/PabloEvaluationWorkbook.vue'
import type { Student, FrequencyType, StudentStatus } from '@/types'

const props = defineProps<{
  id: string
}>()

const gymStore = useGymStore()

const auth = useAuthStore()
const clinical = ref(clinicalFields())
const targetEvaluation = ref('')
function openEvaluation(id: string) {
  targetEvaluation.value = id
  currentTab.value = 'evaluaciones'
}
const currentTab = ref<'evolucion' | 'resumen' | 'datos' | 'pagos' | 'evaluaciones' | 'contrato'>('resumen')
const isEditing = ref(false)
const isSaving = ref(false)
const saveError = ref<string | null>(null)

// Direct student ref to ensure reliable fetch even if gymStore.students isn't initialized
const localStudent = ref<Student | null>(null)
const loadingStudent = ref(true)
const loadError = ref<string | null>(null)

// Modals
const showLinkModal = ref(false)
const showPaymentModal = ref(false)
const generatedLink = ref('')

// Computed student looks first at localStudent, then falls back to gymStore.students
const student = computed<Student | null>(() => {
  if (localStudent.value && localStudent.value.id === props.id) {
    return localStudent.value
  }
  const inStore = gymStore.students.find(item => item.id === props.id)
  return inStore || null
})

// En modo API, la agenda es la fuente de verdad de los horarios asignados
const studentAssignedSchedule = computed(() => {
  if (!student.value) return 'Por definir'
  const blocks = gymStore.schedule.filter(b => b.studentIds.includes(student.value!.id))
  if (blocks.length > 0) {
    const dayOrder = ['Lun', 'Mar', 'Mié', 'Jue', 'Vie', 'Sáb', 'Dom']
    return blocks
      .slice()
      .sort((a, b) => dayOrder.indexOf(a.day) - dayOrder.indexOf(b.day))
      .map(b => `${b.day} ${b.startTime}`)
      .join(', ')
  }
  return student.value.fixedSchedule || 'Días y horas por confirmar'
})

async function fetchStudentData() {
  loadingStudent.value = true
  loadError.value = null
  try {
    const cached = gymStore.students.find(s => s.id === props.id)
    if (cached) {
      localStudent.value = cached
    }
    const fresh = await studentService.getById(props.id)
    localStudent.value = fresh
  } catch (err: unknown) {
    if (!localStudent.value) {
      const msg = err instanceof Error ? err.message : 'No se pudo cargar la información del alumno'
      loadError.value = msg
    }
  } finally {
    loadingStudent.value = false
  }
}

function onEvaluationSaved(ev: { id: string }) {
  targetEvaluation.value = ev.id
}

onMounted(() => {
  fetchStudentData()
  if (auth.user?.role === 'Administrador' && gymStore.isPaymentsApiMode()) {
    gymStore.loadPayments()
  }
})

watch(() => props.id, () => {
  targetEvaluation.value = ''
  currentTab.value = 'resumen'
  isEditing.value = false
  fetchStudentData()
})

// Edit form model
const editForm = ref({
  fullName: '',
  planName: '',
  frequency: '2 veces/sem.' as FrequencyType,
  membershipStatus: 'Activo' as StudentStatus,
  fixedSchedule: '',
  membershipStartDate: '',
  membershipDueDate: '',
  phone: '',
  email: '',
  emergencyContact: '',
  healthConditions: '',
  notes: ''
})

function resetEditForm(s: Student | null) {
  if (s) {
    clinical.value = clinicalFields(medicalVersions(s).at(-1))
    editForm.value = {
      fullName: s.fullName,
      planName: s.planName,
      frequency: s.frequency,
      membershipStatus: s.membershipStatus,
      fixedSchedule: s.fixedSchedule,
      membershipStartDate: s.membershipStartDate,
      membershipDueDate: s.membershipDueDate,
      phone: s.phone,
      email: s.email,
      emergencyContact: s.emergencyContact || '',
      healthConditions: s.healthConditions || '',
      notes: s.notes || ''
    }
  }
}
watch(student, resetEditForm, { immediate: true })
watch(isEditing, editing => {
  if (!editing) resetEditForm(student.value)
})

const studentPayments = computed(() => {
  if (!student.value) return []
  return gymStore.payments.filter(p => p.studentId === student.value!.id)
})

const studentEvaluations = computed(() => {
  if (!student.value) return []
  return gymStore.evaluations.filter(e => e.studentId === student.value!.id && e.status === 'Registrada').sort(chronological).reverse()
})

const studentContract = computed(() => {
  if (!student.value) return null
  return gymStore.contracts.find(c => c.studentId === student.value!.id) || null
})

async function handleSaveEdit() {
  if (!student.value) return
  isSaving.value = true
  saveError.value = null
  try {
    const updated = await gymStore.updateStudent(student.value.id, {
      fullName: editForm.value.fullName,
      planName: editForm.value.planName,
      frequency: editForm.value.frequency,
      membershipStatus: editForm.value.membershipStatus,
      fixedSchedule: editForm.value.fixedSchedule,
      membershipStartDate: editForm.value.membershipStartDate,
      membershipDueDate: editForm.value.membershipDueDate,
      phone: editForm.value.phone,
      email: editForm.value.email,
      emergencyContact: editForm.value.emergencyContact,
      clinical: clinical.value,
      medicalAuthor: auth.user?.name || 'Entrenador',
      expectedMedicalCount: student.value.medicalHistory?.length || 0,
      healthConditions: editForm.value.healthConditions,
      notes: editForm.value.notes
    })
    localStudent.value = updated
    isEditing.value = false
  } catch (err: unknown) {
    saveError.value = err instanceof Error ? err.message : 'Error al guardar los cambios'
  } finally {
    isSaving.value = false
  }
}

async function handleSendPaymentLink() {
  if (!student.value) return
  const res = await gymStore.simulatePaymentLink(student.value.id)
  generatedLink.value = res.link
  showLinkModal.value = true
}

</script>

<template>
  <!-- Loading state -->
  <div v-if="loadingStudent && !student" class="flex flex-col items-center justify-center py-24 text-[#6B6D74] space-y-3">
    <Loader2 class="w-8 h-8 animate-spin text-[#CEA746]" />
    <p class="text-sm font-medium">Cargando ficha del alumno...</p>
  </div>

  <!-- Error / Not found state -->
  <div v-else-if="!student" class="max-w-[560px] mx-auto text-center py-16 px-6 bg-white rounded-xl border border-[#E2DFD8] shadow-2xs space-y-4 my-8">
    <div class="w-14 h-14 mx-auto rounded-full bg-rose-50 border border-rose-200 flex items-center justify-center text-rose-600">
      <AlertCircle class="w-7 h-7" />
    </div>
    <h2 class="text-xl font-bold text-[#232321]">Alumno no encontrado</h2>
    <p class="text-sm text-[#6B6D74]">
      {{ loadError || 'No se encontró ningún alumno con el identificador solicitado o fue archivado.' }}
    </p>
    <div class="pt-2 flex items-center justify-center gap-3">
      <button
        @click="fetchStudentData"
        class="px-4 py-2 bg-white border border-[#DCD8CF] hover:bg-[#FAF9F6] text-[#232321] rounded-md text-sm font-semibold transition-colors flex items-center gap-1.5 cursor-pointer shadow-2xs"
      >
        <RefreshCw class="w-4 h-4 text-[#8C6B1B]" />
        Reintentar
      </button>
      <router-link
        to="/alumnos"
        class="px-4 py-2 bg-[#CEA746] hover:bg-[#BA923B] text-[#0B0B0D] rounded-md text-sm font-bold transition-all flex items-center gap-1.5 shadow-xs"
      >
        <ArrowLeft class="w-4 h-4" />
        Volver a Alumnos
      </router-link>
    </div>
  </div>

  <div v-else class="space-y-6 max-w-[1100px] mx-auto pb-10">
    <!-- Save error alert if any -->
    <div v-if="saveError" class="p-3 bg-rose-50 border border-rose-200 text-rose-800 rounded-md text-sm flex items-center justify-between">
      <span>{{ saveError }}</span>
      <button @click="saveError = null" class="text-rose-600 hover:text-rose-900 font-bold ml-2 cursor-pointer">✕</button>
    </div>
    <!-- Header matching wireframe 04 -->
    <div class="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
      <div>
        <h1 class="text-[26px] font-bold text-[#232321] tracking-tight">Ficha del alumno</h1>
        <div class="flex items-center gap-2 text-[14px] text-[#6B6D74] mt-0.5">
          <router-link to="/alumnos" class="hover:underline text-[#8C6B1B] font-medium">Alumnos</router-link>
          <span>/</span>
          <span class="text-[#232321] font-bold">Perfil</span>
        </div>
      </div>

      <button
        @click="currentTab = 'datos'; isEditing = !isEditing"
        class="h-[38px] px-4 bg-white border border-[#DCD8CF] hover:bg-[#FAF9F6] text-[#232321] rounded-[6px] text-[13px] font-semibold transition-colors flex items-center justify-center gap-1.5 self-start sm:self-auto cursor-pointer shadow-2xs"
      >
        <Edit class="w-4 h-4 text-[#8C6B1B]" />
        {{ isEditing ? 'Ver perfil' : 'Editar información' }}
      </button>
    </div>

    <!-- Student Hero Profile Card matching wireframe 04 -->
    <div class="bg-white rounded-[10px] border border-[#E2DFD8] p-6 shadow-2xs flex flex-col md:flex-row md:items-center justify-between gap-6">
      <div class="flex items-center gap-4">
        <!-- Avatar circle matching wireframe: [x=300, y=214] 'A' with brand styling -->
        <div class="w-[56px] h-[56px] rounded-full bg-[#232321] border border-[#CEA746]/50 flex items-center justify-center text-[22px] font-bold text-[#CEA746] shadow-xs">
          {{ student.fullName.charAt(0) }}
        </div>

        <div>
          <h2 class="text-[19px] font-bold text-[#232321] leading-tight">
            {{ student.fullName }}
          </h2>
          <p class="text-[13px] text-[#6B6D74] mt-1">
            Membresía: <strong class="text-[#232321]">Plan {{ student.frequency }}</strong>
          </p>
          <div class="mt-2 flex items-center gap-2">
            <span
              class="px-2.5 py-0.5 rounded-[4px] text-[12px] font-semibold"
              :class="student.membershipStatus === 'Activo' ? 'bg-[#E6F4EA] text-[#137333]' : 'bg-[#FEF7E0] text-[#B06000]'"
            >
              {{ student.membershipStatus }}
            </span>
            <span class="text-[12px] text-[#8E9097]">
              · Horario: {{ studentAssignedSchedule }}
            </span>
          </div>
        </div>
      </div>

      <!-- Action: Enviar enlace de pago in Brand Gold -->
      <div v-if="auth.user?.role === 'Administrador'" class="flex flex-wrap items-center gap-3">
        <button
          @click="handleSendPaymentLink"
          class="h-[40px] px-5 bg-[#CEA746] hover:bg-[#BA923B] text-[#0B0B0D] rounded-[6px] text-[14px] font-bold transition-all flex items-center gap-2 cursor-pointer shadow-xs hover:shadow"
        >
          <Send class="w-4 h-4" />
          Enviar enlace de pago
        </button>
      </div>
    </div>

    <!-- Medical & PAR-Q+ Alert Banner -->
    <div
      v-if="student.healthConditions && student.healthConditions !== 'Sin patologías ni lesiones declaradas'"
      class="p-4 bg-[#FEF7E0] border border-[#F0D878] rounded-[10px] text-xs text-[#8C6B1B] flex items-start gap-3 shadow-2xs animate-in fade-in duration-150"
    >
      <AlertTriangle class="w-5 h-5 flex-shrink-0 text-[#B06000] mt-0.5" />
      <div>
        <p class="font-bold text-[#70520F] text-sm flex items-center gap-2">
          Alerta Médica / Antecedentes PAR-Q+ Declarados
          <span class="px-2 py-0.2 bg-[#B06000]/10 text-[#B06000] rounded text-[10px] font-bold uppercase">Atención</span>
        </p>
        <p class="mt-1 text-[#8C6B1B] leading-relaxed font-medium">{{ student.healthConditions }}</p>
      </div>
    </div>

    <!-- Navigation Tabs matching wireframe: Resumen | Datos personales | Pagos | Evaluaciones | Contrato -->
    <div class="border-b border-[#E2DFD8] flex items-center gap-2 overflow-x-auto bg-white px-4 rounded-t-[10px]">
      <button
        @click="currentTab = 'resumen'"
        class="py-3 px-4 text-[13px] font-bold border-b-2 transition-colors cursor-pointer whitespace-nowrap"
        :class="currentTab === 'resumen' ? 'border-[#CEA746] text-[#232321]' : 'border-transparent text-[#6B6D74] hover:text-[#232321]'"
      >
        Resumen
      </button>

      <button
        @click="currentTab = 'datos'"
        class="py-3 px-4 text-[13px] font-bold border-b-2 transition-colors cursor-pointer whitespace-nowrap"
        :class="currentTab === 'datos' ? 'border-[#CEA746] text-[#232321]' : 'border-transparent text-[#6B6D74] hover:text-[#232321]'"
      >
        Datos personales
      </button>

      <button
        v-if="auth.user?.role === 'Administrador'"
        @click="currentTab = 'pagos'"
        class="py-3 px-4 text-[13px] font-bold border-b-2 transition-colors cursor-pointer whitespace-nowrap flex items-center gap-1.5"
        :class="currentTab === 'pagos' ? 'border-[#CEA746] text-[#232321]' : 'border-transparent text-[#6B6D74] hover:text-[#232321]'"
      >
        Pagos
        <span class="px-1.5 py-0.2 rounded-full bg-[#FAF9F6] border border-[#E2DFD8] text-[#232321] text-[10px] font-bold">
          {{ studentPayments.length }}
        </span>
      </button>

      <button
        v-if="auth.can('evaluaciones')"
        @click="openEvaluation('')"
        class="py-3 px-4 text-[13px] font-bold border-b-2 transition-colors cursor-pointer whitespace-nowrap flex items-center gap-1.5"
        :class="currentTab === 'evaluaciones' ? 'border-[#CEA746] text-[#232321]' : 'border-transparent text-[#6B6D74] hover:text-[#232321]'"
      >
        Evaluaciones
        <span class="px-1.5 py-0.2 rounded-full bg-[#FAF9F6] border border-[#E2DFD8] text-[#232321] text-[10px] font-bold">
          {{ studentEvaluations.length }}
        </span>
      </button>

      <button v-if="auth.can('evaluaciones')" @click="currentTab = 'evolucion'" class="py-3 px-4 text-[13px] font-bold border-b-2 cursor-pointer"
        :class="currentTab === 'evolucion' ? 'border-[#CEA746]' : 'border-transparent text-[#6B6D74]'">Evolución</button>
      <button
        v-if="auth.can('contratos')"
        @click="currentTab = 'contrato'"
        class="py-3 px-4 text-[13px] font-bold border-b-2 transition-colors cursor-pointer whitespace-nowrap"
        :class="currentTab === 'contrato' ? 'border-[#CEA746] text-[#232321]' : 'border-transparent text-[#6B6D74] hover:text-[#232321]'"
      >
        Contrato
      </button>
    </div>

    <!-- TAB 1: RESUMEN (Matches wireframe 04 layout with 4 cards) -->
    <div v-if="currentTab === 'resumen'" class="grid grid-cols-1 md:grid-cols-2 gap-6">
      <!-- Card 1: Datos y plan -->
      <div class="bg-white rounded-[10px] border border-[#E2DFD8] p-6 shadow-2xs space-y-4">
        <h3 class="text-[16px] font-bold text-[#232321]">Datos y plan</h3>

        <div class="divide-y divide-[#ECE8E1] text-sm">
          <div class="py-2.5 flex items-center justify-between">
            <span class="text-[12px] text-[#6B6D74]">Frecuencia acordada</span>
            <span class="text-[13px] text-[#232321] font-bold">{{ student.frequency }}</span>
          </div>

          <div class="py-2.5 flex items-center justify-between">
            <span class="text-[12px] text-[#6B6D74]">Horario asignado (Agenda)</span>
            <span class="text-[13px] text-[#232321] font-semibold">{{ studentAssignedSchedule }}</span>
          </div>

          <div class="py-2.5 flex items-center justify-between">
            <span class="text-[12px] text-[#6B6D74]">Teléfono</span>
            <span class="text-[13px] text-[#232321] font-medium">{{ student.phone || 'No registrado' }}</span>
          </div>

          <div class="py-2.5 flex items-center justify-between">
            <span class="text-[12px] text-[#6B6D74]">Correo electrónico</span>
            <span class="text-[13px] text-[#232321] font-medium">{{ student.email || 'No registrado' }}</span>
          </div>
        </div>

        <div class="pt-2">
          <button
            @click="currentTab = 'datos'"
            class="text-[13px] font-bold text-[#8C6B1B] hover:text-[#614910] hover:underline cursor-pointer"
          >
            Editar datos y contacto →
          </button>
        </div>
      </div>

      <!-- Card 2: Contrato y consentimiento -->
      <div v-if="auth.can('contratos')" class="bg-white rounded-[10px] border border-[#E2DFD8] p-6 shadow-2xs space-y-4 flex flex-col justify-between">
        <div>
          <h3 class="text-[16px] font-bold text-[#232321]">Contrato y consentimiento</h3>

          <div class="divide-y divide-[#ECE8E1] text-sm mt-4">
            <div class="py-2.5 flex items-center justify-between">
              <span class="text-[12px] text-[#6B6D74]">Estado de aceptación</span>
              <span
                class="px-2 py-0.5 rounded text-[12px] font-semibold"
                :class="studentContract?.status === 'Aceptado' ? 'bg-[#E6F4EA] text-[#137333]' : 'bg-[#FEF7E0] text-[#B06000]'"
              >
                {{ studentContract?.status || 'Pendiente' }}
              </span>
            </div>

            <div class="py-2.5 flex items-center justify-between">
              <span class="text-[12px] text-[#6B6D74]">Versión de términos</span>
              <span class="text-[13px] text-[#232321] font-semibold">{{ studentContract?.termsVersion || 'v1.0 (2026)' }}</span>
            </div>

            <div class="py-2.5 flex items-center justify-between">
              <span class="text-[12px] text-[#6B6D74]">Documento firmado</span>
              <span class="text-[13px] text-[#232321] font-semibold">
                {{ studentContract?.status === 'Aceptado' ? 'Firma registrada ✓' : 'Pendiente de firma' }}
              </span>
            </div>
          </div>
        </div>

        <div class="pt-2">
          <button
            @click="currentTab = 'contrato'"
            class="h-[36px] px-4 bg-white border border-[#DCD8CF] hover:bg-[#FAF9F6] rounded-[6px] text-[13px] font-semibold text-[#232321] transition-colors cursor-pointer w-full text-center"
          >
            Ver / gestionar contrato
          </button>
        </div>
      </div>

      <!-- Card 3: Últimos pagos -->
      <div v-if="auth.user?.role === 'Administrador'" class="bg-white rounded-[10px] border border-[#E2DFD8] p-6 shadow-2xs space-y-4 flex flex-col justify-between">
        <div>
          <h3 class="text-[16px] font-bold text-[#232321]">Últimos pagos</h3>

          <div v-if="studentPayments.length === 0" class="py-6 text-[13px] text-[#6B6D74]">
            No hay pagos registrados para este alumno.
          </div>

          <div v-else class="divide-y divide-[#ECE8E1] mt-3">
            <div
              v-for="p in studentPayments.slice(0, 3)"
              :key="p.id"
              class="py-2.5 flex items-center justify-between text-xs"
            >
              <div>
                <p class="font-bold text-[#232321]">{{ p.paymentMethod }} · {{ p.dueDate }}</p>
                <p class="text-[#6B6D74] text-[11px]">{{ p.notes || 'Pago de membresía' }}</p>
              </div>
              <span
                class="px-2 py-0.5 rounded text-[11px] font-semibold"
                :class="p.status === 'Pagado' ? 'bg-[#E6F4EA] text-[#137333]' : 'bg-[#FEF7E0] text-[#B06000]'"
              >
                {{ p.status }}
              </span>
            </div>
          </div>
        </div>

        <div class="pt-2 flex items-center gap-3">
          <button
            @click="currentTab = 'pagos'"
            class="h-[36px] px-4 bg-white border border-[#DCD8CF] hover:bg-[#FAF9F6] rounded-[6px] text-[13px] font-semibold text-[#232321] transition-colors cursor-pointer"
          >
            Ir a pagos
          </button>
          <button
            @click="showPaymentModal = true"
            class="h-[36px] px-3.5 bg-[#CEA746] text-[#0B0B0D] rounded-[6px] text-[12px] font-bold hover:bg-[#BA923B] transition-colors cursor-pointer shadow-xs"
          >
            + Registrar pago
          </button>
        </div>
      </div>

      <!-- Card 4: Evaluaciones y resultados -->
      <div v-if="auth.can('evaluaciones')" class="bg-white rounded-[10px] border border-[#E2DFD8] p-6 shadow-2xs space-y-4 flex flex-col justify-between">
        <div>
          <h3 class="text-[16px] font-bold text-[#232321]">Evaluaciones y resultados</h3>

          <div v-if="studentEvaluations.length === 0" class="py-6 text-[13px] text-[#6B6D74]">
            Aún no se ha registrado la evaluación física para este alumno.
          </div>

          <div v-else class="divide-y divide-[#ECE8E1] mt-3">
            <div
              v-for="ev in studentEvaluations.slice(0, 3)"
              :key="ev.id"
              class="py-2.5 flex items-center justify-between text-xs"
            >
              <div>
                <p class="font-bold text-[#232321]">{{ ev.type }} · {{ ev.date }}</p>
                <p class="text-[#6B6D74] text-[11px] truncate max-w-[200px]">{{ ev.observations || 'Sin observaciones' }}</p>
              </div>
              <span class="px-2 py-0.5 rounded bg-[#FAF9F6] border border-[#E2DFD8] text-[#232321] font-semibold text-[11px]">
                {{ ev.status }}
              </span>
            </div>
          </div>
        </div>

        <div class="pt-2">
          <button
            @click="openEvaluation('')"
            class="h-[38px] px-4 bg-[#CEA746] hover:bg-[#BA923B] text-[#0B0B0D] rounded-[6px] text-[13px] font-bold transition-all cursor-pointer shadow-xs flex items-center justify-center gap-2 w-full sm:w-auto"
          >
            <Activity class="w-4 h-4" />
            <span>Abrir evaluación científica →</span>
          </button>
        </div>
      </div>

      <!-- Card 5: Perfil Deportivo & Metas (Ficha de Ingreso) -->
      <div v-if="student.onboarding" class="md:col-span-2 bg-white rounded-[10px] border border-[#E2DFD8] p-6 shadow-2xs space-y-4">
        <div class="flex items-center justify-between">
          <div class="flex items-center gap-2">
            <Activity class="w-5 h-5 text-[#CEA746]" />
            <h3 class="text-[16px] font-bold text-[#232321]">Perfil Deportivo y Metas (Ficha de Ingreso)</h3>
          </div>
          <span
            v-if="student.onboarding?.consentAccepted"
            class="px-2.5 py-0.5 rounded text-[11px] font-bold bg-[#E6F4EA] text-[#137333] border border-[#137333]/20 flex items-center gap-1"
          >
            <Check class="w-3.5 h-3.5" /> Ficha & Consentimiento Oficial
          </span>
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-3 gap-4 text-xs">
          <div class="p-3 bg-[#FAF9F6] rounded-lg border border-[#ECE8E1]">
            <span class="text-[#6B6D74] uppercase text-[10px] font-bold block mb-1">Objetivo Principal</span>
            <span class="font-bold text-[#232321] text-sm">{{ student.onboarding.primaryGoal || 'Salud y Longevidad' }}</span>
          </div>

          <div class="p-3 bg-[#FAF9F6] rounded-lg border border-[#ECE8E1]">
            <span class="text-[#6B6D74] uppercase text-[10px] font-bold block mb-1">Experiencia en Pesas</span>
            <span class="font-bold text-[#232321] text-sm">{{ student.onboarding.trainingExperience || 'Sin especificar' }}</span>
          </div>

          <div class="p-3 bg-[#FAF9F6] rounded-lg border border-[#ECE8E1]">
            <span class="text-[#6B6D74] uppercase text-[10px] font-bold block mb-1">Deportes Practicados</span>
            <span class="font-bold text-[#232321] text-sm">{{ student.onboarding.sportsPracticed || 'Ninguno informado' }}</span>
          </div>

          <div v-if="student.onboarding.goalDetails" class="sm:col-span-3 p-3 bg-[#FAF9F6] rounded-lg border border-[#ECE8E1]">
            <span class="text-[#6B6D74] uppercase text-[10px] font-bold block mb-1">Detalle de Metas Declaradas por el Alumno</span>
            <p class="text-[#232321] text-xs leading-relaxed italic">"{{ student.onboarding.goalDetails }}"</p>
          </div>
        </div>
      </div>
    </div>

    <!-- TAB 2: DATOS PERSONALES -->
    <div v-else-if="currentTab === 'datos'" class="bg-white rounded-[10px] border border-[#E2DFD8] p-6 shadow-2xs">
      <div class="flex items-center justify-between mb-4 border-b pb-3 border-[#ECE8E1]">
        <div>
          <h3 class="text-[16px] font-bold text-[#232321]">Datos Personales y Membresía</h3>
          <p class="text-xs text-[#6B6D74]">Consulta y modifica los datos de contacto y condiciones del alumno.</p>
        </div>
        <button
          v-if="!isEditing"
          @click="isEditing = true"
          class="px-3.5 py-1.5 border border-[#DCD8CF] rounded text-xs font-bold text-[#232321] hover:bg-[#FAF9F6] cursor-pointer"
        >
          Editar
        </button>
      </div>

      <form @submit.prevent="handleSaveEdit" class="space-y-4">
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
          <div>
            <label class="block text-xs font-semibold text-[#6B6D74] uppercase tracking-wider mb-1">Nombre Completo</label>
            <input
              v-model="editForm.fullName"
              type="text"
              :disabled="!isEditing"
              class="w-full px-3 py-2 border border-[#DCD8CF] rounded-md text-sm text-[#232321] focus:outline-none focus:border-[#CEA746] focus:ring-1 focus:ring-[#CEA746]/30 disabled:bg-[#FAF9F6] disabled:border-[#ECE8E1]"
            />
          </div>

          <div>
            <label class="block text-xs font-semibold text-[#6B6D74] uppercase tracking-wider mb-1">Frecuencia</label>
            <select
              v-model="editForm.frequency"
              :disabled="!isEditing"
              class="w-full px-3 py-2 border border-[#DCD8CF] rounded-md text-sm text-[#232321] bg-white focus:outline-none focus:border-[#CEA746] focus:ring-1 focus:ring-[#CEA746]/30 disabled:bg-[#FAF9F6] disabled:border-[#ECE8E1]"
            >
              <option value="1 vez/sem.">1 vez/sem.</option>
              <option value="2 veces/sem.">2 veces/sem.</option>
              <option value="3 veces/sem.">3 veces/sem.</option>
              <option value="4 veces/sem.">4 veces/sem.</option>
            </select>
          </div>

          <div>
            <label class="block text-xs font-semibold text-[#6B6D74] uppercase tracking-wider mb-1">Horario Fijo Semanal</label>
            <input
              v-model="editForm.fixedSchedule"
              type="text"
              :disabled="!isEditing"
              class="w-full px-3 py-2 border border-[#DCD8CF] rounded-md text-sm text-[#232321] focus:outline-none focus:border-[#CEA746] focus:ring-1 focus:ring-[#CEA746]/30 disabled:bg-[#FAF9F6] disabled:border-[#ECE8E1]"
            />
          </div>

          <div>
            <label class="block text-xs font-semibold text-[#6B6D74] uppercase tracking-wider mb-1">Estado de Membresía</label>
            <select
              v-model="editForm.membershipStatus"
              :disabled="!isEditing"
              class="w-full px-3 py-2 border border-[#DCD8CF] rounded-md text-sm text-[#232321] bg-white focus:outline-none focus:border-[#CEA746] focus:ring-1 focus:ring-[#CEA746]/30 disabled:bg-[#FAF9F6] disabled:border-[#ECE8E1]"
            >
              <option value="Activo">Activo</option>
              <option value="Por revisar">Por revisar</option>
              <option value="Inactivo">Inactivo</option>
            </select>
          </div>

          <div>
            <label class="block text-xs font-semibold text-[#6B6D74] uppercase tracking-wider mb-1">Teléfono</label>
            <input
              v-model="editForm.phone"
              type="text"
              :disabled="!isEditing"
              class="w-full px-3 py-2 border border-[#DCD8CF] rounded-md text-sm text-[#232321] focus:outline-none focus:border-[#CEA746] focus:ring-1 focus:ring-[#CEA746]/30 disabled:bg-[#FAF9F6] disabled:border-[#ECE8E1]"
            />
          </div>

          <div>
            <label class="block text-xs font-semibold text-[#6B6D74] uppercase tracking-wider mb-1">Correo Electrónico</label>
            <input
              v-model="editForm.email"
              type="email"
              :disabled="!isEditing"
              class="w-full px-3 py-2 border border-[#DCD8CF] rounded-md text-sm text-[#232321] focus:outline-none focus:border-[#CEA746] focus:ring-1 focus:ring-[#CEA746]/30 disabled:bg-[#FAF9F6] disabled:border-[#ECE8E1]"
            />
          </div>
        </div>

        <div>
          <label class="block text-xs font-semibold text-[#6B6D74] uppercase tracking-wider mb-1">Contacto de Emergencia</label>
          <input
            v-model="editForm.emergencyContact"
            type="text"
            :disabled="!isEditing"
            class="w-full px-3 py-2 border border-[#DCD8CF] rounded-md text-sm text-[#232321] focus:outline-none focus:border-[#CEA746] focus:ring-1 focus:ring-[#CEA746]/30 disabled:bg-[#FAF9F6] disabled:border-[#ECE8E1]"
          />
        </div>

        <div>
          <label class="block text-xs font-semibold text-[#6B6D74] uppercase tracking-wider mb-1">Condiciones Médicas / Lesiones</label>
          <textarea
            v-model="editForm.healthConditions"
            rows="2"
            :disabled="!isEditing"
            class="w-full px-3 py-2 border border-[#DCD8CF] rounded-md text-sm text-[#232321] focus:outline-none focus:border-[#CEA746] focus:ring-1 focus:ring-[#CEA746]/30 disabled:bg-[#FAF9F6] disabled:border-[#ECE8E1]"
          ></textarea>
        </div>

        <div>
          <label class="block text-xs font-semibold text-[#6B6D74] uppercase tracking-wider mb-1">Notas del Entrenador</label>
          <textarea
            v-model="editForm.notes"
            rows="2"
            :disabled="!isEditing"
            class="w-full px-3 py-2 border border-[#DCD8CF] rounded-md text-sm text-[#232321] focus:outline-none focus:border-[#CEA746] focus:ring-1 focus:ring-[#CEA746]/30 disabled:bg-[#FAF9F6] disabled:border-[#ECE8E1]"
          ></textarea>
        </div>

        <fieldset v-if="isEditing" class="grid sm:grid-cols-2 gap-4 pt-4 border-t border-stone-200">
          <legend class="font-bold text-sm">Actualización médica</legend>
          <label v-for="(label,key) in questions" :key="key" class="text-xs font-semibold">{{ label }}
            <select v-if="key==='hadCovid' || key==='injuriesPreventExercise'" v-model="clinical[key]" class="w-full border border-stone-300 rounded-md p-2 block mt-1">
              <option value="">Sin registro</option><option value="Si">Sí</option><option>No</option>
            </select>
            <textarea v-else v-model="clinical[key]" rows="2" class="w-full border border-stone-300 rounded-md p-2 mt-1 font-normal"></textarea>
          </label>
        </fieldset>
        <div v-if="isEditing" class="pt-4 flex justify-end gap-3 border-t border-[#ECE8E1]">
          <button
            type="button"
            :disabled="isSaving"
            @click="isEditing = false"
            class="px-4 py-2 border border-[#DCD8CF] rounded-md text-sm text-[#6B6D74] hover:bg-[#FAF9F6] cursor-pointer disabled:opacity-50"
          >
            Cancelar
          </button>
          <button
            type="submit"
            :disabled="isSaving"
            class="px-5 py-2 bg-[#CEA746] text-[#0B0B0D] rounded-md text-sm font-bold hover:bg-[#BA923B] transition-colors cursor-pointer shadow-xs disabled:opacity-50 flex items-center gap-1.5"
          >
            <Loader2 v-if="isSaving" class="w-4 h-4 animate-spin" />
            {{ isSaving ? 'Guardando...' : 'Guardar cambios' }}
          </button>
        </div>
      </form>

      <MedicalHistory :student="student" />
      <!-- Detailed 20 questions from Onboarding (Pablo's forms.app / Auto-ingreso) -->
      <div v-if="student.onboarding" class="mt-8 pt-6 border-t border-[#ECE8E1] space-y-6">
        <div class="flex items-center justify-between">
          <div>
            <h4 class="text-[15px] font-bold text-[#232321] flex items-center gap-2">
              <FileCheck2 class="w-4 h-4 text-[#CEA746]" />
              Expediente Oficial de Ingreso (20 Preguntas)
            </h4>
            <p class="text-xs text-[#6B6D74] mt-0.5">
              Respuestas originales completadas por el alumno en su auto-ingreso.
            </p>
          </div>
          <span class="text-xs text-[#8C6B1B] font-semibold bg-[#FAF9F6] px-2.5 py-1 rounded border border-[#ECE8E1]">
            v1.0 Oficial
          </span>
        </div>

        <!-- Bloque 1: Demográficos -->
        <div class="space-y-3">
          <p class="text-xs font-bold text-[#8C6B1B] uppercase tracking-wider">1. Datos Personales y Demográficos</p>
          <div class="grid grid-cols-2 sm:grid-cols-4 gap-3 text-xs">
            <div class="p-2.5 bg-[#FAF9F6] rounded border border-[#ECE8E1]">
              <span class="text-[#8E9097] text-[10px] uppercase font-bold block">RUT</span>
              <span class="font-bold text-[#232321]">{{ student.onboarding.rut || 'No informado' }}</span>
            </div>
            <div class="p-2.5 bg-[#FAF9F6] rounded border border-[#ECE8E1]">
              <span class="text-[#8E9097] text-[10px] uppercase font-bold block">Nacimiento / Edad</span>
              <span class="font-bold text-[#232321]">{{ student.onboarding.birthDate || '—' }} ({{ student.onboarding.age || '—' }} años)</span>
            </div>
            <div class="p-2.5 bg-[#FAF9F6] rounded border border-[#ECE8E1]">
              <span class="text-[#8E9097] text-[10px] uppercase font-bold block">Género</span>
              <span class="font-bold text-[#232321]">{{ student.onboarding.gender || 'No informado' }}</span>
            </div>
            <div class="p-2.5 bg-[#FAF9F6] rounded border border-[#ECE8E1]">
              <span class="text-[#8E9097] text-[10px] uppercase font-bold block">Comuna</span>
              <span class="font-bold text-[#232321]">{{ student.onboarding.comuna || 'No informada' }}</span>
            </div>
            <div class="p-2.5 bg-[#FAF9F6] rounded border border-[#ECE8E1]">
              <span class="text-[#8E9097] text-[10px] uppercase font-bold block">Ocupación</span>
              <span class="font-bold text-[#232321]">{{ student.onboarding.occupation || 'No informada' }}</span>
            </div>
            <div class="p-2.5 bg-[#FAF9F6] rounded border border-[#ECE8E1]">
              <span class="text-[#8E9097] text-[10px] uppercase font-bold block">¿Hijos?</span>
              <span class="font-bold text-[#232321]">{{ student.onboarding.hasChildren === 'Si' ? `Sí (${student.onboarding.childrenCount || 1})` : 'No' }}</span>
            </div>
          </div>
        </div>

        <!-- Bloque 2: Ficha Clínica y Médica (PAR-Q+) -->
        <div class="space-y-3">
          <p class="text-xs font-bold text-rose-700 uppercase tracking-wider flex items-center gap-1.5">
            <Heart class="w-3.5 h-3.5 text-rose-600" />
            2. Cuestionario Clínico y Antecedentes Médicos (PAR-Q+)
          </p>

          <div class="grid grid-cols-1 sm:grid-cols-2 gap-3 text-xs">
            <div class="p-3 bg-[#FAF9F6] rounded border border-[#ECE8E1]">
              <span class="text-[#8E9097] text-[10px] uppercase font-bold block mb-0.5">Enfermedades Crónicas</span>
              <span class="font-medium text-[#232321]">{{ student.onboarding.chronicDiseases || 'Ninguna' }}</span>
            </div>

            <div class="p-3 bg-[#FAF9F6] rounded border border-[#ECE8E1]">
              <span class="text-[#8E9097] text-[10px] uppercase font-bold block mb-0.5">Operaciones / Lesiones y Fechas</span>
              <span class="font-medium text-[#232321]">{{ student.onboarding.surgeriesInjuries || 'Ninguna' }}</span>
            </div>

            <div class="p-3 bg-[#FAF9F6] rounded border border-[#ECE8E1]">
              <span class="text-[#8E9097] text-[10px] uppercase font-bold block mb-0.5">¿Molestias o dolor actual?</span>
              <span class="font-medium text-[#232321]">{{ student.onboarding.injuriesPreventExercise === 'Si' ? 'Sí, presenta dolor/limitación' : 'No' }}</span>
            </div>

            <div class="p-3 bg-[#FAF9F6] rounded border border-[#ECE8E1]">
              <span class="text-[#8E9097] text-[10px] uppercase font-bold block mb-0.5">Dificultades para comenzar</span>
              <span class="font-medium text-[#232321]">{{ student.onboarding.currentDifficulties || 'Ninguna' }}</span>
            </div>

            <div class="p-3 bg-[#FAF9F6] rounded border border-[#ECE8E1]">
              <span class="text-[#8E9097] text-[10px] uppercase font-bold block mb-0.5">Antecedente COVID-19 & Secuelas</span>
              <span class="font-medium text-[#232321]">
                {{ student.onboarding.hadCovid === 'Si' ? `Sí (Secuelas: ${student.onboarding.covidSequelae || 'Ninguna'})` : 'No' }}
              </span>
            </div>

            <div class="p-3 bg-[#FAF9F6] rounded border border-[#ECE8E1]">
              <span class="text-[#8E9097] text-[10px] uppercase font-bold block mb-0.5">Consumo frecuente / Hábitos</span>
              <span class="font-medium text-[#232321]">{{ student.onboarding.frequentConsumption || 'Ninguno informado' }}</span>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- TAB 3: PAGOS -->
    <div v-else-if="currentTab === 'pagos'" class="space-y-4">
      <div class="bg-white rounded-[10px] border border-[#E2DFD8] p-6 shadow-2xs">
        <div class="flex items-center justify-between mb-4">
          <div>
            <h3 class="text-[16px] font-bold text-[#232321]">Historial de Pagos</h3>
            <p class="text-xs text-[#6B6D74]">Control de membresías y emisión simulada de comprobantes.</p>
          </div>
          <button
            @click="showPaymentModal = true"
            class="px-4 py-2 bg-[#CEA746] text-[#0B0B0D] text-xs font-bold rounded hover:bg-[#BA923B] transition-colors cursor-pointer shadow-xs"
          >
            + Registrar pago
          </button>
        </div>

        <div v-if="studentPayments.length === 0" class="text-center py-10 text-sm text-[#8E9097]">
          No hay registros de pago para este alumno.
        </div>

        <div v-else class="divide-y divide-[#ECE8E1] border border-[#E2DFD8] rounded-lg overflow-hidden">
          <div
            v-for="p in studentPayments"
            :key="p.id"
            class="p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3 hover:bg-[#FAF9F6]"
          >
            <div>
              <div class="flex items-center gap-2">
                <span class="font-bold text-sm text-[#232321]">{{ p.planName }} ({{ p.frequency }})</span>
                <span
                  class="px-2 py-0.5 rounded text-[11px] font-semibold"
                  :class="p.status === 'Pagado' ? 'bg-[#E6F4EA] text-[#137333]' : 'bg-[#FEF7E0] text-[#B06000]'"
                >
                  {{ p.status }}
                </span>
              </div>
              <p class="text-xs text-[#6B6D74] mt-1">
                Medio: <strong>{{ p.paymentMethod }}</strong> · Vencimiento: {{ p.dueDate }} · Fecha de pago: {{ p.paymentDate || 'Pendiente' }}
              </p>
              <p v-if="p.transactionReference" class="text-[11px] text-[#8E9097] font-mono mt-0.5">
                Ref: {{ p.transactionReference }}
              </p>
            </div>

            <div class="flex items-center gap-2">
              <button
                @click="handleSendPaymentLink"
                class="px-3 py-1.5 text-xs border border-[#DCD8CF] rounded font-semibold text-[#232321] hover:bg-white cursor-pointer"
              >
                Enviar enlace
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <StudentProgress v-else-if="currentTab === 'evolucion'" :key="student.id" :records="studentEvaluations" @open="openEvaluation" />
    <!-- TAB 4: EVALUACIONES (EVALUACIÓN CIENTÍFICA OFICIAL INVERFIT) -->
    <div v-else-if="currentTab === 'evaluaciones'" class="space-y-6">
      <PabloEvaluationWorkbook
        v-if="student"
        :student-id="student.id"
        :initial-student="student"
        :evaluation-id="targetEvaluation"
        @saved="onEvaluationSaved"
      />
    </div>

    <!-- TAB 5: CONTRATO -->
    <div v-else-if="currentTab === 'contrato'" class="bg-white rounded-[10px] border border-[#E2DFD8] p-6 shadow-2xs space-y-4">
      <div class="flex items-center justify-between border-b pb-3 border-[#ECE8E1]">
        <div>
          <h3 class="text-[16px] font-bold text-[#232321]">Contrato y Términos y Condiciones</h3>
          <p class="text-xs text-[#6B6D74]">Estado de consentimiento informado y aceptación de servicios.</p>
        </div>
        <router-link class="text-xs font-bold text-[#805D0E] underline" :to="{path:'/contratos',query:{alumno:student.fullName}}">Consultar documentos y firmas</router-link>
      </div>

      <div class="grid grid-cols-1 sm:grid-cols-3 gap-4 p-4 bg-[#FAF9F6] rounded-lg border border-[#E2DFD8] text-xs">
        <div>
          <span class="text-[#6B6D74]">Estado de Aceptación:</span>
          <p class="font-bold text-[#232321] text-sm mt-0.5">{{ studentContract?.status || 'Pendiente' }}</p>
        </div>
        <div>
          <span class="text-[#6B6D74]">Versión de Términos:</span>
          <p class="font-bold text-[#232321] text-sm mt-0.5">{{ studentContract?.termsVersion || 'v1.0 (2026)' }}</p>
        </div>
        <div>
          <span class="text-[#6B6D74]">Copia de Respaldo:</span>
          <p class="font-bold text-[#232321] text-sm mt-0.5">
            {{ studentContract?.signedCopyAvailable ? 'Disponible (Digital)' : 'Pendiente' }}
          </p>
        </div>
      </div>

      <!-- Digital Signature Box if signed via Public Onboarding -->
      <div v-if="student.onboarding?.digitalSignature" class="p-5 bg-white rounded-xl border-2 border-[#CEA746]/40 shadow-xs space-y-3">
        <div class="flex items-center justify-between">
          <div class="flex items-center gap-2">
            <ShieldCheck class="w-5 h-5 text-[#CEA746]" />
            <h4 class="text-sm font-bold text-[#232321]">Firma original de ingreso</h4>
          </div>
          <span class="px-2.5 py-0.5 rounded text-[11px] font-bold bg-[#E6F4EA] text-[#137333] border border-[#137333]/20 flex items-center gap-1">
            <Check class="w-3.5 h-3.5" /> Registro de ingreso
          </span>
        </div>

        <div class="p-3 bg-[#FAF9F6] rounded-lg border border-[#DCD8CF] inline-block">
          <img
            :src="student.onboarding.digitalSignature"
            alt="Firma digital del alumno"
            class="max-h-28 object-contain"
          />
        </div>

        <div class="grid grid-cols-1 sm:grid-cols-2 gap-2 text-xs text-[#6B6D74] pt-1">
          <p>
            <strong class="text-[#232321]">Fecha y hora de firma:</strong>
            {{ student.onboarding.consentTimestamp }}
          </p>
          <p>
            <strong class="text-[#232321]">Versión de términos:</strong>
            {{ student.onboarding.termsVersion || 'v1.0 (Oficial Pablo)' }}
          </p>
        </div>
      </div>
      <section v-for="doc in gymStore.terms.filter(d=>d.isCurrent)" :key="doc.version" class="p-4 bg-[#FAF9F6] rounded-lg text-xs leading-relaxed max-h-60 overflow-y-auto">
        <h4 class="font-bold mb-2">{{ doc.title }} · {{ doc.version }}</h4>
        <p class="whitespace-pre-wrap">{{ doc.content }}</p>
      </section>
    </div>

    <!-- Modals -->
    <SimulatedActionModal
      :open="showLinkModal"
      mode="link"
      :student-name="student.fullName"
      :student-email="student.email"
      :student-phone="student.phone"
      :link-url="generatedLink"
      :frequency="student.frequency"
      :due-date="student.membershipDueDate"
      @close="showLinkModal = false"
    />

    <RegisterPaymentModal
      :open="showPaymentModal"
      :initial-student-id="student.id"
      @close="showPaymentModal = false"
    />
  </div>
</template>
