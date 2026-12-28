<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { request } from './tradeApi'
import { useBrokers } from './brokers'
import { Check, ChevronLeft, ChevronRight, FileSpreadsheet, ReceiptText, Search, Upload, X } from '@lucide/vue'

type Trade = {
  broker: string
  id: string
  name?: string
  symbol: string
  assetType?: string
  action: string
  price: string
  quantity: string
  market?: string
  currency?: string
  source?: string
  tradedAt: string
  timeZone?: string
}
type Summary = { eligible?: number; skipped?: number; imported?: number; preview?: Trade[] }

const actions: Record<string, string> = { buy: '买入', sell: '卖出', add: '加仓', reduce: '减仓' }
const types: Record<string, string> = { stock: '股票', fund: '基金', etf: 'ETF' }
const zones: Record<string, string> = { 'Asia/Hong_Kong': '香港', 'America/New_York': '美东', 'Asia/Shanghai': '北京' }
const rows = ref<Trade[]>([])
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)
const pageCount = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)))
const pageNumbers = computed(() => {
  const start = Math.max(1, Math.min(page.value - 2, pageCount.value - 4))
  return Array.from({ length: Math.min(5, pageCount.value) }, (_, i) => start + i)
})
const symbol = ref('')
let appliedSymbol = ''
const action = ref('')
const broker = defineModel<string>('broker', { default: '' })
const { brokers, load: reloadBrokers } = useBrokers()
const loading = ref(false)
const listError = ref('')
const notice = ref('')
const dialog = ref<HTMLDialogElement>()
defineExpose({ loading, openImport: () => dialog.value?.showModal() })
const source = ref('futu')
const busy = ref(false)
const importError = ref('')
const summary = ref<Summary>()
const fileName = ref('')
let content = ''

async function load(target = 1, query = symbol.value.trim()) {
  if (loading.value) return
  loading.value = true
  listError.value = ''
  try {
    const result = await request<{ records?: Trade[]; page: number; pageSize: number; total?: string }>('ListTrades', {
      page: target, pageSize: pageSize.value, symbol: query, action: action.value, broker: broker.value,
    })
    rows.value = result.records || []
    page.value = result.page
    pageSize.value = result.pageSize
    total.value = Number(result.total || 0)
    appliedSymbol = query
  } catch (error) {
    listError.value = error instanceof Error ? error.message : '加载交易记录失败'
  } finally {
    loading.value = false
  }
}
function goToPage(target: number) {
  if (target !== page.value && target >= 1 && target <= pageCount.value) {
    load(target, appliedSymbol)
  }
}
onMounted(() => load())

function marketTime(row: Trade) {
  const time = new Date(row.tradedAt).toLocaleString('sv-SE', { timeZone: row.timeZone || undefined })
  return time + ' ' + (zones[row.timeZone || ''] || '')
}

function resetImport() {
  summary.value = undefined
  importError.value = ''
  fileName.value = ''
  content = ''
}

function readFile(file: File) {
  return new Promise<string>((resolve, reject) => {
    const reader = new FileReader()
    reader.onerror = () => reject(new Error('文件读取失败'))
    reader.onload = () => resolve(String(reader.result).split(',')[1])
    reader.readAsDataURL(file)
  })
}

async function preview(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  resetImport()
  fileName.value = file.name
  if (!/\.csv$/i.test(file.name) || !file.size || file.size > 2 * 1024 * 1024) {
    importError.value = '请选择不超过 2 MB 的非空 CSV 文件'
    return
  }
  busy.value = true
  try {
    content = await readFile(file)
    summary.value = await request<Summary>('ImportTrades', { source: source.value, file: content, confirm: false })
  } catch (error) {
    importError.value = error instanceof Error ? error.message : '解析失败'
  } finally {
    busy.value = false
  }
}

