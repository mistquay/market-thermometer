import test from 'node:test'
import assert from 'node:assert/strict'
import { jobLogLine, jobLogView } from './jobLabels.ts'

// v4 P16（方案 2.7）：数据健康页任务日志不直接显示英文原始错误，白话在前、原文折叠。
test('jobLogLine：context deadline exceeded 换成白话，保留时间与 ✗', () => {
  const v = jobLogLine('20:44:38 ✗ context deadline exceeded')
  assert.equal(v.text, '20:44:38 ✗ 数据源响应超时，可能是上游网络较慢，稍后重试通常可以恢复')
  assert.equal(v.raw, '20:44:38 ✗ context deadline exceeded')
  assert.doesNotMatch(v.text, /deadline|exceeded/)
})

test('jobLogLine：中文对象保留，英文请求地址与错误折叠', () => {
  const v = jobLogLine('✗ 600519：Get "https://push2his.eastmoney.com/api/qt": context deadline exceeded')
  assert.equal(v.text, '✗ 600519：数据源响应超时，可能是上游网络较慢，稍后重试通常可以恢复')
  assert.doesNotMatch(v.text, /https|Get|deadline/)
  const refused = jobLogLine('✗ 永续 okx BTCUSDT 1h：dial tcp 10.0.0.1:443: connect: connection refused')
  assert.equal(refused.text, '✗ 永续 okx BTCUSDT 1h：网络连接失败，请检查服务是否在运行或网络是否通畅')
})

test('jobLogLine：常见网络错误各有白话', () => {
  assert.match(jobLogLine('✗ 中证官网：unexpected EOF').text, /^✗ 中证官网：数据源连接被中途断开/)
  assert.match(jobLogLine('✗ 东财：EOF').text, /连接被中途断开/)
  assert.match(jobLogLine('✗ 海外指数：lookup query1.finance.yahoo.com on 127.0.0.11:53: no such host').text, /域名解析失败/)
  assert.match(jobLogLine('✗ 加密行情：tls: handshake failure').text, /加密连接没建立起来/)
  assert.match(jobLogLine('✗ 中证官网：status 403').text, /拒绝了请求/)
  assert.match(jobLogLine('✗ 东财：HTTP 503').text, /暂时不可用/)
  assert.match(jobLogLine('✗ 回填：context canceled').text, /任务被取消/)
})

test('jobLogLine：中文业务日志原样返回，没有 raw', () => {
  for (const line of ['… 已同步 120 / 5000 只（3s）', '✓ 永续 okx BTCUSDT 1h：120 根', '沿用本地证券清单（初始化阶段刚更新过）']) {
    assert.deepEqual(jobLogLine(line), { text: line })
  }
})

test('jobLogView：至少一行被改写时才给原始日志', () => {
  const clean = jobLogView(['开始同步', '✓ 完成'])
  assert.deepEqual(clean, { lines: ['开始同步', '✓ 完成'], raw: '' })
  const mixed = jobLogView(['开始同步', '20:45:01 ✗ 请求失败：deadline exceeded'])
  assert.deepEqual(mixed.lines, ['开始同步', '20:45:01 ✗ 请求失败：数据源响应超时，可能是上游网络较慢，稍后重试通常可以恢复'])
  assert.equal(mixed.raw, '开始同步\n20:45:01 ✗ 请求失败：deadline exceeded')
  assert.deepEqual(jobLogView(undefined), { lines: [], raw: '' })
})

test('jobLogLine：成功的 HTTP 状态不当作错误', () => {
  for (const line of ['✓ 东财：HTTP 200，120 条', '✓ 中证官网 status 200']) assert.deepEqual(jobLogLine(line), { text: line })
})
