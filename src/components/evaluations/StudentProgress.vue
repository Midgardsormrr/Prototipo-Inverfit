<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { Evaluation } from '@/types'
import { chronological } from '@/services/evaluations'
import { indicators } from './indicators'

const props = defineProps<{ records: Evaluation[] }>()
const emit = defineEmits<{ open: [id: string] }>()
const from = ref('')
const to = ref('')
const category = ref('')
const metric = ref('')
const a = ref('')
const b = ref('')
const records = computed(() => [...props.records].sort(chronological))
const period = computed(() => records.value.filter(row => (!from.value || row.date >= from.value) && (!to.value || row.date <= to.value)))
const available = computed(() => indicators.filter(m => period.value.some(ev => m.read(ev) != null)))
const categories = computed(() => [...new Set(available.value.map(m => m.category))])
const visible = computed(() => available.value.filter(m => !category.value || m.category === category.value))
const chosen = computed(() => visible.value.find(m => m.label === metric.value) || visible.value[0])
watch(period, rows => {
  a.value = rows[0]?.id || ''
  b.value = rows.at(-1)?.id || ''
  if (!categories.value.includes(category.value)) category.value = ''
}, {immediate:true})
const first = computed(() => period.value.find(row => row.id === a.value))
const last = computed(() => period.value.find(row => row.id === b.value))
const table = computed(() => visible.value.map(m => {
  const start = first.value && m.read(first.value)
  const end = last.value && m.read(last.value)
  return {...m, start, end, change: start != null && end != null ? end - start : undefined}
}))
const patterns = computed(() => {
  if (category.value && category.value !== 'Movilidad') return []
  function values(ev?: Evaluation) {
    return [ev?.romPatterns?.overheadSquat, ev?.workbookData?.romSquatDer,
      ev?.romPatterns?.lungeUnipodal, ev?.workbookData?.romLungeDer,
      ev?.romPatterns?.hipHinge, ev?.workbookData?.romHingeDer, ev?.romPatterns?.observations]
  }
  const start = values(first.value)
  const end = values(last.value)
  return ['Sentadilla · izq.', 'Sentadilla · der.', 'Zancada · izq.', 'Zancada · der.', 'Bisagra · izq.', 'Bisagra · der.', 'Observaciones']
    .map((label,i) => ({label, start:start[i], end:end[i]})).filter(row => row.start || row.end)
})
const trend = computed(() => {
  const rows = period.value.flatMap(row => {
    const value = chosen.value?.read(row)
    return value == null ? [] : [{value, time: Date.parse(row.date), row}]
  })
  const values = rows.map(item => item.value)
  const low = Math.min(...values)
  const high = Math.max(...values)
  const begin = rows[0]?.time
  const span = (rows.at(-1)?.time ?? begin) - begin
  return rows.map(item => ({
    ...item, x: span ? 64 + (item.time - begin) / span * 672 : 400,
    y: high === low ? 110 : 184 - (item.value - low) / (high - low) * 144
  }))
})
const fmt = (value?: number) => value == null ? '—' : value.toLocaleString('es-CL',{maximumFractionDigits: 2})
const date = (ev: Evaluation) => ev.date.split('-').reverse().join('/')
const name = (ev: Evaluation) => '#' + (records.value.indexOf(ev)+1) + ' · ' + date(ev)
</script>

