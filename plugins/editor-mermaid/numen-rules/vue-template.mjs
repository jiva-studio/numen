/** The attributes that name a control or an image to a person. */
const LITERAL_TEXT_ATTRIBUTES = new Set([
  'title',
  'aria-label',
  'aria-placeholder',
  'aria-roledescription',
  'aria-valuetext',
  'label',
  'placeholder',
  'alt',
])

export const handlerNaming = {
  meta: {
    type: 'suggestion',
    docs: {
      description:
        'Enforce on<Action> for a function a template binds to an event, and forbid a handle... prefix on any function of the script',
    },
    messages: {
      invalidHandlerName:
        'Event handler "{{name}}" must be named on{{capitalized}}. A name that starts with "handle" is forbidden.',
      forbiddenHandlePrefix:
        'Function "{{name}}" starts with "handle". Name what it does, or on{{capitalized}} when it answers an event.',
    },
  },
  create(context) {
    const services = context.sourceCode.parserServices
    if (!services?.defineTemplateBodyVisitor) return {}
    const declared = new Map()
    const bound = new Set()

    const declare = (name, node) => {
      declared.set(name, node)
      if (/^handle[A-Z]/.test(name)) {
        context.report({
          node,
          messageId: 'forbiddenHandlePrefix',
          data: { name, capitalized: name.slice('handle'.length) },
        })
      }
    }

    // The function a handler expression of the template names: `foo`, `foo($event)`.
    const getBoundName = (expression) => {
      if (expression?.type === 'VOnExpression') return getBoundName(expression.body[0]?.expression)
      if (expression?.type === 'Identifier') return expression.name
      if (expression?.type === 'CallExpression' && expression.callee.type === 'Identifier')
        return expression.callee.name
      return null
    }

    return services.defineTemplateBodyVisitor(
      {
        "VAttribute[directive=true][key.name.name='on']"(node) {
          const name = getBoundName(node.value?.expression)
          if (name) bound.add(name)
        },
        "VElement[name='template']:exit"(node) {
          if (node.parent.type !== 'VDocumentFragment') return
          for (const name of bound) {
            const at = declared.get(name)
            if (!at || /^on[A-Z]/.test(name) || /^handle[A-Z]/.test(name)) continue
            context.report({
              node: at,
              messageId: 'invalidHandlerName',
              data: { name, capitalized: name.charAt(0).toUpperCase() + name.slice(1) },
            })
          }
        },
      },
      {
        'Program > FunctionDeclaration'(node) {
          if (node.id) declare(node.id.name, node.id)
        },
        'Program > VariableDeclaration > VariableDeclarator'(node) {
          const isFunction =
            node.init?.type === 'ArrowFunctionExpression' ||
            node.init?.type === 'FunctionExpression'
          if (node.id.type === 'Identifier' && isFunction) declare(node.id.name, node.id)
        },
      },
    )
  },
}

