<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Activity, ArrowDownRight, ArrowUpRight, BrainCircuit, CalendarDays, ChartNoAxesCombined, ChartPie, ChevronDown, CircleQuestionMark, LayoutDashboard, LogOut, Menu, Plus, ReceiptText, Search, Settings2, Sparkles, Target, TrendingUp, WalletCards, X } from '@lucide/vue'

type View = 'overview' | 'trades' | 'analysis' | 'ai' | 'settings'
type User = { username: string }

const servicePath = '/tradenest.auth.v1.AuthService/'
const username = ref('')
const password = ref('')
const user = ref<User | null>(null)
const loginError = ref('')
const loading = ref(false)
const activeView = ref<View>('overview')
const sidebarOpen = ref(false)
const showTradeForm = ref(false)
const toastMessage = ref('')
const selectedRange = ref('近 30 日')
const trade = ref({ symbol: '', action: '买入', price: '', quantity: '', strategy: '趋势跟随' })

const navItems = [
  { id: 'overview' as View, label: '复盘总览', icon: LayoutDashboard },
  { id: 'trades' as View, label: '交易记录', icon: ReceiptText },
  { id: 'analysis' as View, label: '策略分析', icon: ChartPie },
  { id: 'ai' as View, label: 'AI 复盘', icon: BrainCircuit },
]
const pageTitles: Record<View, { title: string; description: string }> = {
  overview: { title: '复盘总览', description: '从今天的交易开始，逐步看清自己的优势和盲区。' },
  trades: { title: '交易记录', description: '完整记录每一次决策，让复盘有迹可循。' },
  analysis: { title: '策略分析', description: '对比股票、行业和策略，找到真正贡献收益的部分。' },
  ai: { title: 'AI 复盘', description: '把亏损交易放在一起，识别反复出现的行为模式。' },
  settings: { title: '工作区设置', description: '管理账户偏好和复盘口径。' },
}
const metrics = [
  { label: '累计收益', value: '+¥18,642', detail: '+12.8% 本月', tone: 'positive', icon: TrendingUp },
  { label: '胜率', value: '64.7%', detail: '较上月 +4.2%', tone: 'positive', icon: Target },
  { label: '盈亏比', value: '2.14', detail: '盈利交易 / 亏损交易', tone: 'neutral', icon: ChartNoAxesCombined },
  { label: '最大回撤', value: '-6.3%', detail: '过去 90 天', tone: 'negative', icon: Activity },
]
const positions = [
  { symbol: '贵州茅台', code: '600519', industry: '白酒', return: '+18.4%', value: '¥42,680', tone: 'positive', width: '78%' },
  { symbol: '宁德时代', code: '300750', industry: '新能源', return: '+11.2%', value: '¥31,240', tone: 'positive', width: '61%' },
  { symbol: '中际旭创', code: '300308', industry: '通信设备', return: '-4.8%', value: '¥18,960', tone: 'negative', width: '29%' },
  { symbol: '招商银行', code: '600036', industry: '银行', return: '+3.6%', value: '¥16,320', tone: 'positive', width: '42%' },
]
const recentTrades = [
  { symbol: '宁德时代', action: '卖出', date: '今天 14:32', amount: '¥8,460', result: '+¥1,320', tone: 'positive' },
  { symbol: '中际旭创', action: '加仓', date: '昨天 10:16', amount: '¥5,280', result: '-¥640', tone: 'negative' },
  { symbol: '贵州茅台', action: '减仓', date: '03 月 18 日', amount: '¥12,600', result: '+¥2,180', tone: 'positive' },
  { symbol: '招商银行', action: '买入', date: '03 月 17 日', amount: '¥6,900', result: '持仓中', tone: 'neutral' },
]
const lossPatterns = [
  { title: '止损执行偏晚', count: '4 笔交易', percentage: 42, description: '亏损扩大后才执行原定止损，平均多承受 3.1%。' },
  { title: '追高后加仓', count: '3 笔交易', percentage: 31, description: '在短期涨幅超过 8% 后继续加仓，胜率明显下降。' },
  { title: '缺少交易计划', count: '2 笔交易', percentage: 19, description: '没有在买入前写下退出条件，复盘时难以还原判断。' },
]
const currentPage = computed(() => pageTitles[activeView.value])

