<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ArrowUpRight, Check, Pencil, Plus, Trash2, WalletCards, X } from '@lucide/vue'
import { request } from './tradeApi'
import { presets } from './brokers'

const props = defineProps<{ compact?: boolean }>()
defineEmits<{ manage: [] }>()
const types = { stock: '股票', fund: '基金', etf: 'ETF' }
type AssetType = keyof typeof types
type Holding = {
  broker: string
  id: string
  assetType: AssetType
  symbol: string
  name?: string
  currency: string
  quantity: string
  costPrice: string
  currentPrice?: string
  marketValue?: string
  profit?: string
  returnPercent?: string
}

const rows = ref<Holding[]>([])
const filter = ref<AssetType | ''>('')
const broker = defineModel<string>('broker', { default: '' })
const names = computed(() => [...new Set([...presets, ...rows.value.map(row => row.broker), broker.value].filter(Boolean))])
const visible = computed(() => {
  if (props.compact) return rows.value.slice(0, 4)
  return rows.value.filter(row => (!filter.value || row.assetType === filter.value) && (!broker.value || row.broker === broker.value))
})
const loading = ref(false)
const busy = ref(false)
const listError = ref('')
const formError = ref('')
const dialog = ref<HTMLDialogElement>()
const deleting = ref(false)
const draft = ref(makeDraft())
defineExpose({ loading, openForm })

function decimal(value?: string) {
  return value?.replace(/(\.\d*?)0+$/, '$1').replace(/\.$/, '') || ''
}

function makeDraft(row?: Holding) {
  return {
    id: row?.id || '0', assetType: (row?.assetType || filter.value || 'stock') as AssetType,
    broker: row?.broker || broker.value,
    symbol: row?.symbol || '', name: row?.name || '', currency: row?.currency || 'CNY',
    quantity: decimal(row?.quantity), costPrice: decimal(row?.costPrice), currentPrice: decimal(row?.currentPrice),
  }
}

function openForm(row?: Holding, remove = false) {
  draft.value = makeDraft(row)
  formError.value = ''
  deleting.value = remove
  dialog.value?.showModal()
}

async function load() {
  loading.value = true
  listError.value = ''
  try {
    const result = await request<{ holdings?: Holding[] }>('ListHoldings', {})
    rows.value = result.holdings || []
  } catch (error) {
    listError.value = error instanceof Error ? error.message : '加载持仓失败'
  } finally {
    loading.value = false
  }
}
onMounted(load)

async function submit() {
  if (busy.value) return
  busy.value = true
  formError.value = ''
  try {
    if (deleting.value) {
      await request('DeleteHolding', { id: draft.value.id })
    } else {
      await request('SaveHolding', draft.value)
      if (filter.value) filter.value = draft.value.assetType
      if (broker.value) broker.value = draft.value.broker || '未指定'
    }
    dialog.value?.close()
    await load()
  } catch (error) {
    formError.value = error instanceof Error ? error.message : '持仓操作失败'
  } finally {
    busy.value = false
  }
}

function signed(value: string) {
  return Number(value) > 0 ? '+' + value : value
}
</script>