export const noLiteralText = {
  meta: {
    type: 'problem',
    docs: {
      description:
        'Forbid text a person reads in a component: a text node of the template, a static aria-label, title, label, placeholder or alt, and a literal text default in withDefaults come from the words of the slice',
    },
    messages: {
      literalText:
        'The text "{{text}}" is written in the template. Read it from the words of the slice.',
      literalAttribute:
        'The {{name}} "{{text}}" is written in the template. Read it from the words of the slice.',
      literalDefault:
        'The default for "{{name}}" ("{{text}}") is written in withDefaults. Take it as a required prop or read it from the words of the slice.',
    },
    schema: [],
  },
  create(context) {
    const services = context.sourceCode.parserServices
    if (!services?.defineTemplateBodyVisitor) return {}
    const hasLetter = (text) => /\p{L}/u.test(text)
    let propsVarName = null
    const defaultProps = new Map()
    const textUsedProps = new Set()

    function checkExpression(node, report) {
      if (!node) return
      if (node.type === 'Literal' && typeof node.value === 'string') {
        if (hasLetter(node.value)) report(node, node.value.trim())
        return
      }
      if (node.type === 'TemplateLiteral') {
        const text = node.quasis.map((q) => q.value.cooked ?? q.value.raw).join('')
        if (hasLetter(text)) report(node, text.trim())
        for (const expr of node.expressions) checkExpression(expr, report)
        return
      }
      if (node.type === 'ConditionalExpression') {
        checkExpression(node.consequent, report)
        checkExpression(node.alternate, report)
        return
      }
      if (node.type === 'LogicalExpression') {
        checkExpression(node.left, report)
        checkExpression(node.right, report)
        return
      }
      if (node.type === 'BinaryExpression' && node.operator === '+') {
        checkExpression(node.left, report)
        checkExpression(node.right, report)
      }
    }

    function collectPropRefs(node) {
      if (!node) return
      if (node.type === 'Identifier') {
        textUsedProps.add(node.name)
        return
      }
      if (
        node.type === 'MemberExpression' &&
        !node.computed &&
        node.object.type === 'Identifier' &&
        node.object.name === propsVarName &&
        node.property.type === 'Identifier'
      ) {
        textUsedProps.add(node.property.name)
        return
      }
      if (node.type === 'TemplateLiteral') {
        for (const expr of node.expressions) collectPropRefs(expr)
        return
      }
      if (node.type === 'ConditionalExpression') {
        collectPropRefs(node.consequent)
        collectPropRefs(node.alternate)
        return
      }
      if (node.type === 'LogicalExpression') {
        if (node.operator !== '&&') collectPropRefs(node.left)
        collectPropRefs(node.right)
        return
      }
      if (node.type === 'BinaryExpression' && node.operator === '+') {
        collectPropRefs(node.left)
        collectPropRefs(node.right)
      }
    }

    return services.defineTemplateBodyVisitor(
      {
        VText(node) {
          if (hasLetter(node.value))
            context.report({ node, messageId: 'literalText', data: { text: node.value.trim() } })
        },
        'VElement > VExpressionContainer'(node) {
          checkExpression(node.expression, (at, text) =>
            context.report({ node: at, messageId: 'literalText', data: { text } }),
          )
          collectPropRefs(node.expression)
        },
        'VAttribute[directive=false]'(node) {
          const name = node.key.name
          const text = node.value?.value
          if (LITERAL_TEXT_ATTRIBUTES.has(name) && typeof text === 'string' && hasLetter(text)) {
            context.report({ node, messageId: 'literalAttribute', data: { name, text } })
          }
        },
        'VAttribute[directive=true][key.name.name="bind"]'(node) {
          const name = node.key.argument?.type === 'VIdentifier' ? node.key.argument.name : null
          const expr = node.value?.expression
          if (name && LITERAL_TEXT_ATTRIBUTES.has(name)) {
            checkExpression(expr, (at, text) =>
              context.report({ node: at, messageId: 'literalAttribute', data: { name, text } }),
            )
            collectPropRefs(expr)
            return
          }
          if (expr?.type === 'ObjectExpression') {
            for (const prop of expr.properties) {
              if (prop.type !== 'Property') continue
              const key =
                prop.key.type === 'Identifier'
                  ? prop.key.name
                  : prop.key.type === 'Literal'
                    ? String(prop.key.value)
                    : null
              if (key && LITERAL_TEXT_ATTRIBUTES.has(key)) collectPropRefs(prop.value)
            }
          }
        },
        "VElement[name='template']:exit"(node) {
          if (node.parent.type !== 'VDocumentFragment') return
          for (const [name, valueNode] of defaultProps) {
            if (!textUsedProps.has(name)) continue
            checkExpression(valueNode, (at, text) =>
              context.report({ node: at, messageId: 'literalDefault', data: { name, text } }),
            )
          }
        },
      },
      {
        'CallExpression[callee.name="withDefaults"]'(node) {
          if (node.parent?.type === 'VariableDeclarator' && node.parent.id.type === 'Identifier') {
            propsVarName = node.parent.id.name
          }
          const defaults = node.arguments[1]
          if (defaults?.type !== 'ObjectExpression') return
          for (const prop of defaults.properties) {
            if (prop.type !== 'Property') continue
            const name =
              prop.key.type === 'Identifier'
                ? prop.key.name
                : prop.key.type === 'Literal'
                  ? String(prop.key.value)
                  : null
            if (name) defaultProps.set(name, prop.value)
          }
        },
      },
    )
  },
}
