export const enforceVueReactivityInComposable = {
  meta: {
    type: 'suggestion',
    docs: {
      description:
        'Enforce that any use* function contains Vue reactivity primitives, or rename to create*',
    },
    messages: {
      missingReactivity:
        'Function "{{name}}" starts with "use" but contains no Vue reactivity primitives (ref, computed, watch, etc.). Rename to create{{suffix}} or pure service.',
    },
  },
  create(context) {
    const REACTIVITY_NAMES = new Set([
      'ref',
      'shallowRef',
      'computed',
      'watch',
      'watchEffect',
      'watchSyncEffect',
      'watchPostEffect',
      'reactive',
      'shallowReactive',
      'toRef',
      'toRefs',
      'toValue',
      'onMounted',
      'onUnmounted',
      'onBeforeMount',
      'onBeforeUnmount',
      'onUpdated',
      'onBeforeUpdate',
      'onScopeDispose',
      'provide',
      'inject',
      'useTemplateRef',
    ])

    function checkFunction(node, name) {
      if (!name || !/^use[A-Z]/.test(name)) return
      let hasReactivity = false

      // Traverse descendants to find reactivity calls or other use* calls
      function inspect(n) {
        if (!n || hasReactivity) return
        if (n.type === 'CallExpression') {
          let calleeName = ''
          if (n.callee.type === 'Identifier') {
            calleeName = n.callee.name
          } else if (
            n.callee.type === 'MemberExpression' &&
            n.callee.property.type === 'Identifier'
          ) {
            calleeName = n.callee.property.name
          }
          if (REACTIVITY_NAMES.has(calleeName) || /^use[A-Z]/.test(calleeName)) {
            hasReactivity = true
            return
          }
        }
        for (const key of Object.keys(n)) {
          if (key === 'parent') continue
          const child = n[key]
          if (Array.isArray(child)) {
            for (const c of child) {
              if (c && typeof c === 'object' && c.type) inspect(c)
            }
          } else if (child && typeof child === 'object' && child.type) {
            inspect(child)
          }
        }
      }

      inspect(node.body)

      if (!hasReactivity) {
        const suffix = name.slice(3)
        context.report({
          node: node.id || node,
          messageId: 'missingReactivity',
          data: { name, suffix },
        })
      }
    }

    return {
      FunctionDeclaration(node) {
        if (node.id) checkFunction(node, node.id.name)
      },
      VariableDeclarator(node) {
        if (
          node.id?.type === 'Identifier' &&
          (node.init?.type === 'ArrowFunctionExpression' ||
            node.init?.type === 'FunctionExpression')
        ) {
          checkFunction(node.init, node.id.name)
        }
      },
    }
  },
}

export const noCommentOnlyCatch = {
  meta: {
    type: 'problem',
    docs: { description: 'Forbid a catch block that holds no statement, a comment included' },
    messages: {
      emptyCatch:
        'A catch block with no statement hides the failure. Handle it: log it, return it as a result, or leave out the try.',
    },
  },
  create(context) {
    return {
      CatchClause(node) {
        if (node.body.body.length === 0) context.report({ node, messageId: 'emptyCatch' })
      },
    }
  },
}

export const noDoubleTypeAssertion = {
  meta: {
    type: 'problem',
    docs: {
      description:
        'Forbid fake double type assertions (e.g. as unknown as T, as any as T) to prevent AI type-safety bypasses',
    },
    messages: {
      forbiddenDoubleAssertion:
        'Double type assertion ("as unknown as T" / "as any as T") is forbidden. Fix the underlying type signature instead of forcing a cast.',
    },
  },
  create(context) {
    return {
      TSAsExpression(node) {
        if (node.expression?.type === 'TSAsExpression') {
          const innerType = node.expression.typeAnnotation?.type
          if (innerType === 'TSUnknownKeyword' || innerType === 'TSAnyKeyword') {
            context.report({
              node,
              messageId: 'forbiddenDoubleAssertion',
            })
          }
        }
      },
    }
  },
}

