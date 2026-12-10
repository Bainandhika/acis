<template>
  <section class="space-y-6">
    <header class="border-b border-zinc-200/80 pb-6">
      <p class="text-[11px] font-semibold uppercase tracking-[0.18em] text-zinc-500">Pengaturan</p>
      <h1 class="mt-1.5 text-2xl font-bold tracking-tight text-zinc-950 sm:text-3xl">Keluarga</h1>
    </header>

    <div
      v-if="error"
      role="alert"
      class="rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700"
    >
      {{ error }}
    </div>

    <div v-if="loading" class="grid gap-5 md:grid-cols-2" aria-busy="true">
      <div v-for="n in 2" :key="n" class="h-44 animate-pulse rounded-xl border border-zinc-200 bg-white p-6" />
    </div>

    <div v-else-if="!family" class="grid gap-5 md:grid-cols-2">
      <form class="rounded-xl border border-zinc-200/90 bg-white p-6" @submit.prevent="setup('create')">
        <h2 class="text-base font-semibold text-zinc-950">Buat keluarga baru</h2>
        <p class="mt-1 text-xs text-zinc-500">Mulai workspace baru dan undang anggota keluarga lainnya.</p>
        <div class="mt-5">
          <label for="create-family-name" class="mb-1.5 block text-xs font-medium text-zinc-700">
            Nama keluarga
          </label>
          <input
            id="create-family-name"
            v-model="form.name"
            required
            placeholder="Contoh: Keluarga Pratama"
            class="h-10 w-full rounded-lg border border-zinc-200 bg-zinc-50/60 px-3 text-sm text-zinc-950 placeholder:text-zinc-400 focus:border-zinc-900 focus:bg-white focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
          />
        </div>
        <button
          type="submit"
          class="mt-5 inline-flex h-10 items-center justify-center rounded-lg bg-zinc-900 px-4 text-sm font-semibold text-white transition-colors hover:bg-zinc-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900 focus-visible:ring-offset-2"
        >
          Buat keluarga
        </button>
      </form>

      <form class="rounded-xl border border-zinc-200/90 bg-white p-6" @submit.prevent="setup('join')">
        <h2 class="text-base font-semibold text-zinc-950">Gabung keluarga</h2>
        <p class="mt-1 text-xs text-zinc-500">Masukkan 6 karakter kode undangan dari admin keluarga.</p>
        <div class="mt-5">
          <label for="join-family-code" class="mb-1.5 block text-xs font-medium text-zinc-700">
            Kode undangan
          </label>
          <input
            id="join-family-code"
            v-model="inviteCode"
            required
            maxlength="6"
            placeholder="ABC123"
            class="h-10 w-full rounded-lg border border-zinc-200 bg-zinc-50/60 px-3 font-mono text-sm uppercase tracking-widest text-zinc-950 placeholder:text-zinc-400 focus:border-zinc-900 focus:bg-white focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
          />
        </div>
        <button
          type="submit"
          class="mt-5 inline-flex h-10 items-center justify-center rounded-lg bg-emerald-600 px-4 text-sm font-semibold text-white transition-colors hover:bg-emerald-700 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-emerald-600 focus-visible:ring-offset-2"
        >
          Gabung keluarga
        </button>
      </form>
    </div>

    <template v-else>
      <div class="grid gap-6 lg:grid-cols-[1fr_1.4fr]">
        <form class="h-fit rounded-xl border border-zinc-200/90 bg-white p-6" @submit.prevent="saveFamily">
          <h2 class="text-base font-semibold text-zinc-950">Profil keluarga</h2>
          <p class="mt-1 text-xs text-zinc-500">Identitas utama yang tampil di ringkasan keuangan.</p>
          <div class="mt-5">
            <label for="family-name" class="mb-1.5 block text-xs font-medium text-zinc-700">
              Nama keluarga
            </label>
            <input
              id="family-name"
              v-model="form.name"
              required
              class="h-10 w-full rounded-lg border border-zinc-200 bg-zinc-50/60 px-3 text-sm text-zinc-950 focus:border-zinc-900 focus:bg-white focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
            />
          </div>
          <button
            type="submit"
            class="mt-5 inline-flex h-10 items-center justify-center rounded-lg bg-zinc-900 px-4 text-sm font-semibold text-white transition-colors hover:bg-zinc-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900 focus-visible:ring-offset-2"
          >
            Simpan nama keluarga
          </button>
        </form>

        <div class="rounded-xl border border-zinc-200/90 bg-white p-6">
          <div class="flex items-center justify-between gap-3">
            <div>
              <h2 class="text-base font-semibold text-zinc-950">Dompet</h2>
              <p class="mt-0.5 text-xs text-zinc-500">Daftar rekening atau pos anggaran keluarga.</p>
            </div>
            <button
              v-if="isAdmin"
              type="button"
              class="inline-flex h-9 items-center gap-1.5 rounded-lg bg-zinc-900 px-3.5 text-xs font-semibold text-white transition-colors hover:bg-zinc-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900 focus-visible:ring-offset-2"
              @click="walletOpen = !walletOpen"
            >
              <span>{{ walletOpen ? 'Tutup' : 'Tambah dompet' }}</span>
            </button>
          </div>

          <form
            v-if="walletOpen"
            class="mt-5 grid gap-3 rounded-xl border border-zinc-200 bg-zinc-50/70 p-4 md:grid-cols-4"
            @submit.prevent="saveWallet"
          >
            <div>
              <label for="wallet-name" class="mb-1.5 block text-xs font-medium text-zinc-700">Nama dompet</label>
              <input
                id="wallet-name"
                v-model="wallet.name"
                required
                placeholder="Operasional"
                class="h-9 w-full rounded-lg border border-zinc-200 bg-white px-2.5 text-sm text-zinc-950 focus:border-zinc-900 focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
              />
            </div>
            <div>
              <label for="wallet-initial-balance" class="mb-1.5 block text-xs font-medium text-zinc-700">Saldo awal</label>
              <input
                id="wallet-initial-balance"
                v-model.number="wallet.initial_balance"
                type="number"
                min="0"
                placeholder="0"
                class="h-9 w-full rounded-lg border border-zinc-200 bg-white px-2.5 font-mono text-sm text-zinc-950 tabular-nums focus:border-zinc-900 focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
              />
            </div>
            <div>
              <label for="wallet-minimum-limit" class="mb-1.5 block text-xs font-medium text-zinc-700">Batas minimum</label>
              <input
                id="wallet-minimum-limit"
                v-model.number="wallet.minimum_limit"
                type="number"
                min="0"
                placeholder="0"
                class="h-9 w-full rounded-lg border border-zinc-200 bg-white px-2.5 font-mono text-sm text-zinc-950 tabular-nums focus:border-zinc-900 focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
              />
            </div>
            <div class="flex items-end">
              <button
                type="submit"
                class="inline-flex h-9 w-full items-center justify-center rounded-lg bg-zinc-900 px-3 text-xs font-semibold text-white transition-colors hover:bg-zinc-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900"
              >
                Simpan
              </button>
            </div>
          </form>

          <div v-if="!wallets.length" class="mt-6 rounded-xl border border-dashed border-zinc-200 py-8 text-center text-xs text-zinc-500">
            Belum ada dompet yang dibuat.
          </div>

          <ul v-else class="mt-5 divide-y divide-zinc-100">
            <li
              v-for="item in wallets"
              :key="item.id"
              class="flex flex-wrap items-center justify-between gap-3 py-3.5 first:pt-1 last:pb-0"
            >
              <div>
                <div class="flex items-center gap-2">
                  <span
                    v-if="item.short_id"
                    class="rounded bg-zinc-100 px-1.5 py-0.5 font-mono text-[11px] font-medium text-zinc-600"
                  >
                    {{ item.short_id }}
                  </span>
                  <strong class="text-sm font-semibold text-zinc-950">{{ item.name }}</strong>
                </div>
                <p class="mt-0.5 text-xs text-zinc-500 tabular-nums">
                  Batas minimum {{ money(item.minimum_limit) }}
                </p>
              </div>

              <div class="flex items-center gap-3">
                <strong class="font-mono text-sm font-semibold text-zinc-950 tabular-nums">
                  {{ money(item.current_balance) }}
                </strong>
                <div v-if="isAdmin" class="flex items-center gap-1.5">
                  <button
                    type="button"
                    class="inline-flex h-8 items-center rounded-lg border border-zinc-200 bg-white px-2.5 text-xs font-medium text-zinc-700 transition-colors hover:bg-zinc-50 hover:text-zinc-950 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900"
                    @click="editWallet(item)"
                  >
                    Edit
                  </button>
                  <button
                    type="button"
                    class="inline-flex h-8 items-center rounded-lg border border-red-200 bg-white px-2.5 text-xs font-medium text-red-600 transition-colors hover:bg-red-50 hover:text-red-700 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-red-600"
                    @click="removeWallet(item.id)"
                  >
                    Hapus
                  </button>
                </div>
              </div>
            </li>
          </ul>
        </div>
      </div>

      <div v-if="isAdmin" class="rounded-xl border border-zinc-200/90 bg-white p-6">
        <div class="flex items-center justify-between">
          <div>
            <h2 class="text-base font-semibold text-zinc-950">Anggota keluarga</h2>
            <p class="mt-0.5 text-xs text-zinc-500">Kelola akses anggota dalam ruang keluarga ini.</p>
          </div>
          <span class="rounded-full bg-zinc-100 px-2.5 py-0.5 text-xs font-medium text-zinc-600">
            {{ (family.members || []).length }} anggota
          </span>
        </div>

        <ul class="mt-4 divide-y divide-zinc-100">
          <li
            v-for="member in family.members || []"
            :key="member.id"
            class="flex items-center justify-between gap-3 py-3 first:pt-1 last:pb-0"
          >
            <div class="flex items-center gap-3">
              <div class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-zinc-100 text-xs font-semibold text-zinc-700">
                {{ memberInitial(member) }}
              </div>
              <div>
                <p class="text-sm font-medium text-zinc-950">{{ member.user_name || member.user_id }}</p>
                <span class="text-xs capitalize text-zinc-500">{{ member.role }}</span>
              </div>
            </div>
            <button
              v-if="member.user_id !== authStore.user?.id"
              type="button"
              class="inline-flex h-8 items-center rounded-lg border border-red-200 bg-white px-2.5 text-xs font-medium text-red-600 transition-colors hover:bg-red-50 hover:text-red-700 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-red-600"
              @click="removeMemberFromFamily(member.id)"
            >
              Keluarkan
            </button>
          </li>
        </ul>
      </div>
    </template>

    <div
      v-if="walletEditor.open"
      role="dialog"
      aria-modal="true"
      aria-labelledby="edit-wallet-title"
      class="fixed inset-0 z-50 flex items-center justify-center bg-zinc-950/40 p-4 backdrop-blur-[2px]"
      @click.self="closeWalletEditor"
    >
      <div class="w-full max-w-md rounded-2xl border border-zinc-200 bg-white p-6 shadow-lg">
        <div class="flex items-center justify-between">
          <h2 id="edit-wallet-title" class="text-base font-semibold text-zinc-950">Edit dompet</h2>
          <button
            type="button"
            aria-label="Tutup modal"
            class="inline-flex h-8 w-8 items-center justify-center rounded-lg text-zinc-400 transition-colors hover:bg-zinc-100 hover:text-zinc-700 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900"
            @click="closeWalletEditor"
          >
            <svg class="h-4 w-4" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24" aria-hidden="true">
              <path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12" />
            </svg>
          </button>
        </div>

        <div class="mt-5 space-y-4">
          <div>
            <label for="edit-wallet-name" class="mb-1.5 block text-xs font-medium text-zinc-700">Nama dompet</label>
            <input
              id="edit-wallet-name"
              v-model="walletEditor.name"
              class="h-10 w-full rounded-lg border border-zinc-200 bg-zinc-50/60 px-3 text-sm text-zinc-950 focus:border-zinc-900 focus:bg-white focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
            />
          </div>
          <div>
            <label for="edit-wallet-balance" class="mb-1.5 block text-xs font-medium text-zinc-700">Nominal dompet</label>
            <input
              id="edit-wallet-balance"
              v-model.number="walletEditor.current_balance"
              type="number"
              min="0"
              class="h-10 w-full rounded-lg border border-zinc-200 bg-zinc-50/60 px-3 font-mono text-sm text-zinc-950 tabular-nums focus:border-zinc-900 focus:bg-white focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
            />
          </div>
          <div>
            <label for="edit-wallet-minimum" class="mb-1.5 block text-xs font-medium text-zinc-700">Batas minimum</label>
            <input
              id="edit-wallet-minimum"
              v-model.number="walletEditor.minimum_limit"
              type="number"
              min="0"
              class="h-10 w-full rounded-lg border border-zinc-200 bg-zinc-50/60 px-3 font-mono text-sm text-zinc-950 tabular-nums focus:border-zinc-900 focus:bg-white focus:outline-none focus:ring-2 focus:ring-zinc-900/10"
            />
          </div>
        </div>

        <div class="mt-6 flex justify-end gap-2">
          <button
            type="button"
            class="inline-flex h-9 items-center rounded-lg border border-zinc-200 bg-white px-3.5 text-sm font-medium text-zinc-700 transition-colors hover:bg-zinc-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900"
            @click="closeWalletEditor"
          >
            Batal
          </button>
          <button
            type="button"
            class="inline-flex h-9 items-center rounded-lg bg-zinc-900 px-4 text-sm font-semibold text-white transition-colors hover:bg-zinc-800 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-zinc-900"
            @click="saveWalletEdit"
          >
            Simpan
          </button>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { createFamily, createWallet, deleteWallet, getFamily, getTransactions, getWallets, joinFamily, removeMember, updateFamily, updateWallet } from '../../services/api'
