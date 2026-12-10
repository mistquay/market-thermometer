// local/safe-external-link：<a> 的 href 只要不是站内链接，就必须经 safeExternalURL / safeHref 过滤
// （只放行 http/https，AGENTS.md 安全红线），并带 rel 含 noopener。
//
// 规则作用于 tsc 编译后的 JS：<a href={x} rel="…"> 已变成 _jsx("a", { href: x, rel: "…" })。
// 站内链接（放行，避免误报）：
// - 字符串或模板字面量以 "#" 或 "/"（非 "//"）开头，例如 "#/overview"、`#/quote/${code}`；
// - 调用 options.internalHelpers 里的站内链接构造函数，例如 quoteHash(item)、pageHref('backtest')；
// - options.internalConstants 里的站内链接常量，例如 PERP_SETTINGS_HREF；
// - 指向上述值的 const 变量，以及 const link = targetLink(...) 的 link.href。
// 其余写法（任意变量、成员、函数调用、http/https 字面量）一律视为外链。

const DEFAULTS = {
  safe: ['safeExternalURL', 'safeHref'],
  internalHelpers: ['quoteHash', 'multiFactorHref', 'targetLink', 'hashHref', 'pageHref'],
  internalConstants: ['PERP_SETTINGS_HREF', 'AI_SETTINGS_HREF'],
}
const JSX_FACTORY = /^_?(jsx|jsxs|jsxDEV)$/
const SCHEME = /^[a-z][a-z0-9+.-]*:/i
const RANK = { internal: 0, safe: 1, unknown: 2, external: 3 }

const worst = (...kinds) => kinds.reduce((a, b) => (RANK[b] > RANK[a] ? b : a), 'internal')

function classifyText(text) {
  if (text.startsWith('#') || (text.startsWith('/') && !text.startsWith('//'))) return 'internal'
  if (SCHEME.test(text) || text.startsWith('//')) return 'external'
  return 'unknown'
}

function propName(prop) {
  if (prop.type !== 'Property' || prop.computed) return undefined
  return prop.key.type === 'Identifier' ? prop.key.name : prop.key.type === 'Literal' ? String(prop.key.value) : undefined
}

export default {
  meta: {
    type: 'problem',
    docs: { description: 'External <a href> must go through safeExternalURL/safeHref and carry rel="noopener"' },
    schema: [{
      type: 'object',
      properties: {
        safe: { type: 'array', items: { type: 'string' } },
        internalHelpers: { type: 'array', items: { type: 'string' } },
        internalConstants: { type: 'array', items: { type: 'string' } },
      },
      additionalProperties: false,
    }],
    messages: {
      unsafeHref: '外链 href 须经 safeExternalURL / safeHref 过滤（只放行 http/https）；站内链接请写成 "#/…" 字面量或用 quoteHash 等站内链接函数。',
      missingNoopener: '外链须带 rel，且包含 noopener（建议 rel="noopener noreferrer"）。',
    },
  },
  create(context) {
    const options = { ...DEFAULTS, ...(context.options[0] ?? {}) }
    const safeFns = new Set(options.safe)
    const internalFns = new Set(options.internalHelpers)
    const internalConsts = new Set(options.internalConstants)
    const sourceCode = context.sourceCode

    function resolveConstInit(identifier) {
      for (let scope = sourceCode.getScope(identifier); scope; scope = scope.upper) {
        const variable = scope.set.get(identifier.name)
        if (!variable) continue
        if (variable.defs.length !== 1) return undefined
        const def = variable.defs[0]
        if (def.type === 'Variable' && def.parent?.kind === 'const' && def.node.init) return def.node.init
        return undefined
      }
      return undefined
    }

    function calleeName(call) {
      return call.type === 'CallExpression' && call.callee.type === 'Identifier' ? call.callee.name : undefined
    }

    function classify(node, depth = 0) {
      if (!node || depth > 5) return 'unknown'
      switch (node.type) {
        case 'Literal':
          if (node.value === null) return 'internal'
          return typeof node.value === 'string' ? classifyText(node.value) : 'unknown'
        case 'TemplateLiteral':
          return classifyText(node.quasis[0]?.value.cooked ?? '')
        case 'CallExpression': {
          const name = calleeName(node)
          if (safeFns.has(name)) return 'safe'
          if (internalFns.has(name)) return 'internal'
          return 'unknown'
        }
        case 'Identifier': {
          if (node.name === 'undefined') return 'internal'
          if (internalConsts.has(node.name)) return 'internal'
          return classify(resolveConstInit(node), depth + 1)
        }
        case 'MemberExpression': {
          // const link = targetLink(...)；href={link.href}
          if (!node.computed && node.property.name === 'href' && node.object.type === 'Identifier') {
            const init = resolveConstInit(node.object)
            if (init && internalFns.has(calleeName(init))) return 'internal'
          }
          return 'unknown'
        }
        case 'ConditionalExpression':
          return worst(classify(node.consequent, depth + 1), classify(node.alternate, depth + 1))
        case 'LogicalExpression':
          return worst(classify(node.left, depth + 1), classify(node.right, depth + 1))
        default:
          return 'unknown'
      }
    }

    return {
      CallExpression(node) {
        if (node.callee.type !== 'Identifier' || !JSX_FACTORY.test(node.callee.name)) return
        const [tag, props] = node.arguments
        if (tag?.type !== 'Literal' || tag.value !== 'a' || props?.type !== 'ObjectExpression') return
        const href = props.properties.find((p) => propName(p) === 'href')
        if (!href) return
        const kind = classify(href.value)
        if (kind === 'internal') return
        if (kind !== 'safe') {
          context.report({ node: href, messageId: 'unsafeHref' })
          return
        }
        const rel = props.properties.find((p) => propName(p) === 'rel')
        const relText = rel?.value.type === 'Literal' && typeof rel.value.value === 'string' ? rel.value.value : ''
        if (!relText.split(/\s+/).includes('noopener')) context.report({ node: rel ?? href, messageId: 'missingNoopener' })
      },
    }
  },
}