export const thinComputed = {
  meta: {
    type: 'problem',
    docs: {
      description:
        'Enforce that computed properties in Vue components remain thin projections without loops, sorting, or multi-step business logic',
    },
    messages: {
      tooManyStatements:
        'computed() has {{count}} statements (max: {{max}}). Extract data transformations and business logic into a pure module.',
      forbiddenBranch:
        'Branching ({{kind}}) inside computed() in a .vue file is forbidden. Move conditional business logic into a composable or pure module.',
      forbiddenLoop:
        'Loops inside computed() in a .vue file are forbidden. Move iteration and data transformation into a pure module.',
      forbiddenTransform:
        'Array .{{method}}() inside computed() in a .vue file is forbidden. Move sorting, filtering, and reduction into a pure module.',
    },
    schema: [
      {
        type: 'object',
        properties: {
          maxStatements: { type: 'integer', minimum: 1 },
        },
        additionalProperties: false,
      },
    ],
  },
  create(context) {
    const maxStatements = context.options[0]?.maxStatements ?? 3
    const LOOP_TYPES = new Set([
      'ForStatement',
      'ForInStatement',
      'ForOfStatement',
      'WhileStatement',
      'DoWhileStatement',
    ])
    const FORBIDDEN_ARRAY_METHODS = new Set(['sort', 'reduce', 'some', 'every'])

    function inspectBody(node, state) {
      if (!node) return
      if (node.type === 'SwitchStatement') {
        context.report({
          node,
          messageId: 'forbiddenBranch',
          data: { kind: 'switch' },
        })
        return
      }
      if (node.type === 'IfStatement') {
        state.ifCount += 1
        if (state.ifCount > 1) {
          context.report({
            node,
            messageId: 'forbiddenBranch',
            data: { kind: 'multiple if statements' },
          })
        }
      }
      if (LOOP_TYPES.has(node.type)) {
        context.report({
          node,
          messageId: 'forbiddenLoop',
        })
        return
      }
      if (
        node.type === 'CallExpression' &&
        node.callee?.type === 'MemberExpression' &&
        node.callee.property?.type === 'Identifier' &&
        FORBIDDEN_ARRAY_METHODS.has(node.callee.property.name)
      ) {
        context.report({
          node: node.callee.property,
          messageId: 'forbiddenTransform',
          data: { method: node.callee.property.name },
        })
      }
      for (const key of Object.keys(node)) {
        if (key === 'parent') continue
        const child = node[key]
        if (Array.isArray(child)) {
          for (const item of child) {
            if (item && typeof item === 'object' && item.type) inspectBody(item, state)
          }
        } else if (child && typeof child === 'object' && child.type) {
          inspectBody(child, state)
        }
      }
    }

    function inspectFunction(reportNode, fn) {
      if (fn.body?.type === 'BlockStatement') {
        const count = fn.body.body.length
        if (count > maxStatements) {
          context.report({
            node: reportNode,
            messageId: 'tooManyStatements',
            data: { count, max: maxStatements },
          })
        }
      }
      inspectBody(fn.body, { ifCount: 0 })
    }

    return {
      'CallExpression[callee.name="computed"]'(node) {
        const arg = node.arguments?.[0]
        if (!arg) return
        if (arg.type === 'ArrowFunctionExpression' || arg.type === 'FunctionExpression') {
          inspectFunction(node, arg)
          return
        }
        if (arg.type !== 'ObjectExpression') return
        for (const prop of arg.properties) {
          if (prop.type !== 'Property' || prop.computed) continue
          const key = prop.key?.name ?? prop.key?.value
          if (key !== 'get' && key !== 'set') continue
          if (
            prop.value?.type === 'ArrowFunctionExpression' ||
            prop.value?.type === 'FunctionExpression'
          ) {
            inspectFunction(prop, prop.value)
          }
        }
      },
    }
  },
}
