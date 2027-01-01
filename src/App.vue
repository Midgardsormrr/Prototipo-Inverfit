<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useRoute } from 'vue-router'
import Sidebar from '@/components/layout/Sidebar.vue'
import TopNavbar from '@/components/layout/TopNavbar.vue'
import ToastContainer from '@/components/ui/ToastContainer.vue'
import { useAuthStore } from '@/stores/auth'

const route = useRoute()
const auth = useAuthStore()
const isPublicRoute = computed(() => !!route.meta?.public)
const mobileOpen = ref(false)
let accessTimer: number | undefined
let checkingAccess = false
async function checkAccess() {
  if (checkingAccess || auth.user?.role !== 'Coach' || route.meta.public) return
  checkingAccess = true
  try { await auth.restore() } catch { /* Reintentar en la siguiente comprobación. */ }
  finally { checkingAccess = false }
}
function refreshAfterAccessChange() {
  window.location.replace(auth.isAuthenticated ? auth.home() : '/login')
}
onMounted(() => {
  window.addEventListener('focus', checkAccess)
  window.addEventListener('inverfit:access-check', checkAccess)
  window.addEventListener('inverfit:access-changed', refreshAfterAccessChange)
  accessTimer = window.setInterval(checkAccess, 5000)
})
onUnmounted(() => {
  window.removeEventListener('focus', checkAccess)
  window.removeEventListener('inverfit:access-check', checkAccess)
  window.removeEventListener('inverfit:access-changed', refreshAfterAccessChange)
  if (accessTimer) window.clearInterval(accessTimer)
})

function toggleMobile() {
  mobileOpen.value = !mobileOpen.value
}

function closeMobile() {
  mobileOpen.value = false
}
</script>

<template>
  <!-- Public Full-Page View (e.g. Student Onboarding / Consent) -->
  <div v-if="isPublicRoute" class="min-h-screen bg-[#F5F3EE] text-[#232321] flex flex-col font-sans">
    <router-view v-slot="{ Component }">
      <transition name="fade" mode="out-in">
        <component :is="Component" />
      </transition>
    </router-view>
  </div>

  <!-- Coach Dashboard View (Sidebar + TopNavbar) -->
  <div v-else class="min-h-screen bg-[#F5F3EE] text-[#232321] flex flex-col font-sans">
    <!-- Sidebar -->
    <Sidebar :mobile-open="mobileOpen" @close-mobile="closeMobile" />

    <!-- Backdrop for mobile drawer -->
    <div
      v-if="mobileOpen"
      @click="closeMobile"
      class="fixed inset-0 bg-black/40 z-30 md:hidden backdrop-blur-xs transition-opacity"
    ></div>

    <!-- Main Container -->
    <div class="flex-1 flex flex-col md:pl-[232px] transition-all">
      <TopNavbar @toggle-mobile="toggleMobile" />

      <main class="flex-1 p-4 sm:p-6 lg:p-8">
        <router-view v-slot="{ Component }">
          <transition name="fade" mode="out-in">
            <component :is="Component" />
          </transition>
        </router-view>
      </main>
    </div>

    <!-- Global Toast Notifications -->
    <ToastContainer />
  </div>
</template>

<style scoped>
.fade-enter-active,
.fade-leave-active {
  transition: opacity 0.15s ease;
}

.fade-enter-from,
.fade-leave-to {
  opacity: 0;
}
</style>
