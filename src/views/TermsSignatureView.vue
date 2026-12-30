<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { CheckCircle2, RotateCcw, PenLine } from 'lucide-vue-next'
import { contractService } from '@/services/contracts'

const token = window.location.hash.slice(1)
const preview = ref<Awaited<ReturnType<typeof contractService.preview>>>()
const canvas = ref<HTMLCanvasElement>()
const accepted = ref(false)
const ink = ref(false)
const busy = ref(false)
const done = ref(false)
const error = ref('')
let pointer: number | undefined
let distance = 0
let previous = {x:0,y:0}

onMounted(async () => {
  try {
    preview.value = await contractService.preview(token)
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'No se pudo abrir la solicitud.'
  }
})

function draw(e: PointerEvent) {
  const pad = canvas.value!
  const rect = pad.getBoundingClientRect()
  const x = (e.clientX - rect.left) * pad.width / rect.width
  const y = (e.clientY - rect.top) * pad.height / rect.height
  if (e.type === 'pointerdown') {
    if (!e.isPrimary || busy.value) return
    pad.setPointerCapture(e.pointerId)
    pointer = e.pointerId
    previous = {x,y}
    return
  }
  if (pointer !== e.pointerId) return
  const ctx = pad.getContext('2d')!
  ctx.lineCap = 'round'
  ctx.lineWidth = 4
  ctx.strokeStyle = '#191A1D'
  ctx.beginPath()
  ctx.moveTo(previous.x,previous.y)
  ctx.lineTo(x,y)
  ctx.stroke()
  distance += Math.hypot(x-previous.x,y-previous.y)
  previous = {x,y}
  ink.value = distance > 28
}
function clear() {
  const pad = canvas.value!
  pad.getContext('2d')!.clearRect(0,0,pad.width,pad.height)
  distance = 0
  ink.value = false
}
async function submit() {
  if (busy.value || !accepted.value || !ink.value || !canvas.value) return
  busy.value = true
  error.value = ''
  try {
    await contractService.sign(token,canvas.value.toDataURL('image/png'),accepted.value)
    done.value = true
    history.replaceState(null,'',location.pathname)
  } catch (e) {
    error.value = e instanceof Error ? e.message : 'No se pudo registrar la firma.'
  } finally { busy.value = false }
}
</script>

<template>
  <main class="w-full max-w-2xl mx-auto px-3 py-6 sm:py-12">
    <header class="bg-[#191A1D] border-b-4 border-[#CEA549] rounded-t-xl flex justify-between items-center p-5 text-white">
      <span class="italic font-black tracking-wide text-xl">INVERFIT<span class="text-[#CEA549]"> ❯❯</span></span>
      <span class="text-xs font-semibold text-[#E5C47B]">{{ preview?.document.version }}</span>
    </header>
    <div class="bg-white p-5 sm:p-8 rounded-b-xl shadow-sm space-y-5">
      <div v-if="done" class="text-center space-y-4 py-8" role="status">
        <CheckCircle2 class="size-12 mx-auto text-emerald-700"/>
        <h1 class="text-xl font-bold">Firma registrada</h1>
        <p>Gracias, {{ preview?.name }}. Tu aceptación quedó registrada en INVERFIT.</p>
        <p class="text-sm text-stone-500">Puedes cerrar esta ventana.</p>
      </div>
      <form v-else-if="preview" @submit.prevent="submit" class="space-y-5">
        <h1 class="font-bold text-xl">{{ preview.document.title }}</h1>
        <p class="text-sm">Hola, <strong>{{ preview.name }}</strong>. Revisa el documento y firma al final. Tus datos de ingreso y sesiones actuales se conservan.</p>
        <article class="whitespace-pre-wrap break-words bg-[#FAF9F6] rounded-lg border border-stone-200 p-4 text-sm leading-relaxed">{{ preview.document.content }}</article>
        <label class="flex gap-3 text-sm items-start font-semibold">
          <input type="checkbox" v-model="accepted" class="size-5 accent-[#916C16] shrink-0" required/>
          He leído y acepto los términos y condiciones de INVERFIT, versión {{ preview.document.version }}.
        </label>
        <div>
          <div class="flex justify-between items-center text-sm mb-2">
            <span class="font-semibold">Firma con tu dedo o el mouse</span>
            <button type="button" @click="clear" class="flex items-center gap-1 text-[#805D0E] cursor-pointer" :disabled="busy"><RotateCcw class="size-4"/>Borrar</button>
          </div>
          <canvas ref="canvas" width="960" height="320" aria-label="Firma del alumno" class="w-full bg-white border border-stone-300 rounded-md touch-none cursor-crosshair"
            @pointerdown="draw" @pointermove="draw" @lostpointercapture="pointer=undefined" />
        </div>
        <button type="submit" :disabled="busy || !accepted || !ink" class="flex items-center justify-center gap-2 bg-[#CEA549] py-3 rounded-md w-full font-bold disabled:opacity-50 cursor-pointer">
          <PenLine class="size-4"/>{{ busy ? 'Guardando…' : 'Firmar y aceptar' }}
        </button>
        <p class="text-xs text-stone-500">Este enlace vence el {{ new Date(preview.expires).toLocaleString('es-CL') }}.</p>
      </form>
      <p v-else-if="!error">Abriendo documento…</p>
      <p v-if="error" class="text-sm bg-amber-50 p-3 rounded text-amber-900" role="alert">{{ error }}</p>
    </div>
  </main>
</template>
