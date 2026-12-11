import assert from 'node:assert/strict'
import test from 'node:test'
import * as aiSettings from './aiSettings.ts'
import { AI_PROVIDER, aiEnabledBody, aiProbeBody, aiSaveBody, aiStatusText, apiKeyInputProps, hostChanged, readAIForm, validateAIForm, withSavedAI } from './aiSettings.ts'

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

test('v4 D3: generic OpenAI-compatible only — no vendor presets, provider is always custom', () => {
  const form = readAIForm(savedResp())
  assert.equal('AI_PRESETS' in aiSettings, false, 'no vendor preset list is exported')
  assert.equal('applyPreset' in aiSettings, false)
  assert.equal(AI_PROVIDER, 'custom')
  assert.equal(aiSaveBody(form).provider, 'custom', 'a config saved under an old vendor preset is re-saved as custom')
  const other = { ...form, baseUrl: 'https://llm.example.org/v1' }
  assert.equal(hostChanged(other, savedResp().config.baseUrl), true)
  assert.equal(hostChanged({ ...form, baseUrl: 'https://API.deepseek.com/beta' }, savedResp().config.baseUrl), false)
  assert.equal(hostChanged(form, ''), false)
})

test('v4 P7: the instant enable switch sends only saved values and never a key or an unsaved draft', () => {
  const resp = savedResp()
  const off = aiEnabledBody(resp, false)
  assert.equal(off.enabled, false)
  assert.equal(off.baseUrl, resp.config.baseUrl)
  assert.equal(off.model, resp.config.model)
  assert.equal(off.newsLlmTags, true, 'news auto-tagging keeps the server value')
  assert.equal('apiKey' in off, false)
  assert.equal('clearApiKey' in off, false)
  assert.equal(aiEnabledBody({ ...resp, newsLlmTags: false }, true).newsLlmTags, false)
})

test('validation rejects unsafe urls, masks and out-of-range numbers', () => {
  const form = readAIForm(savedResp())
  assert.equal(validateAIForm(form), '')
  assert.match(validateAIForm({ ...form, baseUrl: 'ftp://x' }), /http/)
  assert.match(validateAIForm({ ...form, baseUrl: 'https://u:p@x.example.com/v1' }), /账号口令/)
  assert.match(validateAIForm({ ...form, baseUrl: 'https://x.example.com/v1?k=1' }), /查询参数/)
  assert.match(validateAIForm({ ...form, model: '' }), /模型 id/)
  assert.match(validateAIForm({ ...form, temperature: 3 }), /温度/)
  assert.match(validateAIForm({ ...form, maxToolSteps: 50 }), /工具步数/)
  assert.match(validateAIForm({ ...form, apiKey: 'sk-***1234' }), /掩码/)
  assert.equal(validateAIForm({ ...form, enabled: false, baseUrl: '', model: '' }), '')
})

test('probe body uses the unsaved form and only sends a typed key', () => {
  const form = { ...readAIForm(savedResp()), baseUrl: 'http://127.0.0.1:11434/v1', model: 'local-model' }
  assert.deepEqual(aiProbeBody(form), { baseUrl: 'http://127.0.0.1:11434/v1', model: 'local-model', useProxy: false })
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
  // 换了接口地址、清空密钥后输入框的值仍然不是掩码。
  assert.equal(apiKeyInputProps(resp, { ...form, baseUrl: 'https://llm.example.org/v1' }, true).value, '')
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