<template>
  <section class="panel holdings" :class="{ compact }">
    <div v-if="compact" class="panel-heading">
      <div><h2>我的持仓</h2><span>最近更新</span></div>
      <button class="more-button" @click="$emit('manage')">管理持仓 <ArrowUpRight :size="14" /></button>
    </div>
    <div v-else class="filters">
      <div class="range-tabs" role="group" aria-label="持仓类型">
        <button :class="{ selected: !filter }" :aria-pressed="!filter" @click="filter = ''">全部</button>
        <button v-for="(label, key) in types" :key="key" :class="{ selected: filter === key }"
          :aria-pressed="filter === key" @click="filter = key">{{ label }}</button>
      </div>
      <select v-model="broker" aria-label="筛选券商" class="secondary-button">
        <option value="">全部券商</option>
        <option v-for="name in names" :key="name">{{ name }}</option>
      </select>
      <span v-if="!listError && !loading">共 {{ visible.length }} 项</span>
    </div>
    <div v-if="listError" class="empty-table" role="alert">
      <p>{{ listError }}</p><button class="secondary-button" @click="load">重试</button>
    </div>
    <div v-else-if="loading" class="empty-table" role="status">正在加载持仓…</div>
    <div v-else-if="!visible.length" class="empty-table">
      <WalletCards :size="30" />
      <h2>暂无{{ filter ? types[filter] : '' }}持仓</h2>
      <button v-if="!compact" class="secondary-button" @click="openForm()"><Plus :size="15" />新增持仓</button>
    </div>
    <div v-else class="scroll">
      <table>
        <thead>
          <tr>
            <th>持仓</th>
            <th v-if="!compact">券商</th>
            <template v-if="!compact"><th>数量</th><th>单位成本</th><th>现价 / 净值</th></template>
            <th>市值</th><th>{{ compact ? '收益率' : '浮动盈亏' }}</th><th v-if="!compact">操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in visible" :key="row.id">
            <td>
              <strong>{{ row.name || row.symbol }}</strong>
              <small>{{ row.name ? row.symbol + ' · ' : '' }}{{ types[row.assetType] }} · {{ row.currency }}</small>
              <small v-if="compact">{{ row.broker }}</small>
            </td>
            <td v-if="!compact" class="broker-name">{{ row.broker }}</td>
            <template v-if="!compact">
              <td>{{ decimal(row.quantity) }} {{ row.assetType === 'stock' ? '股' : '份' }}</td>
              <td>{{ decimal(row.costPrice) }}</td>
              <td>{{ decimal(row.currentPrice) || '—' }}</td>
            </template>
            <td>{{ row.marketValue || '—' }}</td>
            <td :class="{ gain: Number(row.profit) > 0, loss: Number(row.profit) < 0 }">
              <strong v-if="!compact">{{ row.profit ? signed(row.profit) : '—' }}</strong>
              <span :class="{ rate: !compact }">{{ row.returnPercent ? signed(row.returnPercent) + '%' : '—' }}</span>
            </td>
            <td v-if="!compact">
              <button class="icon-button" title="编辑持仓" :aria-label="'编辑 ' + row.symbol" @click="openForm(row)"><Pencil :size="15" /></button>
              <button class="icon-button remove" title="删除持仓" :aria-label="'删除 ' + row.symbol" @click="openForm(row, true)"><Trash2 :size="15" /></button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>

  <dialog v-if="!compact" ref="dialog" class="trade-modal holding-form" aria-labelledby="holding-title" @cancel="busy && $event.preventDefault()">
    <div class="modal-heading">
      <h2 id="holding-title">{{ deleting ? '删除持仓' : draft.id === '0' ? '新增持仓' : '编辑持仓' }}</h2>
      <button class="icon-button" aria-label="关闭弹窗" :disabled="busy" @click="dialog?.close()"><X :size="18" /></button>
    </div>
    <form @submit.prevent="submit">
      <p v-if="deleting">确认删除 {{ draft.broker }} 的 {{ draft.name }}（{{ draft.symbol }} · {{ draft.currency }}）持仓？交易记录将保留。</p>
      <fieldset v-else class="form-grid" :disabled="busy">
        <label>资产类型
          <select v-model="draft.assetType"><option v-for="(label, key) in types" :key="key" :value="key">{{ label }}</option></select>
        </label>
        <label>币种
          <select v-model="draft.currency"><option value="CNY">人民币 CNY</option><option value="HKD">港元 HKD</option><option value="USD">美元 USD</option></select>
        </label>
        <label>{{ types[draft.assetType] }}代码
          <input v-model.trim="draft.symbol" required maxlength="64" :placeholder="draft.assetType === 'stock' ? '600519' : draft.assetType === 'etf' ? '510300' : '000001'" />
        </label>
        <label>名称（选填）<input v-model.trim="draft.name" maxlength="128" placeholder="证券简称" /></label>
        <label>持仓数量（{{ draft.assetType === 'stock' ? '股' : '份' }}）<input v-model.trim="draft.quantity" required inputmode="decimal" placeholder="0" /></label>
        <label>单位成本<input v-model.trim="draft.costPrice" required inputmode="decimal" placeholder="0.00" /></label>
        <label>{{ draft.assetType === 'fund' ? '单位净值' : '现价' }}（选填）<input v-model.trim="draft.currentPrice" inputmode="decimal" placeholder="0.00" /></label>
        <label>券商<input v-model.trim="draft.broker" maxlength="64" list="broker-options" placeholder="选择或输入券商名称" /></label>
      </fieldset>
      <p v-if="formError" role="alert">{{ formError }}</p>
      <div class="modal-actions">
        <button type="button" class="secondary-button" :disabled="busy" @click="dialog?.close()">取消</button>
        <button type="submit" class="primary-button" :class="{ danger: deleting }" :disabled="busy">
          <Trash2 v-if="deleting" :size="15" /><Check v-else :size="15" />{{ busy ? '处理中…' : deleting ? '确认删除' : '保存持仓' }}
        </button>
      </div>
    </form>
  </dialog>
</template>

<style scoped>
.holdings, .holding-form { min-width: 0; font-size: 13px; color: var(--ink); }
.filters { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; color: var(--muted); font-size: 12px; white-space: nowrap; }
.filters select { max-width: 180px; }
.filters span { margin-left: auto; }
.broker-name { max-width: 160px; white-space: normal; overflow-wrap: anywhere; }
.scroll { overflow-x: auto; margin-top: 14px; }
table { width: 100%; border-collapse: collapse; text-align: right; white-space: nowrap; font-variant-numeric: tabular-nums; }
th, td { padding: 14px 8px; border-bottom: 1px solid var(--line); }
th, small, .rate { font-size: 12px; }
th, small { color: #64756f; }
th:first-child, td:first-child { text-align: left; padding-left: 0; }
td:first-child { white-space: normal; overflow-wrap: anywhere; min-width: 110px; max-width: 220px; }
th:last-child, td:last-child { padding-right: 0; }
td .icon-button { display: inline-grid; vertical-align: middle; }
tbody tr:last-child td { border-bottom: none; }
small, .rate { display: block; margin-top: 4px; }
.compact td { font-size: 12px; padding-block: 10px; }
.gain { color: var(--positive); }
.loss, .remove:hover, [role=alert] { color: var(--negative); }
.danger { background: var(--negative); border-color: var(--negative); }
.holding-form { position: fixed; inset: 0; margin: auto; transform: none; max-height: 92dvh; overflow-y: auto; }
.holding-form::backdrop { background: rgba(20,39,35,.42); }
fieldset { margin: 0; padding: 0; border: none; min-width: 0; }
.holding-form label { min-width: 0; margin: 16px 0 0; }
.holding-form .modal-actions { margin-top: 20px; }
.holding-form p { margin-top: 16px; line-height: 1.7; overflow-wrap: anywhere; }
@media (max-width: 560px) {
  .holding-form { padding: 16px; }
  .form-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .range-tabs { max-width: 260px; }
}
</style>
