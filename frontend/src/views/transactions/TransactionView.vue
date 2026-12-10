<template>
  <section class="space-y-6">
    <header class="flex flex-wrap items-end justify-between gap-4 border-b border-zinc-200/80 pb-6">
      <div>
        <p class="text-[11px] font-semibold uppercase tracking-[0.18em] text-zinc-500">Arus kas</p>
        <h1 class="mt-1.5 text-2xl font-bold tracking-tight text-zinc-950 sm:text-3xl">Transaksi</h1>
      </div>
      <button
        type="button"
        class="inline-flex h-10 items-center gap-2 rounded-lg bg-zinc-900 px-4 text-sm font-semibold text-white transition-colors hover:bg-zinc-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900 focus-visible:ring-offset-2"
        @click="open = !open"
      >
        <svg v-if="!open" class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24" aria-hidden="true">
          <path stroke-linecap="round" stroke-linejoin="round" d="M12 4v16m8-8H4" />
        </svg>
        <span>{{ open ? 'Tutup form' : 'Tambah transaksi' }}</span>
      </button>
    </header>

    <form
      v-if="open"
      class="grid gap-4 rounded-xl border border-zinc-200/90 bg-white p-6 md:grid-cols-4"
      @submit.prevent="save"
    >
      <div>
        <label for="transaction-type" class="mb-1.5 block text-xs font-medium text-zinc-700">
          Jenis transaksi
        </label>
        <select
          id="transaction-type"
          v-model="form.type"
          class="h-10 w-full rounded-lg border border-zinc-200 bg-zinc-50/60 px-3 text-sm text-zinc-950 focus:border-zinc-900 focus:bg-white focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
        >
          <option value="income">Pendapatan</option>
          <option value="expense">Pengeluaran</option>
          <option value="allocation">Alokasi Antar Dompet</option>
        </select>
      </div>

      <div v-if="form.type !== 'allocation'">
        <label for="transaction-wallet" class="mb-1.5 block text-xs font-medium text-zinc-700">
          {{ form.type === 'income' ? 'Dompet Tujuan' : 'Dompet' }}
        </label>
        <select
          id="transaction-wallet"
          v-model="form.wallet_id"
          required
          class="h-10 w-full rounded-lg border border-zinc-200 bg-zinc-50/60 px-3 text-sm text-zinc-950 focus:border-zinc-900 focus:bg-white focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
        >
          <option value="" disabled>Pilih dompet</option>
          <option v-for="wallet in wallets" :key="wallet.id" :value="wallet.id">
            {{ wallet.name }} ({{ money(wallet.current_balance) }})
          </option>
        </select>
      </div>

      <template v-else>
        <div>
          <label for="source-wallet" class="mb-1.5 block text-xs font-medium text-zinc-700">Dompet Asal</label>
          <select
            id="source-wallet"
            v-model="form.wallet_id"
            required
            class="h-10 w-full rounded-lg border border-zinc-200 bg-zinc-50/60 px-3 text-sm text-zinc-950 focus:border-zinc-900 focus:bg-white focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
          >
            <option value="" disabled>Pilih dompet asal</option>
            <option v-for="wallet in wallets" :key="wallet.id" :value="wallet.id">
              {{ wallet.name }} ({{ money(wallet.current_balance) }})
            </option>
          </select>
        </div>
        <div>
          <label for="target-wallet" class="mb-1.5 block text-xs font-medium text-zinc-700">Dompet Tujuan</label>
          <select
            id="target-wallet"
            v-model="form.target_wallet_id"
            required
            class="h-10 w-full rounded-lg border border-zinc-200 bg-zinc-50/60 px-3 text-sm text-zinc-950 focus:border-zinc-900 focus:bg-white focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
          >
            <option value="" disabled>Pilih dompet tujuan</option>
            <option
              v-for="wallet in wallets.filter(w => w.id !== form.wallet_id)"
              :key="wallet.id"
              :value="wallet.id"
            >
              {{ wallet.name }} ({{ money(wallet.current_balance) }})
            </option>
          </select>
        </div>
      </template>

      <div>
        <label for="transaction-amount" class="mb-1.5 block text-xs font-medium text-zinc-700">Jumlah</label>
        <input
          id="transaction-amount"
          v-model.number="form.amount"
          required
          min="1"
          type="number"
          placeholder="0"
          class="h-10 w-full rounded-lg border border-zinc-200 bg-zinc-50/60 px-3 font-mono text-sm text-zinc-950 tabular-nums placeholder:text-zinc-400 focus:border-zinc-900 focus:bg-white focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
        />
      </div>

      <div class="md:col-span-4">
        <label for="transaction-description" class="mb-1.5 block text-xs font-medium text-zinc-700">Catatan</label>
        <input
          id="transaction-description"
          v-model="form.description"
          placeholder="Tambahkan keterangan transaksi (opsional)"
          class="h-10 w-full rounded-lg border border-zinc-200 bg-zinc-50/60 px-3 text-sm text-zinc-950 placeholder:text-zinc-400 focus:border-zinc-900 focus:bg-white focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
        />
      </div>

      <div class="flex justify-end gap-2 md:col-span-4">
        <button
          type="button"
          class="inline-flex h-10 items-center justify-center rounded-lg border border-zinc-200 bg-white px-4 text-sm font-medium text-zinc-700 transition-colors hover:bg-zinc-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900 focus-visible:ring-offset-2"
          @click="open = false"
        >
          Batal
        </button>
        <button
          type="submit"
          class="inline-flex h-10 items-center justify-center rounded-lg bg-zinc-900 px-5 text-sm font-semibold text-white transition-colors hover:bg-zinc-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900 focus-visible:ring-offset-2"
        >
          Simpan transaksi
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

    <div class="overflow-hidden rounded-xl border border-zinc-200/90 bg-white">
      <div
        v-for="transaction in transactions"
        :key="transaction.id"
        class="flex flex-wrap items-center justify-between gap-4 border-b border-zinc-100 px-5 py-4 transition-colors last:border-0 hover:bg-zinc-50/70"
      >
        <div class="flex items-center gap-3.5">
          <span
            class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg"
            :class="typeBadgeClass(transaction.type)"
            aria-hidden="true"
          >
            <svg v-if="transaction.type === 'income'" class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" d="M19 14l-7 7m0 0l-7-7m7 7V3" />
            </svg>
            <svg v-else-if="transaction.type === 'expense'" class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" d="M5 10l7-7m0 0l7 7m-7-7v18" />
            </svg>
            <svg v-else class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" d="M8 7h12m0 0l-4-4m4 4l-4 4m0 6H4m0 0l4 4m-4-4l4-4" />
            </svg>
          </span>
          <div>
            <p class="text-sm font-semibold text-zinc-950">
              {{ transaction.description || 'Transaksi' }}
            </p>
            <p class="mt-0.5 text-xs text-zinc-500">
              {{ typeLabel(transaction.type) }} &middot; {{ new Date(transaction.created_at).toLocaleDateString('id-ID') }}
            </p>
          </div>
        </div>

        <div class="flex items-center gap-4">
          <strong
            class="font-mono text-sm font-semibold tabular-nums"
            :class="transaction.type === 'expense'
              ? 'text-red-600'
              : transaction.type === 'income'
                ? 'text-emerald-600'
                : 'text-blue-600'"
          >
            {{ transaction.type === 'expense' ? '-' : transaction.type === 'income' ? '+' : '↔ ' }}{{ money(transaction.amount) }}
          </strong>
          <div class="flex items-center gap-1.5">
            <button
              type="button"
              class="inline-flex h-8 items-center rounded-lg border border-zinc-200 bg-white px-2.5 text-xs font-medium text-zinc-700 transition-colors hover:bg-zinc-50 hover:text-zinc-950 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900 focus-visible:ring-offset-2"
              @click="openEdit(transaction)"
            >
              Edit
            </button>
            <button
              type="button"
              class="inline-flex h-8 items-center rounded-lg border border-red-200 bg-white px-2.5 text-xs font-medium text-red-600 transition-colors hover:bg-red-50 hover:text-red-700 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-red-600 focus-visible:ring-offset-2"
              @click="remove(transaction.id)"
            >
              Hapus
            </button>
          </div>
        </div>
      </div>

      <div v-if="!transactions.length" class="px-6 py-12 text-center">
        <p class="text-sm font-medium text-zinc-700">Belum ada transaksi bulan ini</p>
        <p class="mt-1 text-xs text-zinc-500">Catat pendapatan, pengeluaran, atau alokasi antar dompet.</p>
      </div>
    </div>

    <div
      v-if="editor.open"
      role="dialog"
      aria-modal="true"
      aria-labelledby="edit-tx-title"
      class="fixed inset-0 z-50 flex items-center justify-center bg-zinc-950/40 p-4 backdrop-blur-[2px]"
      @click.self="closeEdit"
    >
      <form
        class="w-full max-w-md rounded-2xl border border-zinc-200 bg-white p-6 shadow-lg"
        @submit.prevent="saveEdit"
      >
        <div class="flex items-center justify-between">
          <h2 id="edit-tx-title" class="text-base font-semibold text-zinc-950">Edit transaksi</h2>
          <button
            type="button"
            aria-label="Tutup modal"
            class="inline-flex h-8 w-8 items-center justify-center rounded-lg text-zinc-400 transition-colors hover:bg-zinc-100 hover:text-zinc-700 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900"
            @click="closeEdit"
          >
            <svg class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24" aria-hidden="true">
              <path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12" />
            </svg>
          </button>
        </div>

        <div class="mt-5 space-y-4">
          <div>
            <label for="edit-tx-amount" class="mb-1.5 block text-xs font-medium text-zinc-700">Jumlah</label>
            <input
              id="edit-tx-amount"
              v-model.number="editor.amount"
              type="number"
              min="1"
              required
              class="h-10 w-full rounded-lg border border-zinc-200 bg-zinc-50/60 px-3 font-mono text-sm text-zinc-950 tabular-nums focus:border-zinc-900 focus:bg-white focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
            />
          </div>
          <div>
            <label for="edit-tx-description" class="mb-1.5 block text-xs font-medium text-zinc-700">Catatan transaksi</label>
            <input
              id="edit-tx-description"
              v-model="editor.description"
              class="h-10 w-full rounded-lg border border-zinc-200 bg-zinc-50/60 px-3 text-sm text-zinc-950 focus:border-zinc-900 focus:bg-white focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
            />
          </div>
        </div>

        <div class="mt-6 flex justify-end gap-2">
          <button
            type="button"
            class="inline-flex h-9 items-center rounded-lg border border-zinc-200 bg-white px-3.5 text-sm font-medium text-zinc-700 transition-colors hover:bg-zinc-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900"
            @click="closeEdit"
          >
            Batal
          </button>
          <button
            type="submit"
            class="inline-flex h-9 items-center rounded-lg bg-zinc-900 px-4 text-sm font-semibold text-white transition-colors hover:bg-zinc-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900"
          >
            Simpan
          </button>
        </div>
      </form>
    </div>
  </section>
