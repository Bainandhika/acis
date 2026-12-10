<template>
  <section class="space-y-8">
    <header class="flex flex-wrap items-end justify-between gap-4 border-b border-zinc-200/80 pb-6">
      <div>
        <p class="text-[11px] font-semibold uppercase tracking-[0.18em] text-zinc-500">Ringkasan</p>
        <h1 class="mt-1.5 text-2xl font-bold tracking-tight text-zinc-950 sm:text-3xl">
          {{ loading ? 'Memuat...' : (family?.name || 'Keluarga Anda') }}
        </h1>
      </div>
      <router-link
        v-if="family"
        to="/transaksi"
        class="inline-flex h-9 items-center gap-2 rounded-lg bg-zinc-900 px-3.5 text-xs font-semibold text-white transition-colors hover:bg-zinc-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900 focus-visible:ring-offset-2"
      >
        <span>Lihat Transaksi</span>
        <svg class="h-3.5 w-3.5" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24" aria-hidden="true">
          <path stroke-linecap="round" stroke-linejoin="round" d="M9 5l7 7-7 7" />
        </svg>
      </router-link>
    </header>

    <div v-if="loading" class="grid gap-4 md:grid-cols-3" aria-busy="true">
      <div v-for="n in 3" :key="n" class="h-28 animate-pulse rounded-xl border border-zinc-200 bg-white p-5" />
    </div>

    <div
      v-else-if="!family"
      class="rounded-2xl border border-zinc-200 bg-white p-8 text-center shadow-xs sm:p-10"
    >
      <div class="mx-auto mb-4 flex h-11 w-11 items-center justify-center rounded-xl border border-zinc-200 bg-zinc-50 text-zinc-700">
        <svg class="h-5 w-5" fill="none" stroke="currentColor" stroke-width="1.75" viewBox="0 0 24 24" aria-hidden="true">
          <path stroke-linecap="round" stroke-linejoin="round" d="M17 20h5v-2a3 3 0 00-5.356-1.857M17 20H7m10 0v-2c0-.656-.126-1.283-.356-1.857M7 20H2v-2a3 3 0 015.356-1.857M7 20v-2c0-.656.126-1.283.356-1.857m0 0a5.002 5.002 0 019.288 0M15 7a3 3 0 11-6 0 3 3 0 016 0z" />
        </svg>
      </div>
      <h2 class="text-lg font-semibold text-zinc-950">Anda belum bergabung dengan keluarga</h2>
      <p class="mx-auto mt-1.5 max-w-md text-sm text-zinc-500">
        Buat ruang keluarga baru atau masukkan kode undangan untuk mulai mencatat keuangan bersama.
      </p>
      <router-link
        to="/keluarga"
        class="mt-6 inline-flex h-10 items-center justify-center rounded-xl bg-zinc-900 px-5 text-sm font-semibold text-white transition-colors hover:bg-zinc-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900 focus-visible:ring-offset-2"
      >
        Buka Menu Keluarga
      </router-link>
    </div>

    <template v-else>
      <div class="grid gap-4 md:grid-cols-3">
        <article
          v-for="card in cards"
          :key="card.label"
          class="rounded-xl border border-zinc-200/90 bg-white p-5 transition-colors hover:border-zinc-300"
        >
          <div class="flex items-center justify-between gap-2">
            <p class="text-xs font-medium text-zinc-500">{{ card.label }}</p>
            <span
              class="flex h-7 w-7 items-center justify-center rounded-lg"
              :class="card.iconClass"
              aria-hidden="true"
            >
              <svg v-if="card.kind === 'income'" class="h-3.5 w-3.5" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" d="M19 14l-7 7m0 0l-7-7m7 7V3" />
              </svg>
              <svg v-else-if="card.kind === 'expense'" class="h-3.5 w-3.5" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" d="M5 10l7-7m0 0l7 7m-7-7v18" />
              </svg>
              <svg v-else class="h-3.5 w-3.5" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" d="M3 10h18M7 15h1m4 0h1m-7 4h12a3 3 0 003-3V8a3 3 0 00-3-3H6a3 3 0 00-3 3v8a3 3 0 003 3z" />
              </svg>
            </span>
          </div>
          <p class="mt-3 font-mono text-2xl font-semibold tracking-tight text-zinc-950 tabular-nums">
            {{ money(card.value) }}
          </p>
        </article>
      </div>

      <div class="grid gap-6 lg:grid-cols-[1fr_1.6fr]">
        <div class="flex flex-col justify-between rounded-xl bg-zinc-950 p-6 text-white">
          <div>
            <p class="text-xs font-medium uppercase tracking-[0.16em] text-zinc-400">
              Kode undangan keluarga
            </p>
            <p class="mt-3 font-mono text-3xl font-semibold tracking-[0.22em] text-white">
              {{ family?.invite_code || '-' }}
            </p>
            <p class="mt-2 text-xs leading-relaxed text-zinc-400">
              Bagikan kode ini kepada anggota keluarga agar dapat bergabung ke workspace.
            </p>
          </div>
          <div v-if="family?.invite_code" class="mt-6">
            <button
              type="button"
              class="inline-flex h-8 items-center gap-1.5 rounded-lg border border-white/15 bg-white/10 px-3 text-xs font-medium text-white transition-colors hover:bg-white/15 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white focus-visible:ring-offset-2 focus-visible:ring-offset-zinc-950"
              @click="copyInviteCode"
            >
              <svg class="h-3.5 w-3.5" fill="none" stroke="currentColor" stroke-width="1.75" viewBox="0 0 24 24" aria-hidden="true">
                <path stroke-linecap="round" stroke-linejoin="round" d="M8 16H6a2 2 0 01-2-2V6a2 2 0 012-2h8a2 2 0 012 2v2m-6 12h8a2 2 0 002-2v-8a2 2 0 00-2-2h-8a2 2 0 00-2 2v8a2 2 0 002 2z" />
              </svg>
              <span>{{ copied ? 'Tersalin' : 'Salin kode' }}</span>
            </button>
          </div>
        </div>

        <div class="rounded-xl border border-zinc-200/90 bg-white p-6">
          <div class="flex items-center justify-between gap-3">
            <div class="flex items-center gap-2.5">
              <h2 class="text-sm font-semibold text-zinc-950">Notifikasi &amp; Aktivitas</h2>
              <span
                v-if="unreadCount > 0"
                class="rounded-full bg-amber-50 px-2.5 py-0.5 text-xs font-semibold text-amber-700 ring-1 ring-inset ring-amber-200"
              >
                {{ unreadCount }} baru
              </span>
            </div>
            <button
              v-if="unreadCount > 0"
              type="button"
              class="rounded-lg border border-zinc-200 px-2.5 py-1 text-xs font-medium text-zinc-600 transition-colors hover:bg-zinc-50 hover:text-zinc-950 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900 focus-visible:ring-offset-2"
              @click="markAllRead"
            >
              Tandai dibaca
            </button>
          </div>

          <p v-if="notificationsDegraded" class="mt-4 text-xs text-zinc-500">
            Layanan notifikasi sementara tidak terjangkau (fail-open).
          </p>
          <p v-else-if="notifications.length === 0" class="mt-6 py-4 text-center text-sm text-zinc-500">
            Belum ada notifikasi aktivitas terbaru.
          </p>
          <ul v-else class="mt-4 divide-y divide-zinc-100">
            <li v-for="item in notifications" :key="item.id" class="py-3 first:pt-1 last:pb-0">
              <div class="flex items-start justify-between gap-3">
                <div class="flex items-start gap-2.5">
                  <span
                    class="mt-1.5 h-1.5 w-1.5 shrink-0 rounded-full"
                    :class="item.is_read ? 'bg-zinc-300' : 'bg-emerald-500'"
                    aria-hidden="true"
                  />
                  <div>
                    <p
                      class="text-sm font-medium"
                      :class="item.is_read ? 'text-zinc-700' : 'text-zinc-950 font-semibold'"
                    >
                      {{ item.title }}
                    </p>
                    <p class="mt-0.5 text-xs text-zinc-500">{{ item.message }}</p>
                  </div>
                </div>
                <span class="shrink-0 rounded-md bg-zinc-100 px-2 py-0.5 font-mono text-[11px] text-zinc-500">
                  {{ item.event_type }}
                </span>
              </div>
            </li>
          </ul>
        </div>
      </div>
    </template>
  </section>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { getFamily, getNotifications, getTransactions, getWallets, markAllNotificationsRead } from '../../services/api'

