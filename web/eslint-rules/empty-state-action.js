// local/empty-state-action（v4 P14，方案第 9 节③）：每个空状态都要给下一步。
// <EmptyState …> 必须写 action：有下一步时给按钮或站内链接；确实没有可做的（例如筛选结果为空、不用调仓）
// 写 action={null}，让“没有下一步”成为看得见的决定，而不是漏写。
//
// 规则作用于 tsc 编译后的 JS：<EmptyState title="…" /> 已变成 _jsx(EmptyState, { title: "…" })。
// 展开写法（{...props}）由类型检查兜底（EmptyStateProps.action 必填），这里放行。

const JSX_FACTORY = /^_?(jsx|jsxs|jsxDEV)$/

function isEmptyState(node) {
  if (!node) return false
  if (node.type === 'Identifier') return node.name === 'EmptyState'
  return node.type === 'MemberExpression' && !node.computed && node.property.type === 'Identifier' && node.property.name === 'EmptyState'
}

function propName(prop) {
  if (prop.type !== 'Property' || prop.computed) return undefined
  return prop.key.type === 'Identifier' ? prop.key.name : prop.key.type === 'Literal' ? String(prop.key.value) : undefined
}

export default {
  meta: {
    type: 'problem',
    docs: { description: 'Every <EmptyState> must state its next step (action), or action={null} when there is none' },
    schema: [],
    messages: {
      missingAction: '空状态要给下一步：给 EmptyState 写 action（按钮或站内链接）；确实没有可做的事时写 action={null}（方案第 9 节③）。',
      undefinedAction: 'action 不能是 undefined：没有下一步时写 action={null}。',
    },
  },
  create(context) {
    return {
      CallExpression(node) {
        const callee = node.callee
        const name = callee.type === 'Identifier' ? callee.name : callee.type === 'MemberExpression' && callee.property.type === 'Identifier' ? callee.property.name : ''
        if (!JSX_FACTORY.test(name) || !isEmptyState(node.arguments[0])) return
        const props = node.arguments[1]
        if (!props || props.type !== 'ObjectExpression') {
          context.report({ node, messageId: 'missingAction' })
          return
        }
        if (props.properties.some((prop) => prop.type === 'SpreadElement')) return
        const action = props.properties.find((prop) => propName(prop) === 'action')
        if (!action) {
          context.report({ node, messageId: 'missingAction' })
          return
        }
        if (action.value.type === 'Identifier' && action.value.name === 'undefined') context.report({ node: action, messageId: 'undefinedAction' })
      },
    }
  },
}