import { useAuthStore } from '../../stores/auth'

const authStore = useAuthStore()
const family = ref(null)
const wallets = ref([])
const transactions = ref([])
const error = ref('')
const loading = ref(true)
const walletOpen = ref(false)
const inviteCode = ref('')
const form = ref({ name: '' })
const wallet = ref({ name: '', initial_balance: 0, minimum_limit: 0 })
const walletEditor = ref({ open: false, wallet: null, name: '', current_balance: 0, minimum_limit: 0 })

const isAdmin = computed(() => authStore.user?.role === 'admin' || family.value?.members?.some(member => member.user_id === authStore.user?.id && member.role === 'admin'))
const money = value => new Intl.NumberFormat('id-ID', { style: 'currency', currency: 'IDR', maximumFractionDigits: 0 }).format(value || 0)

function memberInitial(member) {
  const label = (member.user_name || member.user_id || '?').trim()
  return label.slice(0, 2).toUpperCase()
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const now = new Date()
    const f = await getFamily()
    family.value = f.data

    if (family.value) {
      form.value = { name: f.data.name }
      const [w, t] = await Promise.all([
        getWallets().catch(() => ({ data: [] })),
        getTransactions(now.getFullYear(), now.getMonth() + 1).catch(() => ({ data: [] }))
      ])
      wallets.value = w.data || []
      transactions.value = t.data || []
    } else {
      wallets.value = []
      transactions.value = []
    }
  } catch (loadError) {
    error.value = loadError.message
  } finally {
    loading.value = false
  }
}

