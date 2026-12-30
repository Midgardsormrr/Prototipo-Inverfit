<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(defineProps<{
  variant?: 'dark' | 'light' | 'gold'
  compact?: boolean
  size?: 'sm' | 'md' | 'lg' | 'xl' | number
  subtitle?: string
}>(), { variant: 'light', compact: false, size: 'md' })

const height = computed(() => typeof props.size === 'number' ? props.size : ({ sm: 20, md: 26, lg: 34, xl: 44 }[props.size]))
const logo = computed(() => props.variant === 'dark'
  ? '/brand/Logos_INVERFIT-03.png'
  : '/brand/Logos_INVERFIT_Mesa de trabajo 1.png')
</script>

<template>
  <div class="inline-flex items-center gap-2 select-none">
    <img v-if="compact" src="/brand/simbolo-inverfit.png" alt="INVERFIT" class="brand-logo" :style="{ height: `${height}px` }" />
    <img v-else :src="logo" alt="INVERFIT" class="brand-logo" :style="{ height: `${height}px` }" />
    <span v-if="subtitle" class="text-[10px] font-semibold uppercase tracking-wider px-1.5 py-0.5 rounded"
      :class="variant === 'dark' ? 'bg-[#24262B] text-[#CEA746]' : 'bg-[#CEA746]/10 text-[#805D0E]'">{{ subtitle }}</span>
  </div>
</template>

<style scoped>
.brand-logo { width: auto; max-width: 100%; object-fit: contain; }
</style>
