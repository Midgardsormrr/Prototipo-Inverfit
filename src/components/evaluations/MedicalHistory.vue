<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { Student } from '@/types'
import { medicalVersions, medicalLabels } from '@/services/medical'
import { useGymStore } from '@/stores/gym'

const props = defineProps<{ student: Student }>()
const gym = useGymStore()
const versions = computed(() => medicalVersions(props.student))
const left = ref(0)
const right = ref(0)
watch(versions, rows => {
  right.value = rows.length - 1
  left.value = Math.max(0, right.value - 1)
}, { immediate: true })
const first = computed(() => versions.value[left.value]!)
const last = computed(() => versions.value[right.value]!)
function date(value: string) {
  return value ? new Date(value).toLocaleString('es-CL', {dateStyle:'medium', timeStyle:'short'}) : 'Sin fecha'
}
async function download() {
  try {
    const { jsPDF } = await import('jspdf')
    const doc = new jsPDF()
    const record = last.value
    let y = 0
    function header() {
      doc.setFillColor('#232321').rect(0,0,210,25,'F')
      doc.setTextColor('#CEA746').setFontSize(14).text('INVERFIT   /   Ficha médica   ·   V' + (right.value + 1), 15,16)
      doc.setFontSize(9).setTextColor('#656565').text('Confidencial    |    Página ' + doc.getNumberOfPages(),15,288)
      y = 37
    }
    function write(text: string, bold = false) {
      doc.setFont('helvetica', bold ? 'bold' : 'normal').setTextColor('#232321').setFontSize(bold ? 11 : 10)
      for (const line of doc.splitTextToSize(text || 'Sin registro', 180)) {
        if (y > 275) { doc.addPage(); header() }
        doc.text(line, 15, y)
        y += 6
      }
      y += bold ? 1 : 4
    }
    header()
    write(props.student.fullName, true)
    write(date(record.recordedAt) + '   ·   ' + record.author)
    for (const [key,label] of Object.entries(medicalLabels)) {
      write(label, true)
      write(record[key as keyof typeof medicalLabels])
    }
    write('El consentimiento y la firma de ingreso se conservan en el expediente original.')
    doc.save('INVERFIT-Ficha-medica-V' + (right.value + 1) + '.pdf')
  } catch {
    gym.showToast('No se pudo descargar la versión médica.', 'error')
  }
}
</script>

<template>
  <section class="space-y-4 border-t border-[#E2DFD8] pt-5 mt-6 text-sm">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h3 class="font-bold text-base">Historial médico · {{ versions.length }} {{ versions.length === 1 ? 'versión' : 'versiones' }}</h3>
      <button @click="download" class="bg-[#232321] text-white px-4 py-2 rounded-md cursor-pointer">Descargar PDF · V{{ right + 1 }}</button>
    </div>
    <p class="text-xs text-gray-600">La firma se conserva en el expediente de ingreso. Las actualizaciones no requieren otra firma.</p>
    <div class="flex gap-3 flex-wrap">
      <label v-if="versions.length > 1" class="flex-1 text-xs font-semibold">Comparar desde
        <select v-model="left" class="block border border-stone-300 rounded p-2 w-full mt-1">
          <option v-for="(v,i) in versions" :key="i" :value="i">V{{ i+1 }} · {{ date(v.recordedAt) }} · {{ v.author }}</option>
        </select>
      </label>
      <label class="flex-1 text-xs font-semibold">Versión para consultar y descargar
        <select v-model="right" class="block border border-stone-300 rounded p-2 w-full mt-1">
          <option v-for="(v,i) in versions" :key="i" :value="i">V{{ i+1 }} · {{ date(v.recordedAt) }} · {{ v.author }} {{ i===versions.length-1 ? '· Vigente' : '' }}</option>
        </select>
      </label>
    </div>
    <table class="w-full table-fixed text-left text-xs">
      <thead class="bg-[#232321] text-white"><tr><th class="p-3">Antecedente</th><th v-if="left !== right">V{{ left+1 }}</th><th>V{{ right+1 }}</th></tr></thead>
      <tbody><tr v-for="(label,key) in medicalLabels" :key="key" class="border-b border-stone-200" :class="{'bg-amber-50': first[key] !== last[key]}">
        <th class="p-3 font-medium">{{ label }}</th>
        <td v-if="left !== right" class="whitespace-pre-wrap break-words">{{ first[key] || '—' }}</td>
        <td class="whitespace-pre-wrap break-words">{{ last[key] || '—' }}</td>
      </tr></tbody>
    </table>
  </section>
</template>
