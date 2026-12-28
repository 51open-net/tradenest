<script setup lang="ts">
import { ref, watch } from 'vue'
import { Download, X } from '@lucide/vue'

defineProps<{ quotes: { symbol: string; name: string }[]; disabled: boolean }>()
type Result = { symbol: string; count?: number; first?: string; last?: string; error?: string; source: string }
const dialog = ref<HTMLDialogElement>()
const symbol = ref('')
const start = ref('')
const end = ref('')
const busy = ref(false)
const error = ref('')
const results = ref<Result[]>([])

// A select emits input before v-model commits its selection on change.
watch([symbol, start, end], clearResults)

function beijing(ms: number) {
  return new Date(ms + 8 * 3600_000).toISOString().slice(0, 16)
}
function preset(days: number) {
  const now = Date.now()
  end.value = beijing(now)
  start.value = days ? beijing(now - days * 86400_000) : end.value.slice(0, 10) + 'T00:00'
  clearResults()
}
function clearResults() {
  error.value = ''
  results.value = []
}
function open() {
  symbol.value = ''
  preset(1)
  dialog.value?.showModal()
}
function time(value?: string) {
  return value?.slice(0, 16).replace('T', ' ')
}

async function pull() {
  if (busy.value) return
  clearResults()
  if (start.value > end.value || end.value > beijing(Date.now())) {
    error.value = '请检查起止时间，结束时间不能晚于当前时间'
    return
  }
  busy.value = true
  try {
    const response = await fetch('/tradenest.market.v1.MarketService/PullMinutes', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ symbol: symbol.value, start: start.value + ':00+08:00', end: end.value + ':00+08:00' }),
    })
    const data = await response.json()
    if (!response.ok) error.value = data.message || '拉取失败，请稍后重试'
    else if (!data.results?.length) error.value = '自选列表为空'
    else results.value = data.results
  } catch {
    error.value = '无法连接行情服务，请稍后重试'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <button class="secondary-button" :disabled="disabled || busy" @click="open"><Download :size="14" />拉取分钟线</button>
  <dialog ref="dialog" aria-labelledby="pull-title" @cancel="busy && $event.preventDefault()">
    <header class="panel-heading">
      <div><h2 id="pull-title">单次拉取分钟线</h2><span>最近 5 个交易日内 · 北京时间</span></div>
      <button class="icon-button" aria-label="关闭" :disabled="busy" @click="dialog?.close()"><X :size="17" /></button>
    </header>
    <form @submit.prevent="pull">
      <fieldset :disabled="busy">
        <label>股票
          <select v-model="symbol">
            <option value="">全部自选股（{{ quotes.length }}）</option>
            <option v-for="q in quotes" :key="q.symbol" :value="q.symbol">{{ q.name }} · {{ q.symbol }}</option>
          </select>
        </label>
        <div class="presets">
          <button v-for="p in [{ d: 0, label: '今日' }, { d: 1, label: '近 24 小时' }, { d: 5, label: '近 5 天' }]"
            :key="p.d" type="button" class="secondary-button" @click="preset(p.d)">{{ p.label }}</button>
        </div>
        <div class="times">
          <label>开始时间<input v-model="start" type="datetime-local" required /></label>
          <label>结束时间<input v-model="end" type="datetime-local" :min="start" required /></label>
        </div>
      </fieldset>
      <p v-if="error" role="alert" class="negative-text">{{ error }}</p>
      <section v-if="results.length" role="status">
        <div v-for="row in results" :key="row.symbol" class="result">
          <strong>{{ row.symbol }}<small v-if="!row.error">{{ row.source === 'tencent' ? (row.symbol.startsWith('US.') ? '腾讯分时 · 最近 1 个交易日' : '腾讯分时') : '东方财富' }}</small></strong>
          <span v-if="row.error" class="negative-text">{{ row.error }}</span>
          <span v-else-if="row.count">已同步 {{ row.count }} 条<small>{{ time(row.first) }} 至 {{ time(row.last) }}</small></span>
          <span v-else>区间内无可用数据</span>
        </div>
      </section>
      <footer>
        <button type="button" class="secondary-button" :disabled="busy" @click="dialog?.close()">关闭</button>
        <button class="primary-button" :disabled="busy"><Download :size="15" />{{ busy ? '拉取中…' : '开始拉取' }}</button>
      </footer>
    </form>
  </dialog>
</template>

<style scoped>
dialog { margin: auto; padding: 22px; width: min(540px, calc(100vw - 28px)); max-height: 90dvh; border: 1px solid var(--line); border-radius: 8px; background: var(--panel); color: var(--ink); font-size: 13px; }
dialog::backdrop { background: rgb(12 40 33 / 38%); }
fieldset { min-width: 0; margin: 20px 0; border: 0; padding: 0; }
label { display: grid; min-width: 0; gap: 7px; color: var(--muted); font-size: 12px; }
select, input { width: 100%; min-width: 0; height: 38px; border: 1px solid var(--line); border-radius: 6px; background: white; color: var(--ink); padding: 0 8px; }
.times { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 216px), 1fr)); gap: 12px; }
.presets, footer, .result { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.presets { margin: 16px 0 12px; }
footer { justify-content: flex-end; margin-top: 20px; }
section { max-height: 28dvh; overflow-y: auto; }
.result { padding: 10px 0; border-top: 1px solid var(--line); justify-content: space-between; }
small { display: block; margin-top: 5px; color: var(--muted); }
button:disabled { opacity: .6; cursor: default; }
</style>
