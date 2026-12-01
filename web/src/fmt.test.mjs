import test from 'node:test'
import assert from 'node:assert/strict'
import { bigNum, fmtNumber, money, pct, round, signedPct } from './fmt.ts'

test('formatters render missing and non-finite values as em dash', () => {
  for (const value of [null, undefined, NaN, Infinity, -Infinity]) assert.equal(fmtNumber(value), '—')
  assert.equal(pct(null), '—')
  assert.equal(signedPct(undefined), '—')
})

test('formatters use stable numeric and sign conventions', () => {
  assert.equal(fmtNumber(1.236, 2), '1.24')
  assert.equal(pct(0.1234, 1), '12.3%')
  assert.equal(signedPct(-0.012, 1), '-1.2%')
  assert.equal(money(1234.5, 2), '1,234.50')
  assert.equal(bigNum(12345678, 1), '1234.6 万')
  assert.equal(round(1.236, 2), 1.24)
})


