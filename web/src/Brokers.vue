<script setup lang="ts">
import { ArrowUpRight, RefreshCw } from '@lucide/vue'
import { useBrokers } from './brokers'

defineEmits<{ view: [view: 'holdings' | 'trades', broker: string] }>()
const { brokers, loading, error, load } = useBrokers()
</script>

<template>
  <section class="panel">
    <div v-if="loading" class="empty-table" role="status">正在加载券商…</div>
    <div v-else-if="error" class="empty-table" role="alert">
      <p>{{ error }}</p><button class="secondary-button" @click="load"><RefreshCw :size="14" />重试</button>
    </div>
    <table v-else>
      <thead><tr><th>券商</th><th>我的持仓</th><th>交易记录</th></tr></thead>
      <tbody>
        <tr v-for="row in brokers" :key="row.name">
          <th scope="row">{{ row.name }}</th>
          <td><button :aria-label="row.name + '持仓'" @click="$emit('view', 'holdings', row.name)">{{ row.holdings || 0 }} 项 <ArrowUpRight :size="14" /></button></td>
          <td><button :aria-label="row.name + '交易记录'" @click="$emit('view', 'trades', row.name)">{{ row.trades || 0 }} 笔 <ArrowUpRight :size="14" /></button></td>
        </tr>
      </tbody>
    </table>
  </section>
</template>

<style scoped>
table { width: 100%; border-collapse: collapse; font-size: 13px; text-align: right; }
th, td { padding: 10px 0; border-bottom: 1px solid var(--line); }
thead th { color: var(--muted); font-size: 12px; }
th:first-child { text-align: left; overflow-wrap: anywhere; width: 42%; }
tbody tr:last-child > * { border-bottom: 0; }
td button { display: inline-flex; align-items: center; gap: 6px; padding: 10px 0 10px 6px; background: transparent; border: 0; color: var(--positive); font-variant-numeric: tabular-nums; }
td button:hover { text-decoration: underline; }
</style>