async function confirmImport() {
  if (busy.value || !summary.value?.eligible) return
  busy.value = true
  importError.value = ''
  try {
    const result = await request<Summary>('ImportTrades', { source: source.value, file: content, confirm: true })
    const imported = result.imported || 0
    notice.value = '已导入 ' + imported + ' 笔，跳过 ' + ((result.eligible || 0) - imported) + ' 笔重复记录和 ' + (result.skipped || 0) + ' 笔未成交订单'
    dialog.value?.close()
    symbol.value = ''
    action.value = ''
    broker.value = ''
    await nextTick()
    void reloadBrokers()
    await load()
  } catch (error) {
    importError.value = error instanceof Error ? error.message : '导入失败'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="panel page-panel records">
    <div class="section-toolbar">
      <form class="filters" @submit.prevent="load()">
        <div class="search-field">
          <input v-model="symbol" type="search" aria-label="证券代码" placeholder="输入完整证券代码" :disabled="loading" @search="load()" />
          <button class="icon-button" aria-label="搜索证券" :disabled="loading"><Search :size="16" /></button>
        </div>
        <select v-model="broker" class="secondary-button" aria-label="筛选券商" :disabled="loading" @change="nextTick(() => load())">
          <option value="">全部券商</option>
          <option v-for="row in brokers" :key="row.name">{{ row.name }}</option>
        </select>
        <select v-model="action" class="secondary-button" aria-label="交易动作" :disabled="loading" @change="load()">
          <option value="">全部动作</option>
          <option v-for="(label, key) in actions" :key="key" :value="key">{{ label }}</option>
        </select>
      </form>
    </div>
    <div v-if="notice" class="notice" role="status">
      <Check :size="16" />{{ notice }}
      <button class="icon-button" aria-label="关闭提示" @click="notice = ''"><X :size="15" /></button>
    </div>
    <div v-if="listError" class="empty-table" role="alert">
      <p>{{ listError }}</p><button class="secondary-button" @click="load()">重试</button>
    </div>
    <div v-else-if="loading && !rows.length" class="empty-table" role="status">正在加载交易记录…</div>
    <div v-else-if="!rows.length" class="empty-table">
      <ReceiptText :size="30" />
      <h2>{{ symbol || action || broker || page > 1 ? '没有更多匹配记录' : '暂无交易记录' }}</h2>
    </div>
    <div v-else class="scroll">
      <table>
        <thead><tr><th>证券</th><th>券商</th><th>类型</th><th>市场</th><th>动作</th><th class="number">价格</th><th class="number">已成交</th><th>时间</th><th>数据来源</th></tr></thead>
        <tbody>
          <tr v-for="row in rows" :key="row.id">
            <td><strong>{{ row.name || row.symbol }}</strong><small v-if="row.name">{{ row.symbol }}</small></td>
            <td class="broker-name">{{ row.broker }}</td>
            <td>{{ types[row.assetType || ''] || '－' }}</td>
            <td>{{ row.market || '－' }}</td>
            <td :class="['buy','add'].includes(row.action) ? 'buy' : 'sell'">{{ actions[row.action] }}</td>
            <td class="number">{{ row.price }} {{ row.currency }}</td>
            <td class="number">{{ row.quantity }}</td>
            <td>{{ marketTime(row) }}</td>
            <td>{{ row.source === 'futu' ? '富途牛牛' : '手动记录' }}</td>
          </tr>
        </tbody>
      </table>
      <p v-if="rows.some(row => row.source === 'futu')">富途牛牛记录采用订单价格和下单时间，实际成交价与成交时间可能有差异。</p>
    </div>
    <nav v-if="!listError" class="paging" aria-label="交易记录分页" :aria-busy="loading">
      <span aria-live="polite">共 {{ total }} 条 · 第 {{ page }} / {{ pageCount }} 页</span>
      <select v-model.number="pageSize" class="secondary-button" aria-label="每页条数" :disabled="loading" @change="load(1, appliedSymbol)">
        <option v-for="size in [10, 20, 50, 100]" :key="size" :value="size">每页 {{ size }} 条</option>
      </select>
      <div class="page-buttons">
        <button class="icon-button" aria-label="上一页" title="上一页" :disabled="loading || page === 1" @click="goToPage(page - 1)"><ChevronLeft :size="16" /></button>
        <button v-for="n in pageNumbers" :key="n" class="icon-button" :aria-label="`第 ${n} 页`"
          :aria-current="n === page ? 'page' : undefined" :disabled="loading" @click="goToPage(n)">{{ n }}</button>
        <button class="icon-button" aria-label="下一页" title="下一页" :disabled="loading || page >= pageCount" @click="goToPage(page + 1)"><ChevronRight :size="16" /></button>
      </div>
    </nav>
  </section>

  <dialog ref="dialog" class="trade-modal import" aria-labelledby="import-title" @cancel="busy && $event.preventDefault()" @close="resetImport">
    <div class="modal-heading">
      <h2 id="import-title">导入交易记录</h2>
      <button class="icon-button" aria-label="关闭导入" :disabled="busy" @click="dialog?.close()"><X :size="18" /></button>
    </div>
    <label>数据来源
      <select v-model="source" :disabled="busy" @change="resetImport"><option value="futu">富途牛牛</option></select>
    </label>
    <label class="file">
      <FileSpreadsheet :size="24" />
      <strong>{{ fileName || '选择交易历史 CSV' }}</strong>
      <span>{{ fileName ? '重新选择文件' : '最大 2 MB · 最多 10,000 条订单' }}</span>
      <input type="file" accept=".csv,text/csv" :disabled="busy" @change="preview" />
    </label>
    <div v-if="summary" aria-live="polite">
      <strong>可导入 {{ summary.eligible || 0 }} 笔</strong> · 未成交 {{ summary.skipped || 0 }} 笔
      <div v-if="summary.preview?.length" class="scroll">
        <table>
          <caption>预览前 {{ summary.preview.length }} 笔</caption>
          <thead><tr><th>股票</th><th>动作</th><th>订单价格</th><th>已成交</th><th>下单时间</th></tr></thead>
          <tbody>
            <tr v-for="(row, index) in summary.preview" :key="index">
              <td>{{ row.symbol }}<small>{{ row.name }}</small></td><td>{{ actions[row.action] }}</td>
              <td>{{ row.price }} {{ row.currency }}</td><td>{{ row.quantity }}</td><td>{{ marketTime(row) }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>
    <p>确认后，新增订单将更新当前持仓，重复记录会跳过。请勿重复计入期初持仓已包含的交易。订单价格与下单时间可能和实际成交有差异。</p>
    <p v-if="importError" role="alert">{{ importError }}</p>
    <div class="modal-actions">
      <button class="secondary-button" :disabled="busy" @click="dialog?.close()">取消</button>
      <button class="primary-button" :disabled="busy || !summary?.eligible" @click="confirmImport">
        <Upload :size="15" />{{ busy ? (summary ? '导入中…' : '解析中…') : '确认导入' }}
      </button>
    </div>
  </dialog>
</template>

<style scoped>
.records, .import { color: var(--ink); font-size: 13px; min-width: 0; }
.filters, .notice, .paging { display: flex; align-items: center; gap: 10px; }
.filters { min-width: 0; }
.filters select { height: 36px; max-width: 175px; }
.broker-name { max-width: 160px; white-space: normal; overflow-wrap: anywhere; }
.filters .search-field { min-width: 0; flex: 1; padding-right: 3px; }
.search-field input { min-width: 0; }
.paging { flex-wrap: wrap; justify-content: flex-end; margin-top: 16px; font-size: 12px; color: #52655f; font-variant-numeric: tabular-nums; }
.paging span { margin-right: auto; }
.page-buttons { display: flex; gap: 2px; flex-wrap: wrap; }
.page-buttons button { width: auto; min-width: 32px; padding: 0 6px; }
.page-buttons [aria-current] { background: var(--nav); color: white; font-weight: 650; }
.notice { background: #e9f4ed; color: #18624f; margin-top: 14px; padding: 4px 10px; border-radius: 6px; }
.notice button { margin-left: auto; }
button:disabled { cursor: default; opacity: .5; }
.scroll { overflow-x: auto; }
table { width: 100%; font-size: 12px; text-align: left; border-collapse: collapse; white-space: nowrap; font-variant-numeric: tabular-nums; }
th, td { padding: 13px 10px; border-bottom: 1px solid var(--line); }
th, small, caption, p, .file span { color: #64756f; font-size: 12px; }
small { display: block; margin-top: 3px; }
.number { text-align: right; }
.buy { color: var(--positive); }
.sell, [role=alert] { color: var(--negative); }
p { margin: 14px 0 8px; line-height: 1.7; }
.import { position: fixed; inset: 0; margin: auto; transform: none; width: min(680px, calc(100vw - 28px)); max-height: 92dvh; overflow-y: auto; }
.import::backdrop { background: rgba(20,39,35,.42); }
.import .modal-heading { padding-bottom: 14px; }
.import .file { position: relative; justify-items: center; padding: 18px; border: 1px dashed #98b5a7; background: #f4f8f5; border-radius: 7px; color: var(--nav); font-size: 13px; overflow-wrap: anywhere; }
.file:focus-within, .file:hover { outline: 2px solid var(--positive); }
.file input { position: absolute; inset: 0; height: 100%; opacity: 0; cursor: pointer; }
.import td, .import th { padding: 8px 6px; }
caption { text-align: left; margin: 10px 0 2px; }
@media (max-width: 560px) {
  .page-buttons { width: 100%; justify-content: center; }
  .import { padding: 15px; }
  .filters { flex-wrap: wrap; }
  .filters .search-field { flex-basis: 100%; }
  .filters select { flex: 1; min-width: 0; }
}
</style>
