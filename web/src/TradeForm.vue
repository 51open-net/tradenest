<script setup lang="ts">
import { ref } from 'vue'
import { Check, X } from '@lucide/vue'
import { request } from './tradeApi'

const emit = defineEmits<{ saved: [symbol: string, broker: string] }>()
const dialog = ref<HTMLDialogElement>()
const busy = ref(false)
const error = ref('')
const trade = ref(initialTrade())

function initialTrade(broker = '') {
  const now = new Date()
  const tradedAt = new Date(now.getTime() - now.getTimezoneOffset() * 60000).toISOString().slice(0, 19)
  return { broker, symbol: '', name: '', assetType: 'stock', currency: 'CNY', action: 'buy', price: '', quantity: '', strategy: '趋势跟随', tradedAt }
}

function open(broker = '') {
  trade.value = initialTrade(broker)
  error.value = ''
  dialog.value?.showModal()
}
defineExpose({ open })

async function save() {
  if (busy.value) return
  const d = trade.value
  if (!d.symbol) { error.value = '请输入证券代码'; return }
  if (!/^[0-9]{1,16}(\.[0-9]{1,4})?$/.test(d.price) || Number(d.price) <= 0) {
    error.value = '成交价须为正数，整数最多 16 位，小数最多 4 位'
    return
  }
  if (!/^[1-9][0-9]{0,15}$/.test(d.quantity)) { error.value = '成交数量须为正整数，最多 16 位'; return }
  busy.value = true
  error.value = ''
  try {
    await request('CreateTrade', { ...d, tradedAt: new Date(d.tradedAt).toISOString() })
    dialog.value?.close()
    emit('saved', d.symbol, d.broker || '未指定')
  } catch (e) {
    error.value = e instanceof Error ? e.message : '交易保存失败'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <dialog ref="dialog" class="trade-modal entry" aria-labelledby="trade-title" @cancel="busy && $event.preventDefault()">
    <div class="modal-heading">
      <h2 id="trade-title">记录一笔交易</h2>
      <button class="icon-button" aria-label="关闭弹窗" :disabled="busy" @click="dialog?.close()"><X :size="18" /></button>
    </div>
    <form @submit.prevent="save">
      <fieldset class="form-grid" :disabled="busy">
        <label>资产类型<select v-model="trade.assetType"><option value="stock">股票</option><option value="fund">基金</option><option value="etf">ETF</option></select></label>
        <label>币种<select v-model="trade.currency"><option value="CNY">人民币 CNY</option><option value="HKD">港元 HKD</option><option value="USD">美元 USD</option></select></label>
        <label>证券代码<input v-model.trim="trade.symbol" required maxlength="64" placeholder="例如 600519" /></label>
        <label>名称（选填）<input v-model.trim="trade.name" maxlength="128" placeholder="证券简称" /></label>
        <label>动作<select v-model="trade.action"><option value="buy">买入</option><option value="sell">卖出</option><option value="add">加仓</option><option value="reduce">减仓</option></select></label>
        <label>交易策略<select v-model="trade.strategy"><option>趋势跟随</option><option>价值回归</option><option>消息博弈</option><option>其他</option></select></label>
        <label>成交价格<input v-model.trim="trade.price" required inputmode="decimal" placeholder="0.00" /></label>
        <label>成交数量（{{ trade.assetType === 'stock' ? '股' : '份' }}）<input v-model.trim="trade.quantity" required inputmode="numeric" placeholder="正整数" /></label>
        <label class="time">券商<input v-model.trim="trade.broker" maxlength="64" list="broker-options" placeholder="选择或输入券商名称" /></label>
        <label class="time">成交时间<input v-model="trade.tradedAt" required type="datetime-local" step="1" /></label>
      </fieldset>
      <p v-if="error" role="alert">{{ error }}</p>
      <div class="modal-actions">
        <button type="button" class="secondary-button" :disabled="busy" @click="dialog?.close()">取消</button>
        <button class="primary-button" type="submit" :disabled="busy"><Check :size="15" />{{ busy ? '保存中…' : '保存并更新持仓' }}</button>
      </div>
    </form>
  </dialog>
</template>

<style scoped>
.entry { position: fixed; inset: 0; margin: auto; transform: none; max-height: 92dvh; overflow-y: auto; }
.entry::backdrop { background: rgba(20,39,35,.42); }
fieldset { margin: 0; padding: 0; min-width: 0; border: none; grid-template-columns: repeat(2, minmax(0, 1fr)); }
.entry label { min-width: 0; margin: 14px 0 0; }
.time { grid-column: 1 / -1; }
.entry .modal-actions { margin-top: 18px; }
[role=alert] { color: var(--negative); font-size: 13px; margin-top: 12px; overflow-wrap: anywhere; }
@media (max-width: 560px) { .entry { padding: 16px; } }
</style>
