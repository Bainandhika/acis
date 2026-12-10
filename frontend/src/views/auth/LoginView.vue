<template>
  <div class="flex min-h-screen flex-col items-center justify-center bg-zinc-50 px-4 py-12">
    <div class="w-full max-w-[400px]">
      <div class="rounded-2xl border border-zinc-200/90 bg-white p-8 shadow-xs">
        <div class="mb-8 flex flex-col items-center text-center">
          <div class="mb-5 flex h-14 w-14 items-center justify-center rounded-2xl border border-zinc-200 bg-zinc-50">
            <img
              src="../../assets/logo-acis.png"
              alt="ACIS Logo"
              class="h-9 w-9 object-contain"
              fetchpriority="high"
              width="36"
              height="36"
            />
          </div>
          <p class="text-[11px] font-semibold uppercase tracking-[0.18em] text-zinc-500">
            ACIS Family Finance
          </p>
          <h1 class="mt-2 text-2xl font-bold tracking-tight text-zinc-950">
            Masuk ke ACIS
          </h1>
          <p class="mt-1.5 text-sm text-zinc-500">
            Kelola arus kas keluarga secara ringkas dan transparan.
          </p>
        </div>

        <div class="space-y-3">
          <div
            v-if="error"
            role="alert"
            class="rounded-xl border border-red-200 bg-red-50 px-3.5 py-2.5 text-xs font-medium text-red-700"
          >
            {{ error }}
          </div>

          <template v-if="hasSupabaseConfig">
            <button
              type="button"
              :disabled="loading"
              class="flex h-11 w-full items-center justify-center gap-3 rounded-xl border border-zinc-200 bg-white px-4 text-sm font-semibold text-zinc-800 transition-colors hover:border-zinc-300 hover:bg-zinc-50 active:bg-zinc-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900 focus-visible:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-60"
              @click="handleGoogleLogin"
            >
              <svg class="h-4 w-4 shrink-0" viewBox="0 0 24 24" aria-hidden="true">
                <path
                  fill="#4285F4"
                  d="M23.745 12.27c0-.7-.06-1.4-.19-2.07H12v4.51h6.6c-.29 1.52-1.14 2.82-2.4 3.68v3.05h3.88c2.27-2.09 3.665-5.17 3.665-9.17z"
                />
                <path
                  fill="#34A853"
                  d="M12 24c3.24 0 5.95-1.08 7.93-2.91l-3.88-3.05c-1.08.72-2.45 1.16-4.05 1.16-3.12 0-5.77-2.1-6.72-4.93H1.25v3.15C3.26 21.36 7.34 24 12 24z"
                />
                <path
                  fill="#FBBC05"
                  d="M5.28 14.27c-.25-.72-.38-1.49-.38-2.27s.13-1.55.38-2.27V6.58H1.25C.45 8.18 0 10.03 0 12s.45 3.82 1.25 5.42l4.03-3.15z"
                />
                <path
                  fill="#EA4335"
                  d="M12 4.75c1.77 0 3.35.61 4.6 1.8l3.42-3.42C17.95 1.19 15.24 0 12 0 7.34 0 3.26 2.64 1.25 6.58l4.03 3.15c.95-2.83 3.6-4.98 6.72-4.98z"
                />
              </svg>
              <span>{{ loading ? 'Menghubungkan...' : 'Lanjutkan dengan Google' }}</span>
            </button>
          </template>

          <template v-else>
            <div class="rounded-xl border border-emerald-200/80 bg-emerald-50/70 px-3.5 py-3 text-xs leading-relaxed text-emerald-900">
              <span class="font-semibold">Mode Demo Lokal</span> — Uji alur aplikasi dengan sesi ES256 &amp; RLS tanpa kredensial Supabase.
            </div>
            <button
              type="button"
              :disabled="loading"
              class="flex h-11 w-full items-center justify-center rounded-xl bg-zinc-900 px-4 text-sm font-semibold text-white transition-colors hover:bg-zinc-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900 focus-visible:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-60"
              @click="handleDemoLogin('admin')"
            >
              {{ loading ? 'Menyiapkan workspace...' : 'Masuk Demo Lokal (Admin)' }}
            </button>
            <button
              type="button"
              :disabled="loading"
              class="flex h-11 w-full items-center justify-center rounded-xl border border-zinc-200 bg-white px-4 text-sm font-semibold text-zinc-700 transition-colors hover:border-zinc-300 hover:bg-zinc-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900 focus-visible:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-60"
              @click="handleDemoLogin('member')"
            >
              Masuk Demo Lokal (Member)
            </button>
          </template>
        </div>

        <p class="mt-6 border-t border-zinc-100 pt-5 text-center text-xs text-zinc-400">
          Dengan masuk, Anda menyetujui kebijakan privasi dan keamanan ACIS.
        </p>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { hasSupabaseConfig } from '../../lib/supabase'
import { useAuthStore } from '../../stores/auth'

const router = useRouter()
const authStore = useAuthStore()

const loading = ref(false)
const error = ref('')

onMounted(async () => {
  await authStore.init()
  if (authStore.isAuthenticated) {
    router.replace('/')
  }
})

async function handleGoogleLogin() {
  error.value = ''
  loading.value = true
  try {
    await authStore.signInWithGoogle()
  } catch (err) {
    error.value = err.message || 'Gagal memulai login dengan Google'
    loading.value = false
  }
}

async function handleDemoLogin(role) {
  error.value = ''
  loading.value = true
  try {
    await authStore.signInDemo(role)
    router.replace('/')
  } catch (err) {
    error.value = err.message || 'Gagal masuk mode demo lokal'
  } finally {
    loading.value = false
  }
}
</script>