const family = ref(null)
const loading = ref(true)
const transactions = ref([])
const wallets = ref([])
const notifications = ref([])
const unreadCount = ref(0)
const notificationsDegraded = ref(false)
const copied = ref(false)

const money = (value) => new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', maximumFractionDigits: 0 }).format(value || 0)

const cards = computed(() => [{
  kind: 'income',
  label: 'Pendapatan bulan ini',
  value: transactions.value.filter(t => t.type === 'income').reduce((s, t) => s + t.amount, 0),
  iconClass: 'bg-emerald-50 text-emerald-700'
}, {
  kind: 'expense',
  label: 'Pengeluaran bulan ini',
  value: transactions.value.filter(t => t.type === 'expense').reduce((s, t) => s + t.amount, 0),
  iconClass: 'bg-red-50 text-red-600'
}, {
  kind: 'wallet',
  label: 'Saldo dompet',
  value: wallets.value.reduce((s, w) => s + w.current_balance, 0),
  iconClass: 'bg-zinc-100 text-zinc-700'
}])

async function copyInviteCode() {
  if (!family.value?.invite_code || typeof navigator === 'undefined' || !navigator.clipboard) return
  try {
    await navigator.clipboard.writeText(family.value.invite_code)
    copied.value = true
    setTimeout(() => { copied.value = false }, 2000)
  } catch {
    // Ignore clipboard permission errors silently
  }
}

async function loadNotifications() {
  try {
    const res = await getNotifications()
    notifications.value = (res.data || []).slice(0, 6)
    unreadCount.value = res.unread_count || 0
    notificationsDegraded.value = Boolean(res.degraded)
  } catch {
    notificationsDegraded.value = true
  }
}

async function markAllRead() {
  try {
    await markAllNotificationsRead()
    unreadCount.value = 0
    notifications.value = notifications.value.map(n => ({ ...n, is_read: true }))
  } catch (err) {
    console.error('Failed to mark notifications read:', err)
  }
}

onMounted(async () => {
  try {
    const f = await getFamily()
    family.value = f.data
    if (!family.value) {
      return
    }
    const [t, w] = await Promise.all([
      getTransactions(new Date().getFullYear(), new Date().getMonth() + 1).catch(() => ({ data: [] })),
      getWallets().catch(() => ({ data: [] })),
      loadNotifications()
    ])
    transactions.value = t.data || []
    wallets.value = w.data || []
  } catch (err) {
    console.error('Failed to load dashboard data:', err)
  } finally {
    loading.value = false
  }
})
</script>
