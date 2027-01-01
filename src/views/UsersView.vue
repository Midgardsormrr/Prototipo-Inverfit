<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { httpClient } from '@/services/api/httpClient'

type Coach = { id: string; name: string; email: string; enabled: boolean; permissions: string[] }
const sections = [
  { id: 'agenda', label: 'Agenda' },
  { id: 'alumnos', label: 'Alumnos' },
  { id: 'evaluaciones', label: 'Evaluaciones' },
  { id: 'contratos', label: 'Contratos' }
]
const coaches = ref<Coach[]>([])
const loading = ref(false)
const message = ref('')
const error = ref('')
const editing = ref<string | null>(null)
const form = ref({ name: '', email: '', password: '', enabled: true, permissions: [] as string[] })

function reset() {
  editing.value = null
  form.value = { name: '', email: '', password: '', enabled: true, permissions: [] }
}
function edit(coach: Coach) {
  editing.value = coach.id
  form.value = { name: coach.name, email: coach.email, password: '', enabled: coach.enabled, permissions: [...(coach.permissions || [])] }
  message.value = ''
  error.value = ''
}
async function load() {
  try { coaches.value = await httpClient.get<Coach[]>('users') }
  catch (err) { error.value = err instanceof Error ? err.message : 'No se pudieron cargar los coaches.' }
}
async function save() {
  loading.value = true
  message.value = ''
  error.value = ''
  try {
    if (editing.value) await httpClient.put(`users/${encodeURIComponent(editing.value)}`, form.value)
    else await httpClient.post('users', form.value)
    message.value = editing.value ? 'Cuenta actualizada.' : 'Coach agregado.'
    reset()
    await load()
  } catch (err) { error.value = err instanceof Error ? err.message : 'No se pudo guardar la cuenta.' }
  finally { loading.value = false }
}
onMounted(load)
</script>

<template>
  <div class="max-w-5xl space-y-6">
    <div>
      <h1 class="text-2xl font-bold text-[#232321]">Coaches y permisos</h1>
      <p class="text-sm text-[#6B6D74] mt-2">Crea cuentas y define las secciones disponibles para cada coach. Los pagos son exclusivos del administrador.</p>
    </div>
    <p v-if="error" role="alert" class="text-sm text-[#9C2929]">{{ error }}</p>
    <p v-if="message" role="status" class="text-sm text-[#137333]">{{ message }}</p>
    <form @submit.prevent="save" class="bg-white border border-[#E2DFD8] rounded-lg p-5 space-y-4">
      <h2 class="font-bold text-[#232321]">{{ editing ? 'Editar coach' : 'Agregar coach' }}</h2>
      <div class="grid sm:grid-cols-2 gap-4">
        <label class="text-sm font-semibold text-[#232321]">Nombre
          <input v-model="form.name" required maxlength="100" class="mt-1 w-full border border-[#DCD8CF] rounded-md p-2 font-normal" />
        </label>
        <label class="text-sm font-semibold text-[#232321]">Correo
          <input v-model.trim="form.email" type="email" required :disabled="!!editing" maxlength="254" class="mt-1 w-full border border-[#DCD8CF] rounded-md p-2 font-normal disabled:bg-[#F5F3EE]" />
        </label>
      </div>
      <label class="block text-sm font-semibold text-[#232321]">Contraseña {{ editing ? '(dejar vacía para conservarla)' : '' }}
        <input v-model="form.password" type="password" :required="!editing" minlength="16" maxlength="72" autocomplete="new-password" class="mt-1 w-full border border-[#DCD8CF] rounded-md p-2 font-normal" />
      </label>
      <p class="text-xs text-[#6B6D74]">La contraseña debe tener al menos 16 caracteres.</p>
      <fieldset>
        <legend class="text-sm font-semibold text-[#232321] mb-2">Secciones autorizadas</legend>
        <div class="flex flex-wrap gap-4">
          <label v-for="section in sections" :key="section.id" class="text-sm flex items-center gap-2">
            <input v-model="form.permissions" type="checkbox" :value="section.id" class="accent-[#CEA746]" /> {{ section.label }}
          </label>
        </div>
      </fieldset>
      <label v-if="editing" class="text-sm flex items-center gap-2"><input v-model="form.enabled" type="checkbox" class="accent-[#CEA746]" /> Cuenta activa</label>
      <div class="flex gap-3">
        <button :disabled="loading" class="bg-[#CEA746] text-[#232321] rounded-md px-4 py-2 text-sm font-bold disabled:opacity-50">{{ loading ? 'Guardando…' : 'Guardar' }}</button>
        <button v-if="editing" type="button" @click="reset" class="border border-[#DCD8CF] rounded-md px-4 py-2 text-sm">Cancelar</button>
      </div>
    </form>
    <section class="bg-white border border-[#E2DFD8] rounded-lg p-5">
      <h2 class="font-bold text-[#232321] mb-3">Cuentas de coach</h2>
      <p v-if="!coaches.length" class="text-sm text-[#6B6D74]">No hay coaches registrados.</p>
      <ul class="divide-y divide-[#E2DFD8]">
        <li v-for="coach in coaches" :key="coach.id" class="py-3 flex flex-wrap items-center justify-between gap-3">
          <div>
            <p class="font-semibold text-sm">{{ coach.name }} · {{ coach.enabled ? 'Activa' : 'Desactivada' }}</p>
            <p class="text-xs text-[#6B6D74] mt-1">{{ coach.email }}</p>
            <p class="text-xs text-[#6B6D74] mt-1">{{ sections.filter(s => coach.permissions?.includes(s.id)).map(s => s.label).join(', ') || 'Sin secciones' }}</p>
          </div>
          <button type="button" @click="edit(coach)" class="border border-[#DCD8CF] rounded-md px-3 py-2 text-sm">Editar</button>
        </li>
      </ul>
    </section>
  </div>
</template>