</template>

<script setup>
import { onMounted, ref } from 'vue'
import { createTransaction, deleteTransaction, getTransactions, getWallets, updateTransaction } from '../../services/api'

const transactions = ref([])
const wallets = ref([])
const open = ref(false)
const error = ref('')
const form = ref({ type: 'expense', wallet_id: '', target_wallet_id: '', amount: 0, description: '' })
const editor = ref({ open: false, transaction: null, amount: 0, description: '' })

const money = value => new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', maximumFractionDigits: 0 }).format(value || 0)

function typeLabel(type) {
  if (type === 'income') return 'Pendapatan'
  if (type === 'expense') return 'Pengeluaran'
  return 'Alokasi'
}

function typeBadgeClass(type) {
  if (type === 'income') return 'bg-emerald-50 text-emerald-600'
  if (type === 'expense') return 'bg-red-50 text-red-600'
  return 'bg-blue-50 text-blue-600'
}

async function load() {
  const now = new Date()
  const [t, w] = await Promise.all([
    getTransactions(now.getFullYear(), now.getMonth() + 1),
    getWallets()
  ])
  transactions.value = t.data || []
  wallets.value = w.data || []
}

async function save() {
  error.value = ''
  try {
    const payload = {
      type: form.value.type,
      wallet_id: form.value.wallet_id,
      amount: form.value.amount,
      description: form.value.description
    }
    if (form.value.type === 'allocation') {
      payload.target_wallet_id = form.value.target_wallet_id
    }
    await createTransaction(payload)
    form.value = { type: 'expense', wallet_id: '', target_wallet_id: '', amount: 0, description: '' }
    open.value = false
    await load()
  } catch (saveError) {
    error.value = saveError.message
  }
}

function openEdit(transaction) {
  editor.value = {
    open: true,
    transaction,
    amount: Number(transaction.amount || 0),
    description: transaction.description || ''
  }
}

function closeEdit() {
  editor.value = { open: false, transaction: null, amount: 0, description: '' }
}

async function saveEdit() {
  const tx = editor.value.transaction
  if (!tx) return
  error.value = ''
  try {
    await updateTransaction(tx.id, {
      wallet_id: tx.wallet_id,
      type: tx.type,
      amount: Number(editor.value.amount || tx.amount),
      description: editor.value.description
    })
    closeEdit()
    await load()
  } catch (editError) {
    error.value = editError.message
  }
}

async function remove(id) {
  if (window.confirm('Hapus transaksi ini?')) {
    error.value = ''
    try {
      await deleteTransaction(id)
      await load()
    } catch (deleteError) {
      error.value = deleteError.message
    }
  }
}

onMounted(load)
</script>