async function setup(mode) {
  error.value = ''
  try {
    await (mode === 'create' ? createFamily({ name: form.value.name }) : joinFamily({ invite_code: inviteCode.value.toUpperCase() }))
    await load()
  } catch (setupError) {
    error.value = setupError.message
  }
}

async function saveFamily() {
  error.value = ''
  try {
    await updateFamily({ name: form.value.name })
    await load()
  } catch (saveError) {
    error.value = saveError.message
  }
}

async function saveWallet() {
  error.value = ''
  try {
    await createWallet(wallet.value)
    wallet.value = { name: '', initial_balance: 0, minimum_limit: 0 }
    walletOpen.value = false
    await load()
  } catch (saveError) {
    error.value = saveError.message
  }
}

function closeWalletEditor() {
  walletEditor.value = { open: false, wallet: null, name: '', current_balance: 0, minimum_limit: 0 }
}

function editWallet(item) {
  walletEditor.value = {
    open: true,
    wallet: item,
    name: item.name,
    current_balance: Number(item.current_balance || 0),
    minimum_limit: Number(item.minimum_limit || 0)
  }
}

async function saveWalletEdit() {
  if (!walletEditor.value.wallet) return
  error.value = ''
  try {
    const payload = {
      name: walletEditor.value.name.trim(),
      current_balance: Number(walletEditor.value.current_balance || 0),
      minimum_limit: Number(walletEditor.value.minimum_limit || 0)
    }

    await updateWallet(walletEditor.value.wallet.id, payload)
    await load()
    closeWalletEditor()
  } catch (saveError) {
    error.value = saveError.message
  }
}

async function removeWallet(id) {
  if (!window.confirm('Hapus dompet ini?')) return

  try {
    await deleteWallet(id)
    wallets.value = wallets.value.filter(item => item.id !== id)
    error.value = ''
  } catch (deleteError) {
    error.value = deleteError.message
  }
}

async function removeMemberFromFamily(id) {
  if (window.confirm('Keluarkan anggota ini?')) {
    error.value = ''
    try {
      await removeMember(id)
      await load()
    } catch (removeError) {
      error.value = removeError.message
    }
  }
}

onMounted(load)
</script>