async function call<T>(method: string, body: Record<string, unknown> = {}): Promise<T> {
  const response = await fetch(servicePath + method, { method: 'POST', headers: { 'Content-Type': 'application/json' }, credentials: 'same-origin', body: JSON.stringify(body) })
  const payload = await response.json().catch(() => ({})) as { message?: string }
  if (!response.ok) throw new Error(payload.message || '请求失败')
  return payload as T
}
async function login() {
  if (!username.value.trim() || !password.value) { loginError.value = '请输入用户名和密码'; return }
  loading.value = true
  loginError.value = ''
  try { const response = await call<{ user: User }>('Login', { username: username.value.trim(), password: password.value }); user.value = response.user; password.value = '' } catch (error) { loginError.value = error instanceof Error ? error.message : '登录失败' } finally { loading.value = false }
}
async function logout() { await call('Logout'); user.value = null; password.value = '' }
function selectView(view: View) { activeView.value = view; sidebarOpen.value = false }
function saveTrade() { showTradeForm.value = false; toastMessage.value = `${trade.value.symbol || '这笔交易'} 已加入复盘记录`; trade.value = { symbol: '', action: '买入', price: '', quantity: '', strategy: '趋势跟随' }; window.setTimeout(() => { toastMessage.value = '' }, 2800) }
onMounted(async () => { try { const response = await call<{ user: User }>('CurrentSession'); user.value = response.user } catch { /* unauthenticated is the expected initial state */ } })
</script>

