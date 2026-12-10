<template>
  <section class="space-y-6">
    <header class="flex flex-wrap items-end justify-between gap-4 border-b border-zinc-200/80 pb-6">
      <div>
        <p class="text-[11px] font-semibold uppercase tracking-[0.18em] text-zinc-500">Persetujuan</p>
        <h1 class="mt-1.5 text-2xl font-bold tracking-tight text-zinc-950 sm:text-3xl">Proposal keluarga</h1>
      </div>
      <div
        v-if="isAdmin && pending.length"
        class="inline-flex items-center gap-2 rounded-full bg-amber-50 px-3.5 py-1.5 text-xs font-semibold text-amber-800 ring-1 ring-inset ring-amber-200"
      >
        <span class="h-1.5 w-1.5 rounded-full bg-amber-500" aria-hidden="true" />
        <span>{{ pending.length }} menunggu persetujuan</span>
      </div>
    </header>

    <form
      v-if="!isAdmin && family"
      class="grid gap-4 rounded-xl border border-zinc-200/90 bg-white p-6 md:grid-cols-4"
      @submit.prevent="submitProposal"
    >
      <div>
        <label for="proposal-wallet" class="mb-1.5 block text-xs font-medium text-zinc-700">Dompet</label>
        <select
          id="proposal-wallet"
          v-model="proposal.wallet_id"
          required
          class="h-10 w-full rounded-lg border border-zinc-200 bg-zinc-50/60 px-3 text-sm text-zinc-950 focus:border-zinc-900 focus:bg-white focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
        >
          <option value="" disabled>Pilih dompet</option>
          <option v-for="wallet in wallets" :key="wallet.id" :value="wallet.id">
            {{ wallet.name }} ({{ money(wallet.current_balance) }})
          </option>
        </select>
      </div>

      <div>
        <label for="proposal-title" class="mb-1.5 block text-xs font-medium text-zinc-700">Judul proposal</label>
        <input
          id="proposal-title"
          v-model="proposal.title"
          required
          minlength="3"
          placeholder="Contoh: Belanja bulanan"
          class="h-10 w-full rounded-lg border border-zinc-200 bg-zinc-50/60 px-3 text-sm text-zinc-950 placeholder:text-zinc-400 focus:border-zinc-900 focus:bg-white focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
        />
      </div>

      <div>
        <label for="proposal-type" class="mb-1.5 block text-xs font-medium text-zinc-700">Jenis permintaan</label>
        <select
          id="proposal-type"
          v-model="proposal.request_type"
          class="h-10 w-full rounded-lg border border-zinc-200 bg-zinc-50/60 px-3 text-sm text-zinc-950 focus:border-zinc-900 focus:bg-white focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
        >
          <option value="add_transaction">Tambah pengeluaran</option>
          <option value="edit_transaction">Edit transaksi</option>
          <option value="delete_transaction">Hapus transaksi</option>
        </select>
      </div>

      <div>
        <label for="proposal-amount" class="mb-1.5 block text-xs font-medium text-zinc-700">Jumlah</label>
        <input
          id="proposal-amount"
          v-model.number="proposal.amount"
          type="number"
          min="0"
          placeholder="0"
          class="h-10 w-full rounded-lg border border-zinc-200 bg-zinc-50/60 px-3 font-mono text-sm text-zinc-950 tabular-nums placeholder:text-zinc-400 focus:border-zinc-900 focus:bg-white focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
        />
      </div>

      <div class="md:col-span-3">
        <label for="proposal-description" class="mb-1.5 block text-xs font-medium text-zinc-700">Deskripsi</label>
        <input
          id="proposal-description"
          v-model="proposal.description"
          placeholder="Alasan atau rincian pengeluaran"
          class="h-10 w-full rounded-lg border border-zinc-200 bg-zinc-50/60 px-3 text-sm text-zinc-950 placeholder:text-zinc-400 focus:border-zinc-900 focus:bg-white focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
        />
      </div>

      <div class="flex items-end">
        <button
          type="submit"
          class="inline-flex h-10 w-full items-center justify-center rounded-lg bg-zinc-900 px-4 text-sm font-semibold text-white transition-colors hover:bg-zinc-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900 focus-visible:ring-offset-2"
        >
          Ajukan proposal
        </button>
      </div>
    </form>

    <div
      v-if="error"
      role="alert"
      class="rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700"
    >
      {{ error }}
    </div>

    <div
      v-if="!proposals.length"
      class="rounded-xl border border-dashed border-zinc-300 bg-white px-6 py-12 text-center"
    >
      <p class="text-sm font-medium text-zinc-700">Belum ada proposal</p>
      <p class="mt-1 text-xs text-zinc-500">Pengajuan perubahan atau pengeluaran dari anggota keluarga akan tampil di sini.</p>
    </div>

    <div v-else class="space-y-3">
      <article
        v-for="prop in proposals"
        :key="prop.id"
        class="rounded-xl border border-zinc-200/90 bg-white p-5 transition-colors hover:border-zinc-300"
      >
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div>
            <div class="flex flex-wrap items-center gap-2">
              <h2 class="text-sm font-semibold text-zinc-950">{{ prop.title }}</h2>
              <span class="rounded-md bg-zinc-100 px-2 py-0.5 text-[11px] font-medium text-zinc-600">
                {{ requestTypeLabel(prop.request_type) }}
              </span>
            </div>
            <p class="mt-1 text-xs leading-relaxed text-zinc-500">
              {{ prop.description || 'Tidak ada deskripsi' }}
            </p>
          </div>
          <span
            class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-semibold ring-1 ring-inset"
            :class="statusClass(prop.status)"
          >
            <span class="h-1.5 w-1.5 rounded-full" :class="statusDotClass(prop.status)" aria-hidden="true" />
            <span>{{ prop.status === 'pending' ? 'Menunggu' : prop.status === 'approved' ? 'Disetujui' : 'Ditolak' }}</span>
          </span>
        </div>

        <div class="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-zinc-100 pt-4">
          <strong class="font-mono text-base font-semibold text-zinc-950 tabular-nums">
            {{ money(prop.amount) }}
          </strong>
          <div v-if="isAdmin && prop.status === 'pending'" class="flex items-center gap-2">
            <button
              type="button"
              class="inline-flex h-8 items-center rounded-lg bg-emerald-600 px-3 text-xs font-semibold text-white transition-colors hover:bg-emerald-700 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-emerald-600 focus-visible:ring-offset-2"
              @click="decide(prop.id, true)"
            >
              Setujui
            </button>
            <button
              type="button"
              class="inline-flex h-8 items-center rounded-lg border border-red-200 bg-white px-3 text-xs font-medium text-red-600 transition-colors hover:bg-red-50 hover:text-red-700 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-red-600 focus-visible:ring-offset-2"
              @click="decide(prop.id, false)"
            >
              Tolak
            </button>
          </div>
        </div>
      </article>
    </div>
  </section>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { approveProposal, createProposal, getFamily, getProposals, getWallets, rejectProposal } from '../../services/api'
