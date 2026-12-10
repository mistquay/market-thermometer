import assert from 'node:assert/strict'
import test from 'node:test'
import { AI_PRESETS, aiProbeBody, aiSaveBody, aiStatusText, apiKeyInputProps, applyPreset, hostChanged, readAIForm, validateAIForm, withSavedAI } from './aiSettings.ts'

const savedResp = () => ({
  config: { enabled: true, provider: 'deepseek', baseUrl: 'https://api.deepseek.com/v1', model: 'deepseek-chat', timeoutSec: 60, temperature: 0.2, maxToolSteps: 8, dailyLimit: 100, useProxy: false },
  status: { source: 'db', effectiveConfigured: true, effectiveModel: 'deepseek-chat', apiKeySet: true, apiKeyMask: 'sk-***1234', envConfigured: false, envApiKeySet: false },
  apiKey: '', apiKeySet: true, apiKeyMask: 'sk-***1234', source: 'db', effectiveConfigured: true, newsLlmTags: true,
})

test('form never prefills the key and save body omits it unless typed or cleared', () => {
  const form = readAIForm(savedResp())
  assert.equal(form.apiKey, '', 'mask is never put into the input')
  assert.equal(form.newsLlmTags, true)
  const body = aiSaveBody(form)
  assert.equal('apiKey' in body, false, 'untouched key is not sent, so the backend keeps the stored one')
  assert.equal('clearApiKey' in body, false)
  assert.deepEqual(Object.keys(body).sort(), ['baseUrl', 'dailyLimit', 'enabled', 'maxToolSteps', 'model', 'newsLlmTags', 'provider', 'temperature', 'timeoutSec', 'useProxy'])
  assert.equal(aiSaveBody({ ...form, apiKey: ' sk-new ' }).apiKey, 'sk-new')
  const cleared = aiSaveBody({ ...form, apiKey: 'sk-new', clearApiKey: true })
  assert.equal(cleared.clearApiKey, true)
  assert.equal('apiKey' in cleared, false)
})

test('presets fill url and model, custom keeps typed values, ollama needs no key', () => {
  const form = readAIForm(savedResp())
  assert.deepEqual(AI_PRESETS.map(p => p.id), ['openai', 'deepseek', 'dashscope', 'zhipu', 'ollama', 'custom'])
  const qwen = applyPreset(form, 'dashscope')
  assert.equal(qwen.baseUrl, 'https://dashscope.aliyuncs.com/compatible-mode/v1')
  assert.equal(qwen.provider, 'dashscope')
  assert.equal(qwen.apiKey, '')
  const custom = applyPreset(qwen, 'custom')
  assert.equal(custom.baseUrl, qwen.baseUrl)
  assert.equal(custom.provider, 'custom')
  assert.equal(AI_PRESETS.find(p => p.id === 'ollama').needsKey, false)
  assert.equal(hostChanged(qwen, savedResp().config.baseUrl), true)
  assert.equal(hostChanged({ ...form, baseUrl: 'https://API.deepseek.com/beta' }, savedResp().config.baseUrl), false)
  assert.equal(hostChanged(form, ''), false)
})

test('validation rejects unsafe urls, masks and out-of-range numbers', () => {
  const form = readAIForm(savedResp())
  assert.equal(validateAIForm(form), '')
  assert.match(validateAIForm({ ...form, baseUrl: 'ftp://x' }), /http/)
  assert.match(validateAIForm({ ...form, baseUrl: 'https://u:p@x.example.com/v1' }), /账号口令/)
  assert.match(validateAIForm({ ...form, baseUrl: 'https://x.example.com/v1?k=1' }), /查询参数/)
  assert.match(validateAIForm({ ...form, model: '' }), /模型名/)
  assert.match(validateAIForm({ ...form, temperature: 3 }), /温度/)
  assert.match(validateAIForm({ ...form, maxToolSteps: 50 }), /工具步数/)
  assert.match(validateAIForm({ ...form, apiKey: 'sk-***1234' }), /掩码/)
  assert.equal(validateAIForm({ ...form, enabled: false, baseUrl: '', model: '' }), '')
})