<template>
  <main v-if="!user" class="login-shell"><section class="login-card"><div class="brand-mark">TN</div><div class="eyebrow">TRADENEST / REVIEW DESK</div><h1>登录交易复盘</h1><p>把每次决策留下来，才能看见长期有效的方法。</p><form @submit.prevent="login"><label for="username">用户名<input id="username" v-model="username" autocomplete="username" required placeholder="输入用户名" /></label><label for="password">密码<input id="password" v-model="password" autocomplete="current-password" type="password" required placeholder="输入密码" /></label><div v-if="loginError" class="login-error" role="alert">{{ loginError }}</div><button class="primary-button login-button" type="submit" :disabled="loading">{{ loading ? '登录中...' : '进入工作台' }} <ArrowUpRight :size="16" /></button></form></section></main>
  <div v-else class="app-shell">
    <div v-if="sidebarOpen" class="mobile-scrim" @click="sidebarOpen = false" /><aside class="sidebar" :class="{ 'sidebar-open': sidebarOpen }"><div class="brand-row"><div class="brand-mark">TN</div><div><div class="brand-name">TradeNest</div><div class="brand-caption">交易复盘工作台</div></div><button class="icon-button sidebar-close" aria-label="关闭导航" @click="sidebarOpen = false"><X :size="17" /></button></div><div class="workspace-switcher"><div class="workspace-avatar">{{ user.username.slice(0, 1).toUpperCase() }}</div><div class="workspace-copy"><strong>{{ user.username }} 的投资账户</strong><span>个人工作区</span></div><ChevronDown :size="16" class="muted-icon" /></div><div class="nav-label">工作台</div><nav class="main-nav" aria-label="主导航"><button v-for="item in navItems" :key="item.id" class="nav-item" :class="{ active: activeView === item.id }" @click="selectView(item.id)"><component :is="item.icon" :size="18" :stroke-width="1.8" /><span>{{ item.label }}</span><span v-if="item.id === 'ai'" class="new-label">新</span></button></nav><div class="nav-label nav-label-bottom">偏好</div><nav class="main-nav"><button class="nav-item" :class="{ active: activeView === 'settings' }" @click="selectView('settings')"><Settings2 :size="18" :stroke-width="1.8" /><span>工作区设置</span></button><button class="nav-item" @click="logout"><LogOut :size="18" :stroke-width="1.8" /><span>退出登录</span></button></nav><div class="sidebar-footer"><div class="footer-status"><span class="status-dot" /> 数据同步正常</div><div class="footer-version">TradeNest · 复盘让决策可见</div></div></aside>
    <main class="main-content"><header class="topbar"><div class="topbar-left"><button class="icon-button mobile-menu" aria-label="打开导航" @click="sidebarOpen = true"><Menu :size="20" /></button><div class="breadcrumb"><span>工作台</span><span class="breadcrumb-separator">/</span><strong>{{ currentPage.title }}</strong></div></div><div class="topbar-actions"><button class="icon-button" aria-label="搜索交易"><Search :size="18" /></button><button class="icon-button" aria-label="查看帮助"><CircleQuestionMark :size="18" /></button><div class="topbar-avatar">{{ user.username.slice(0, 1).toUpperCase() }}</div></div></header>
      <div class="page-wrap"><div class="page-heading"><div><div class="eyebrow">2024 年第 13 周</div><h1>{{ currentPage.title }}</h1><p>{{ currentPage.description }}</p></div><button class="primary-button" @click="showTradeForm = true"><Plus :size="17" :stroke-width="2.4" />记录交易</button></div>
        <template v-if="activeView === 'overview'"><div class="toolbar-row"><div class="range-tabs"><button v-for="range in ['近 7 日', '近 30 日', '今年以来']" :key="range" :class="{ selected: selectedRange === range }" @click="selectedRange = range">{{ range }}</button></div><button class="date-filter"><CalendarDays :size="15" />2024.03.01 - 2024.03.31<ChevronDown :size="14" /></button></div><section class="metric-grid"><article v-for="metric in metrics" :key="metric.label" class="metric-card"><div class="metric-head"><span>{{ metric.label }}</span><component :is="metric.icon" :size="17" /></div><div class="metric-value" :class="metric.tone">{{ metric.value }}</div><div class="metric-detail" :class="metric.tone">{{ metric.detail }} <ArrowUpRight v-if="metric.tone === 'positive'" :size="13" /></div></article></section><section class="overview-grid"><article class="panel chart-panel"><div class="panel-heading"><div><h2>账户曲线</h2><span>净值变化 · {{ selectedRange }}</span></div><button class="more-button">按日 <ChevronDown :size="14" /></button></div><div class="chart-summary"><strong>¥164,280</strong><span class="positive-text"><ArrowUpRight :size="14" />+12.8%</span></div><div class="line-chart"><div class="chart-y-labels"><span>170k</span><span>160k</span><span>150k</span><span>140k</span></div><svg viewBox="0 0 760 240" role="img" aria-label="账户净值曲线"><line x1="0" y1="20" x2="760" y2="20" class="grid-line" /><line x1="0" y1="86" x2="760" y2="86" class="grid-line" /><line x1="0" y1="152" x2="760" y2="152" class="grid-line" /><line x1="0" y1="218" x2="760" y2="218" class="grid-line" /><polyline points="0,190 52,184 104,192 156,166 208,174 260,145 312,151 364,119 416,126 468,99 520,108 572,70 624,84 676,53 760,30" class="chart-line" /><circle cx="760" cy="30" r="5" class="chart-point" /></svg><div class="chart-x-labels"><span>03/01</span><span>03/08</span><span>03/15</span><span>03/22</span><span>03/31</span></div></div></article><article class="panel insight-panel"><div class="panel-heading"><div><h2>AI 复盘摘要</h2><span>基于最近 30 笔已完成交易</span></div><div class="ai-mark"><Sparkles :size="15" /></div></div><div class="insight-lead"><BrainCircuit :size="20" /><p>你的盈利主要来自<strong>提前布局</strong>，亏损交易集中在追高和止损犹豫。</p></div><div class="insight-list"><div v-for="item in lossPatterns" :key="item.title" class="insight-item"><div class="insight-item-head"><strong>{{ item.title }}</strong><span>{{ item.count }}</span></div><div class="progress-track"><div class="progress-fill" :style="{ width: `${item.percentage}%` }" /></div><p>{{ item.description }}</p></div></div><button class="text-button" @click="selectView('ai')">查看完整复盘 <ArrowUpRight :size="15" /></button></article></section><section class="bottom-grid"><article class="panel positions-panel"><div class="panel-heading"><div><h2>持仓表现</h2><span>按当前持仓收益排序</span></div><button class="more-button" @click="selectView('analysis')">查看分析 <ArrowUpRight :size="14" /></button></div><div class="positions-table"><div class="table-head"><span>股票</span><span>行业</span><span>收益率</span><span>市值</span></div><div v-for="position in positions" :key="position.code" class="table-row"><div class="stock-cell"><div class="stock-logo">{{ position.symbol.slice(0, 1) }}</div><div><strong>{{ position.symbol }}</strong><small>{{ position.code }}</small></div></div><span class="industry-cell">{{ position.industry }}</span><div class="return-cell" :class="position.tone"><strong>{{ position.return }}</strong><div class="mini-progress"><span :style="{ width: position.width }" /></div></div><strong class="value-cell">{{ position.value }}</strong></div></div></article><article class="panel recent-panel"><div class="panel-heading"><div><h2>最近交易</h2><span>保持记录，复盘才有依据</span></div><button class="more-button" @click="selectView('trades')">全部记录 <ArrowUpRight :size="14" /></button></div><div class="recent-list"><div v-for="item in recentTrades" :key="`${item.symbol}-${item.date}`" class="recent-item"><div class="trade-direction" :class="item.tone"><ArrowUpRight v-if="item.action === '买入' || item.action === '加仓'" :size="15" /><ArrowDownRight v-else :size="15" /></div><div class="recent-copy"><strong>{{ item.symbol }} <em>{{ item.action }}</em></strong><small>{{ item.date }} · {{ item.amount }}</small></div><strong class="recent-result" :class="item.tone">{{ item.result }}</strong></div></div></article></section></template>
        <template v-else-if="activeView === 'trades'"><section class="panel page-panel"><div class="section-toolbar"><div class="search-field"><Search :size="16" /><input placeholder="搜索股票或交易备注" /></div><div class="toolbar-actions"><button class="secondary-button"><Settings2 :size="15" />筛选</button><button class="secondary-button"><CalendarDays :size="15" />日期</button></div></div><div class="empty-table"><ReceiptText :size="30" /><h2>交易记录准备就绪</h2><p>后端交易接口接入后，买入、卖出、加仓和减仓会集中展示在这里。</p><button class="primary-button" @click="showTradeForm = true"><Plus :size="16" />记录第一笔交易</button></div></section></template>
        <template v-else-if="activeView === 'analysis'"><section class="metric-grid"><article class="metric-card"><div class="metric-head"><span>最佳行业</span><ChartPie :size="17" /></div><div class="metric-value positive">半导体</div><div class="metric-detail positive">贡献收益 +¥6,420 <ArrowUpRight :size="13" /></div></article><article class="metric-card"><div class="metric-head"><span>最佳策略</span><Target :size="17" /></div><div class="metric-value positive">趋势跟随</div><div class="metric-detail positive">胜率 72.4% <ArrowUpRight :size="13" /></div></article><article class="metric-card"><div class="metric-head"><span>待优化策略</span><Activity :size="17" /></div><div class="metric-value negative">消息博弈</div><div class="metric-detail negative">近 10 笔胜率 30% <ArrowDownRight :size="13" /></div></article></section><section class="panel page-panel analysis-board"><div class="panel-heading"><div><h2>策略表现对比</h2><span>按已完成交易统计</span></div><button class="more-button">近 90 日 <ChevronDown :size="14" /></button></div><div v-for="strategy in [{name:'趋势跟随',trades:'18 笔',win:'72.4%',profit:'+¥11,280',width:'84%'},{name:'价值回归',trades:'12 笔',win:'66.7%',profit:'+¥6,140',width:'61%'},{name:'消息博弈',trades:'10 笔',win:'30.0%',profit:'-¥2,460',width:'30%'}]" :key="strategy.name" class="strategy-row"><div class="strategy-name"><strong>{{ strategy.name }}</strong><small>{{ strategy.trades }}</small></div><div class="strategy-bar"><span :style="{ width: strategy.width }" /></div><strong class="strategy-win">{{ strategy.win }}</strong><strong :class="strategy.profit.startsWith('+') ? 'positive-text' : 'negative-text'">{{ strategy.profit }}</strong></div></section></template>
        <template v-else-if="activeView === 'ai'"><section class="ai-layout"><article class="panel ai-main"><div class="ai-hero"><div class="ai-mark large"><Sparkles :size="21" /></div><div><div class="eyebrow">行为模式分析</div><h2>这周值得关注的三个信号</h2><p>我们从 30 笔已完成交易中提取了可重复的决策模式。</p></div></div><div v-for="(item, index) in lossPatterns" :key="item.title" class="ai-reason"><div class="reason-number">0{{ index + 1 }}</div><div><h3>{{ item.title }}</h3><p>{{ item.description }}</p><button class="text-button">查看相关交易 <ArrowUpRight :size="14" /></button></div><div class="reason-score">{{ item.percentage }}<small>%</small></div></div></article><aside class="panel ai-side"><div class="panel-heading"><div><h2>复盘建议</h2><span>从下一笔交易开始</span></div></div><div class="recommendation"><Target :size="18" /><p>买入前写下<strong>退出条件</strong>，并设置价格提醒。</p></div><div class="recommendation"><WalletCards :size="18" /><p>单笔风险控制在账户净值的<strong> 1.5%</strong> 以内。</p></div><button class="primary-button full-button" @click="showTradeForm = true"><Plus :size="16" />记录一笔交易</button></aside></section></template>
        <template v-else><section class="panel page-panel settings-panel"><div class="settings-row"><div><strong>账户名称</strong><span>用于区分不同的投资账户</span></div><button class="setting-value">{{ user.username }} <ChevronDown :size="14" /></button></div><div class="settings-row"><div><strong>默认复盘周期</strong><span>总览页默认展示的时间范围</span></div><button class="setting-value">近 30 日 <ChevronDown :size="14" /></button></div><div class="settings-row"><div><strong>AI 分析提醒</strong><span>在有足够交易样本时生成摘要</span></div><button class="toggle is-on"><span /></button></div></section></template>
      </div>
    </main>
    <div v-if="showTradeForm" class="modal-scrim" @click.self="showTradeForm = false"><section class="trade-modal" role="dialog" aria-modal="true" aria-labelledby="trade-title"><div class="modal-heading"><div><div class="eyebrow">新增复盘记录</div><h2 id="trade-title">记录一笔交易</h2></div><button class="icon-button" aria-label="关闭弹窗" @click="showTradeForm = false"><X :size="18" /></button></div><form @submit.prevent="saveTrade"><label for="trade-symbol">股票代码或名称<input id="trade-symbol" v-model="trade.symbol" required placeholder="例如 600519 / 贵州茅台" /></label><div class="form-grid"><label for="trade-action">动作<select id="trade-action" v-model="trade.action"><option>买入</option><option>卖出</option><option>加仓</option><option>减仓</option></select></label><label for="trade-strategy">交易策略<select id="trade-strategy" v-model="trade.strategy"><option>趋势跟随</option><option>价值回归</option><option>消息博弈</option><option>其他</option></select></label><label for="trade-price">成交价格<input id="trade-price" v-model="trade.price" required inputmode="decimal" placeholder="0.00" /></label><label for="trade-quantity">成交数量<input id="trade-quantity" v-model="trade.quantity" required inputmode="numeric" placeholder="0" /></label></div><div class="modal-actions"><button type="button" class="secondary-button" @click="showTradeForm = false">取消</button><button type="submit" class="primary-button">保存记录 <ArrowUpRight :size="15" /></button></div></form></section></div><div v-if="toastMessage" class="toast"><span class="status-dot" />{{ toastMessage }}</div>
  </div>
</template>