import { useAuthStore } from '../../stores/auth'

const proposals = ref([])
const wallets = ref([])
const family = ref(null)
const error = ref('')
const authStore = useAuthStore()
const proposal = ref({ wallet_id: '', title: '', amount: 0, description: '', request_type: 'add_transaction' })

const isAdmin = computed(() => authStore.user?.role === 'admin' || family.value?.members?.some(member => member.user_id === authStore.user?.id && member.role === 'admin'))
const pending = computed(() => proposals.value.filter(p => p.status === 'pending'))
const money = value => new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', maximumFractionDigits: 0 }).format(value || 0)

function requestTypeLabel(type) {
  if (type === 'edit_transaction') return 'Edit transaksi'
  if (type === 'delete_transaction') return 'Hapus transaksi'
  return 'Tambah pengeluaran'
}

const statusClass = status => {
  if (status === 'approved') return 'bg-emerald-50 text-emerald-700 ring-emerald-200'
  if (status === 'rejected') return 'bg-red-50 text-red-700 ring-red-200'
  return 'bg-amber-50 text-amber-700 ring-amber-200'
}

const statusDotClass = status => {
  if (status === 'approved') return 'bg-emerald-500'
  if (status === 'rejected') return 'bg-red-500'
  return 'bg-amber-500'
}

async function load() {
  error.value = ''
  try {
    const [f, p, w] = await Promise.all([getFamily(), getProposals(), getWallets()])
    family.value = f.data
    proposals.value = p.data || []
    wallets.value = w.data || []
  } catch (loadError) {
    error.value = loadError.message
  }
}

async function submitProposal() {
  error.value = ''
  try {
    await createProposal(proposal.value)
    proposal.value = { wallet_id: '', title: '', amount: 0, description: '', request_type: 'add_transaction' }
    await load()
  } catch (submitError) {
    error.value = submitError.message
  }
}

async function decide(id, approve) {
  error.value = ''
  try {
    await (approve ? approveProposal(id) : rejectProposal(id))
    await load()
  } catch (actionError) {
    error.value = actionError.message
  }
}

onMounted(load)
</script>
