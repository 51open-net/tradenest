<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ChartCandlestick, Plus, RefreshCw, StarOff } from '@lucide/vue'
import MinutePull from './MinutePull.vue'

type Quote = {
  symbol: string
  name: string
  currency: string
  price: string
  changePercent: string
  previousClose: string
  open: string
  high: string
  low: string
  volume?: string
  quotedAt: string
}
type Method = 'ListWatchlist' | 'FollowStock' | 'UnfollowStock' | 'RefreshQuotes'
const quotes = ref<Quote[]>([])
const symbol = ref('')
const pending = ref<Method>()
const loaded = ref(false)
const error = ref('')
const status = ref('')
const failed = ref<string[]>([])

async function request(method: Method, code?: string) {
  if (pending.value) return
  pending.value = method
  error.value = status.value = ''
  try {
    const response = await fetch('/tradenest.market.v1.MarketService/' + method, {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ symbol: code }),
    })
    if (!response.headers.get('content-type')?.includes('application/json')) throw new Error('无法连接行情服务')
    const data = await response.json()
    if (!response.ok) throw new Error(data.message || '请求失败，请重试')
    loaded.value = true
    quotes.value = data.quotes ?? []
    failed.value = data.failedSymbols ?? []
    if (method === 'FollowStock') {
      symbol.value = ''
      status.value = '已关注 ' + code
    }
    if (method === 'UnfollowStock') status.value = '已取消关注 ' + code
    if (method === 'RefreshQuotes') {
      if (failed.value.length) error.value = failed.value.join('、') + ' 未能刷新，已保留上次报价'
      else status.value = '已刷新 ' + quotes.value.length + ' 只股票'
    }
  } catch (e) {
    error.value = e instanceof TypeError ? '无法连接行情服务，请稍后重试' : e instanceof Error ? e.message : '请求失败'
  } finally {
    pending.value = undefined
  }
}

function price(value: string, currency: string) {
  return Number(value).toLocaleString('zh-CN', { minimumFractionDigits: currency === 'HKD' ? 3 : 2, maximumFractionDigits: 6 })
}
function change(value: string) {
  return (Number(value) > 0 ? '+' : '') + Number(value).toFixed(2) + '%'
}
onMounted(() => request('ListWatchlist'))
</script>

<template>
  <section class="panel watchlist" aria-label="自选股票" :aria-busy="!!pending">
    <div class="tools">
      <form @submit.prevent="request('FollowStock', symbol)">
        <input v-model.trim="symbol" aria-label="股票代码" placeholder="600519、00700 或 AAPL" maxlength="16"
          :disabled="!!pending" autocomplete="off" spellcheck="false" required />
        <button class="primary-button" :disabled="!!pending || !symbol">
          <Plus :size="16" />{{ pending === 'FollowStock' ? '添加中' : '添加关注' }}
        </button>
      </form>
      <MinutePull v-if="loaded" :quotes="quotes" :disabled="!!pending || !quotes.length" />
      <button v-if="loaded" class="secondary-button" :disabled="!!pending || !quotes.length" @click="request('RefreshQuotes')">
        <RefreshCw :size="14" />{{ pending === 'RefreshQuotes' ? '刷新中…' : '刷新行情' }}
      </button>
    </div>
    <p v-if="error" class="message negative-text" role="alert">{{ error }}</p>
    <p v-else-if="status" class="message positive-text" role="status">{{ status }}</p>
    <div v-if="!loaded" class="empty-table">
      <span v-if="pending">正在加载行情…</span>
      <button v-else class="secondary-button" @click="request('ListWatchlist')"><RefreshCw :size="14" />重试</button>
    </div>
    <div v-else-if="!quotes.length" class="empty-table">
      <ChartCandlestick :size="32" /><h2>还没有关注的股票</h2>
      <p>支持沪深 A 股、港股和美股</p>
    </div>
    <div v-else class="scroll">
      <table>
        <thead><tr>
          <th>股票</th><th>最新价</th><th>涨跌幅</th><th>昨收</th><th>今开</th><th>最高</th><th>最低</th><th>成交量</th><th>报价时间</th><th>操作</th>
        </tr></thead>
        <tbody>
          <tr v-for="q in quotes" :key="q.symbol">
            <th scope="row">{{ q.name }}<small>{{ q.symbol }}</small></th>
            <td><strong>{{ price(q.price, q.currency) }}</strong><small>{{ q.currency }}</small></td>
            <td :class="{ 'positive-text': +q.changePercent > 0, 'negative-text': +q.changePercent < 0 }">{{ change(q.changePercent) }}</td>
            <td v-for="key in (['previousClose', 'open', 'high', 'low'] as const)" :key="key">{{ price(q[key], q.currency) }}</td>
            <td>{{ Number(q.volume ?? 0).toLocaleString('zh-CN') }} {{ q.currency === 'CNY' ? '手' : '股' }}</td>
            <td><time :datetime="q.quotedAt">{{ q.quotedAt.slice(11, 19) }}<small>{{ q.quotedAt.slice(0, 10) }}</small></time>
              <small v-if="failed.includes(q.symbol)" class="negative-text">刷新失败</small>
            </td>
            <td><button class="icon-button" :disabled="!!pending" :aria-label="'取消关注' + q.name" title="取消关注"
              @click="request('UnfollowStock', q.symbol)"><StarOff :size="16" /></button></td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>

<style scoped>
.watchlist { min-width: 0; font-size: 13px; }
.tools, form { display: flex; align-items: center; gap: 10px; }
.tools { flex-wrap: wrap; justify-content: space-between; }
form { flex: 1 1 310px; min-width: 0; }
input { flex: 1; max-width: 270px; min-width: 0; height: 38px; border: 1px solid var(--line); border-radius: 6px; padding: 0 10px; color: var(--ink); }
input:focus { outline: 2px solid var(--positive); }
button:disabled { opacity: .55; cursor: default; }
.message { margin-top: 14px; overflow-wrap: anywhere; }
.scroll { overflow-x: auto; margin-top: 16px; }
table { width: 100%; border-collapse: collapse; text-align: right; white-space: nowrap; font-variant-numeric: tabular-nums; }
th, td { padding: 13px 10px; border-bottom: 1px solid var(--line); }
tr > :first-child { text-align: left; padding-left: 0; position: sticky; left: 0; background: var(--panel); }
tbody th { white-space: normal; min-width: 95px; max-width: 155px; overflow-wrap: anywhere; }
tr > :last-child { padding-right: 0; }
tbody tr:last-child > * { border: 0; }
thead th, small { color: var(--muted); font-size: 12px; font-weight: 500; }
small { display: block; margin-top: 4px; font-size: 11px; }
small.negative-text { color: var(--negative); }
</style>
