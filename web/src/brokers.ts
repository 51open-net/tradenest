import { computed, onMounted, ref } from 'vue'
import { request } from './tradeApi'

export const presets = ['富途牛牛', '东方财富', '支付宝']
type Broker = { name: string; holdings?: string; trades?: string }

export function useBrokers() {
  const rows = ref<Broker[]>([])
  const loading = ref(true)
  const error = ref('')
  const brokers = computed(() => {
    const byName = new Map<string, Broker>(presets.map(name => [name, { name }]))
    for (const row of rows.value) byName.set(row.name, row)
    return Array.from(byName.values())
  })
  async function load() {
    loading.value = true
    error.value = ''
    try {
      const result = await request<{ brokers?: Broker[] }>('ListBrokers', {})
      rows.value = result.brokers || []
    } catch (e) {
      error.value = e instanceof Error ? e.message : '无法加载券商'
    } finally {
      loading.value = false
    }
  }
  onMounted(load)
  return { brokers, loading, error, load }
}
