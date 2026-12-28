export async function request<T>(method: string, body: object): Promise<T> {
  const response = await fetch('/tradenest.trade.v1.TradeService/' + method, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body),
  })
  if (!response.headers.get('content-type')?.includes('application/json')) throw new Error('无法连接交易服务')
  const result = await response.json()
  if (!response.ok) throw new Error(result.message || '请求失败，请重试')
  return result
}
