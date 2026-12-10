<template>
  <section>
    <div class="mb-6">
      <p class="text-sm font-semibold uppercase tracking-widest text-emerald-600">Ringkasan keluarga</p>
      <h2 class="mt-1 text-3xl font-bold">{{ family?.name || 'Memuat...' }}</h2>
    </div>
    <div v-if="!family" class="rounded-xl border border-blue-200 bg-blue-50 p-6 text-center shadow-sm">
      <h3 class="text-lg font-semibold text-blue-900">Anda belum bergabung dengan keluarga</h3>
      <p class="mt-1 text-sm text-blue-700">Buat keluarga baru atau gabung menggunakan kode undangan untuk mulai mencatat keuangan.</p>
      <router-link to="/keluarga" class="mt-4 inline-block rounded-lg bg-blue-600 px-4 py-2 text-sm font-semibold text-white transition hover:bg-blue-700">
        Buka Menu Keluarga
      </router-link>
    </div>
    <template v-else>
      <div class="grid gap-4 md:grid-cols-3">
        <article v-for="card in cards" :key="card.label"
          class="rounded-lg border border-slate-200 bg-white p-5 shadow-sm">
          <p class="text-sm text-slate-500">{{ card.label }}</p>
          <p class="mt-2 text-2xl font-bold">{{ money(card.value) }}</p>
        </article>
      </div>

      <div class="mt-6 grid gap-5 lg:grid-cols-[1fr_1.5fr]">
        <div class="rounded-lg bg-slate-900 p-6 text-white">
          <p class="text-sm text-slate-300">Kode undangan keluarga</p>
          <p class="mt-2 text-3xl font-bold tracking-[0.25em]">{{ family?.invite_code || '-' }}</p>
        </div>

        <div class="rounded-lg border border-slate-200 bg-white p-5 shadow-sm">
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-2">
              <h3 class="font-semibold text-slate-800">Notifikasi & Aktivitas Terbaru</h3>
              <span v-if="unreadCount > 0"
                class="rounded-full bg-amber-100 px-2.5 py-0.5 text-xs font-semibold text-amber-800">
                {{ unreadCount }} baru
              </span>
            </div>
            <button v-if="unreadCount > 0" type="button"
              class="rounded border border-slate-200 px-2.5 py-1 text-xs font-medium text-slate-600 hover:bg-slate-50"
              @click="markAllRead">
              Tandai dibaca
            </button>
          </div>

          <p v-if="notificationsDegraded" class="mt-2 text-xs text-slate-400">
            Layanan notifikasi sementara tidak terjangkau (fail-open).
          </p>
          <p v-else-if="notifications.length === 0" class="mt-3 text-sm text-slate-500">
            Belum ada notifikasi aktivitas terbaru.
          </p>
          <ul v-else class="mt-3 divide-y divide-slate-100">
            <li v-for="item in notifications" :key="item.id" class="py-2.5">
              <div class="flex items-center justify-between gap-2">
                <span class="text-sm font-semibold text-slate-800" :class="{ 'text-emerald-700': !item.is_read }">
                  {{ item.title }}
                </span>
                <span class="shrink-0 rounded bg-slate-100 px-2 py-0.5 text-[11px] text-slate-500">
                  {{ item.event_type }}
                </span>
              </div>
              <p class="mt-0.5 text-xs text-slate-600">{{ item.message }}</p>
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
const transactions = ref([])
const wallets = ref([])
const notifications = ref([])
const unreadCount = ref(0)
const notificationsDegraded = ref(false)

const money = (value) => new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', maximumFractionDigits: 0 }).format(value || 0)
const cards = computed(() => [{
  label: 'Pendapatan bulan ini',
  value: transactions.value.filter(t => t.type === 'income').reduce((s, t) => s + t.amount, 0)
}, {
  label: 'Pengeluaran bulan ini',
  value: transactions.value.filter(t => t.type === 'expense').reduce((s, t) => s + t.amount, 0)
}, {
  label: 'Saldo dompet',
  value: wallets.value.reduce((s, w) => s + w.current_balance, 0)
}])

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
  }
})
</script>