test('probe body uses the unsaved form and only sends a typed key', () => {
  const form = applyPreset(readAIForm(savedResp()), 'ollama')
  assert.deepEqual(aiProbeBody(form), { baseUrl: 'http://127.0.0.1:11434/v1', model: 'qwen2.5:7b', useProxy: false })
  assert.equal(aiProbeBody({ ...form, apiKey: 'sk-typed' }).apiKey, 'sk-typed')
  assert.equal('apiKey' in aiProbeBody({ ...form, apiKey: 'sk-typed', clearApiKey: true }), false)
})

test('AI save is merged into the shared AppConfig snapshot so later full saves do not roll it back', () => {
  const latest = { listen: '127.0.0.1:8080', news: { enabled: true, sources: ['sina_724'], llmTags: false }, ai: { enabled: false, model: '' } }
  const merged = withSavedAI(latest, savedResp())
  assert.equal(merged.ai.model, 'deepseek-chat')
  assert.equal(merged.ai.enabled, true)
  assert.equal(merged.news.llmTags, true)
  assert.deepEqual(merged.news.sources, ['sina_724'])
  assert.equal('apiKey' in merged.ai, false)
  assert.equal(withSavedAI(null, savedResp()), null)
})

test('status text names the effective source', () => {
  assert.match(aiStatusText(savedResp()), /设置页配置/)
  assert.match(aiStatusText({ status: { source: 'env', effectiveConfigured: true, effectiveModel: 'm' } }), /环境变量/)
  assert.match(aiStatusText({ status: { source: 'none', effectiveConfigured: false, reason: '未配置模型地址与模型名' } }), /未生效/)
})

test('MCP snippets carry the executable and db path from /api/ai/tools', async () => {
  const { mcpServersJSON, claudeCodeCommand } = await import('./aiSettings.ts')
  const exe = String.raw`D:\apps\mt\mt.exe`
  const db = String.raw`D:\data dir\mt.db`
  const resp = { serverName: 'market-thermometer', tools: [], command: exe, args: ['mcp', '-db', db] }
  const parsed = JSON.parse(mcpServersJSON(resp))
  assert.deepEqual(parsed, { mcpServers: { 'market-thermometer': { command: exe, args: ['mcp', '-db', db] } } })
  assert.equal(claudeCodeCommand(resp), `claude mcp add market-thermometer -- "${exe}" mcp -db "${db}"`)
  assert.equal(claudeCodeCommand({ ...resp, command: '/usr/local/bin/mt', args: ['mcp', '-db', '/srv/mt.db'] }), 'claude mcp add market-thermometer -- /usr/local/bin/mt mcp -db /srv/mt.db')
  assert.equal(mcpServersJSON(null), '')
  assert.equal(claudeCodeCommand(null), '')
})

test('the stored key mask never becomes the API key input value', () => {
  const resp = savedResp()
  const mask = resp.apiKeyMask
  const form = readAIForm(resp)
  // 由响应生成的表单初值里任何字段都不含掩码。
  for (const [field, value] of Object.entries(form)) assert.ok(!String(value).includes(mask), `form.${field} must not carry the mask`)
  const input = apiKeyInputProps(resp, form, true)
  assert.equal(input.value, '')
  assert.equal(input.disabled, false)
  assert.ok(input.placeholder.includes(mask), 'the mask is only shown as placeholder text')
  // 切换预设、清空密钥后输入框的值仍然不是掩码。
  for (const preset of AI_PRESETS) assert.equal(apiKeyInputProps(resp, applyPreset(form, preset.id), preset.needsKey).value, '', preset.id)
  const cleared = apiKeyInputProps(resp, { ...form, clearApiKey: true, apiKey: '' }, true)
  assert.equal(cleared.value, '')
  assert.equal(cleared.disabled, true)
  // 只有用户本次输入才会进入输入框。
  assert.equal(apiKeyInputProps(resp, { ...form, apiKey: 'sk-typed' }, true).value, 'sk-typed')
  // 保存结果写回共享配置快照时同样不带掩码。
  assert.ok(!JSON.stringify(withSavedAI({ listen: ':8080', news: {} }, resp)).includes(mask))
})

test('API key placeholder without a stored key depends on whether the provider needs one', () => {
  const form = readAIForm(null)
  assert.deepEqual(apiKeyInputProps({ apiKeySet: false }, form, true), { value: '', disabled: false, placeholder: 'sk-...' })
  assert.equal(apiKeyInputProps({ apiKeySet: false }, form, false).placeholder, '可留空')
  assert.equal(apiKeyInputProps({ apiKeySet: true }, form, true).placeholder, '***（留空保持不变）')
})
