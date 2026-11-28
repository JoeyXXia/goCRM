/** CNY decimal input to integer cents, without binary floating point. */
export function parseOpportunityMoney(value: string): string {
  if (!/^(0|[1-9]\d*)(\.\d{1,2})?$/.test(value)) throw new Error('金额须为最多两位小数的正数')
  const [whole, fraction = ''] = value.split('.')
  const cents = (whole + fraction.padEnd(2, '0')).replace(/^0+/, '') || '0'
  if (cents === '0' || cents.length > 12) throw new Error('金额须在0.01至9999999999.99元之间')
  return cents
}
export function formatOpportunityMoney(cents: string): string {
  if (!/^[1-9]\d*$/.test(cents)) throw new Error('无效金额')
  const digits = cents.padStart(3, '0')
  return digits.slice(0, -2) + '.' + digits.slice(-2)
}
