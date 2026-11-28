import assert from 'node:assert/strict'
import { parseOpportunityMoney, formatOpportunityMoney } from '../src/utils/dealflow-money.ts'

for (const [yuan, cents] of [['0.01', '1'], ['0.10', '10'], ['1', '100'], ['123.45', '12345'], ['1234567890.12', '123456789012'], ['9999999999.99', '999999999999']]) {
  assert.equal(parseOpportunityMoney(yuan), cents)
  assert.equal(parseOpportunityMoney(formatOpportunityMoney(cents)), cents)
}
for (const value of ['', '0', '0.00', ' 1', '1 ', '.1', '01', '-1', '1e2', '1.001', '10000000000.00', 'Infinity', 'NaN']) assert.throws(() => parseOpportunityMoney(value), value)
assert.equal(formatOpportunityMoney('1'), '0.01')
assert.equal(formatOpportunityMoney('999999999999'), '9999999999.99')
console.log('Passed exact CNY parsing, bounds, invalid inputs and formatting roundtrips')