<template>
  <section class="space-y-5 text-sm">
    <div class="bg-white border border-[#E2DFD8] rounded-xl p-5 space-y-5">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div><h2 class="font-bold text-xl">Evolución del alumno</h2>
          <p class="text-xs text-stone-500 mt-1">{{ period.length }} de {{ records.length }} evaluaciones · Solo versiones vigentes</p>
        </div>
        <button class="rounded-md bg-[#CEA549] px-4 py-2 font-bold cursor-pointer" @click="emit('open','new')">+ Nueva evaluación</button>
      </div>
      <div v-if="records.length" class="flex gap-3 flex-wrap items-end">
        <label>Desde<input type="date" v-model="from" /></label>
        <label>Hasta<input type="date" v-model="to" /></label>
        <label>Categoría<select v-model="category"><option value="">Todas</option><option v-for="c in categories" :key="c">{{ c }}</option></select></label>
        <label v-if="chosen" class="grow">Indicador<select :value="chosen.label" @change="metric=($event.target as HTMLSelectElement).value"><option v-for="m in visible" :key="m.label">{{ m.label }}</option></select></label>
        <button v-if="from || to || category" class="py-2 text-[#795806] underline cursor-pointer" @click="from=''; to=''; category=''; metric=''">Limpiar filtros</button>
      </div>
      <p v-if="!records.length" class="p-8 bg-stone-50 text-center">Registra la primera evaluación para iniciar el seguimiento.</p>
      <p v-else-if="!period.length">{{ from && to && from > to ? 'La fecha inicial debe ser anterior o igual a la final.' : 'No hay evaluaciones en estas fechas.' }}</p>
      <p v-else-if="!chosen">Las evaluaciones seleccionadas no contienen mediciones numéricas.</p>
      <div v-else class="rounded-lg bg-[#191A1D] p-5 text-white">
        <div class="flex justify-between items-center gap-3 flex-wrap">
          <h3 class="font-semibold text-base">{{ chosen.label }} · {{ chosen.unit }}</h3>
          <span class="text-[#E8C667] text-xs">{{ trend.length }} mediciones</span>
        </div>
        <div class="overflow-x-auto">
          <svg viewBox="0 0 800 224" class="min-w-[560px] w-full max-h-[295px]" role="img" :aria-label="chosen.label">
            <path v-for="y in [40,88,136,184]" :key="y" :d="'M35 '+y+' H765'" stroke="#414348" stroke-dasharray="4 5"/>
            <polyline :points="trend.map(p=>p.x+','+p.y).join(' ')" fill="none" stroke="#E1BA55" stroke-width="3"/>
            <g v-for="(p,i) in trend" :key="p.row.id">
              <circle :cx="p.x" :cy="p.y" r="5" stroke="#191A1D" stroke-width="2" fill="#F6D479"><title>{{ name(p.row) }} · {{ fmt(p.value) }} {{ chosen.unit }}</title></circle>
              <text v-if="!i || p.x-trend[i-1].x>50 || Math.abs(p.y-trend[i-1].y)>20" :x="p.x" :y="p.y-13" text-anchor="middle" fill="white" font-size="14">{{ fmt(p.value) }}</text>
            </g>
          </svg>
        </div>
        <div class="flex justify-between text-xs text-stone-300" v-if="trend.length">
          <span>{{ date(trend[0].row) }}</span><span v-if="trend.length>1">{{ date(trend[trend.length-1].row) }}</span>
          <span v-else>Falta otra medición para ver la evolución.</span>
        </div>
      </div>
      <div v-if="trend.length" class="flex gap-2 overflow-x-auto pb-2">
        <button v-for="p in trend" :key="p.row.id" class="text-left text-xs rounded-md px-3 py-2 bg-stone-50 border border-stone-200 whitespace-nowrap cursor-pointer hover:border-[#CEA549]" @click="emit('open',p.row.id)">
          {{ name(p.row) }}<strong class="block pt-1">{{ fmt(p.value) }} {{ chosen?.unit }}</strong>
        </button>
      </div>
    </div>
    <div v-if="period.length" class="bg-white border border-[#E2DFD8] rounded-xl p-5 space-y-4">
      <h3 class="font-bold text-base">Comparar evaluaciones</h3>
      <div class="flex gap-3 flex-wrap">
        <label class="grow">Evaluación A<select v-model="a"><option v-for="e in period" :key="e.id" :value="e.id">{{ name(e) }}</option></select></label>
        <label class="grow">Evaluación B<select v-model="b"><option v-for="e in period" :key="e.id" :value="e.id">{{ name(e) }}</option></select></label>
      </div>
      <p v-if="a===b" class="text-stone-500 text-xs">Selecciona dos evaluaciones distintas para calcular la variación.</p>
      <div v-else class="overflow-auto max-h-96">
        <table class="w-full text-left text-xs"><thead class="sticky top-0 bg-[#191A1D] text-white"><tr><th>Indicador</th><th>A</th><th>B</th><th>Variación B − A</th></tr></thead>
        <tbody><tr v-for="m in table" :key="m.label" class="border-b border-stone-200" :class="{'bg-amber-50':m.label===chosen?.label}">
          <td><button class="cursor-pointer text-left hover:underline" @click="metric=m.label">{{ m.label }} ({{ m.unit }})</button></td>
          <td>{{ fmt(m.start) }}</td><td>{{ fmt(m.end) }}</td>
          <td class="font-bold">{{ m.change != null && m.change>0 ? '+' : '' }}{{ fmt(m.change) }} {{ m.change != null && m.unit==='%' ? 'pp' : '' }}</td>
        </tr>
        <tr v-for="row in patterns" :key="row.label" class="border-b border-stone-200">
          <td>{{ row.label }}</td><td>{{ row.start || '—' }}</td><td>{{ row.end || '—' }}</td><td>—</td>
        </tr></tbody></table>
      </div>
      <div class="divide-y divide-stone-200">
        <div v-for="e in [...period].reverse()" :key="e.id" class="flex flex-wrap justify-between items-center py-3 gap-2 text-xs">
          <strong>{{ name(e) }}</strong><span>{{ e.conductedBy }} · V{{ e.version || 1 }}</span>
          <button class="text-[#795806] font-semibold cursor-pointer" @click="emit('open',e.id)">Ver ficha y versiones →</button>
        </div>
      </div>
    </div>
  </section>
</template>

<style scoped>
label {font-size:12px;font-weight:600;min-width:0}
input,select {display:block;width:100%;border:1px solid #dcd8cf;border-radius:6px;padding:8px;margin-top:5px;font-weight:400;background:white}
th,td {padding:11px}
</style>
