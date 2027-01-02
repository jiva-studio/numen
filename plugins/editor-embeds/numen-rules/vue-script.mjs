import { findVariable } from './scope.mjs'

function stripBlockComments(text) {
  let result = ''
  let cursor = 0
  while (cursor < text.length) {
    const open = text.indexOf('/*', cursor)
    if (open === -1) {
      result += text.slice(cursor)
      break
    }
    result += text.slice(cursor, open)
    const close = text.indexOf('*/', open + 2)
    if (close === -1) break
    cursor = close + 2
  }
  return result
}

function getScriptBody(sourceCode, script) {
  if (script.startTag && script.endTag) {
    return sourceCode.text.slice(script.startTag.range[1], script.endTag.range[0])
  }
  const text = sourceCode.getText(script)
  const openEnd = text.indexOf('>')
  const closeStart = text.lastIndexOf('<')
  if (openEnd === -1 || closeStart <= openEnd) return text
  return text.slice(openEnd + 1, closeStart)
}

function countScriptCodeLines(sourceCode, script) {
  const stripped = stripBlockComments(getScriptBody(sourceCode, script))
  return stripped.split('\n').filter((l) => {
    const t = l.trim()
    return t.length > 0 && !t.startsWith('//')
  }).length
}

export const maxInlineProps = {
  meta: {
    type: 'problem',
    docs: {
      description:
        'Enforce extracting large props interfaces (> 6 fields) into a separate types file',
    },
    schema: [
      {
        type: 'object',
        properties: {
          max: {
            type: 'integer',
            minimum: 1,
          },
        },
        additionalProperties: false,
      },
    ],
    messages: {
      tooManyProps:
        'defineProps has {{count}} inline fields (max: {{max}}). Extract props into a separate *.types.ts file.',
    },
  },
  create(context) {
    const max = context.options[0]?.max ?? 6

    function countLocalMembers(typeNode, seen = new Set()) {
      if (!typeNode) return 0
      if (typeNode.type === 'TSTypeLiteral') return typeNode.members?.length || 0
      if (typeNode.type === 'TSIntersectionType') {
        return typeNode.types.reduce((total, part) => total + countLocalMembers(part, seen), 0)
      }
      if (typeNode.type === 'TSTypeReference' && typeNode.typeName.type === 'Identifier') {
        const name = typeNode.typeName.name
        if (seen.has(name)) return 0
        const declaration = findVariable(context, typeNode, name)?.defs[0]?.node
        if (!declaration) return 0
        const next = new Set(seen)
        next.add(name)
        if (declaration.type === 'TSInterfaceDeclaration') {
          return declaration.body.body.length
        }
        if (declaration.type === 'TSTypeAliasDeclaration') {
          return countLocalMembers(declaration.typeAnnotation, next)
        }
      }
      return 0
    }

    return {
      'CallExpression[callee.name="defineProps"] > TSTypeParameterInstantiation'(node) {
        const typeParam = node.params[0]
        if (!typeParam) return
        const count = countLocalMembers(typeParam)
        if (count > max) {
          context.report({
            node: typeParam,
            messageId: 'tooManyProps',
            data: { count, max },
          })
        }
      },
    }
  },
}

export const vueScriptSections = {
  meta: {
    type: 'layout',
    docs: {
      description:
        'Enforce the canonical order of the top-level statements of a script setup: props and events, state, hooks, handlers, helpers',
    },
    messages: {
      outOfOrder:
        '{{kind}} "{{name}}" comes after {{previous}}. Order of a script: props and events, state, hooks, handlers (on<Action>), helpers.',
    },
    schema: [],
  },
  create(context) {
    const HOOKS = new Set([
      'watch',
      'watchEffect',
      'watchSyncEffect',
      'watchPostEffect',
      'onMounted',
      'onUnmounted',
      'onBeforeMount',
      'onBeforeUnmount',
      'onUpdated',
      'onBeforeUpdate',
      'onActivated',
      'onDeactivated',
      'onErrorCaptured',
      'onScopeDispose',
    ])
    const MACROS = new Set([
      'defineProps',
      'defineEmits',
      'defineModel',
      'defineSlots',
      'defineOptions',
      'defineExpose',
      'withDefaults',
    ])
    const KINDS = { 1: 'props or events', 3: 'state', 4: 'hook', 5: 'handler', 6: 'helper' }

    const isFunction = (node) =>
      node?.type === 'ArrowFunctionExpression' || node?.type === 'FunctionExpression'

    function getCalleeName(node) {
      const call = node?.type === 'AwaitExpression' ? node.argument : node
      return call?.type === 'CallExpression' && call.callee.type === 'Identifier'
        ? call.callee.name
        : null
    }

    // The rank and name of a top-level statement; null for a statement that has no place in the order.
    function classify(statement) {
      if (statement.type === 'FunctionDeclaration') {
        return { rank: /^on[A-Z]/.test(statement.id.name) ? 5 : 6, name: statement.id.name }
      }
      if (statement.type === 'ExpressionStatement') {
        const callee = getCalleeName(statement.expression)
        if (MACROS.has(callee)) return { rank: 1, name: callee }
        return { rank: HOOKS.has(callee) ? 4 : 3, name: callee ?? 'statement' }
      }
      if (statement.type !== 'VariableDeclaration') return null
      const declarator = statement.declarations[0]
      const name = declarator.id.type === 'Identifier' ? declarator.id.name : 'destructuring'
      const callee = getCalleeName(declarator.init)
      if (MACROS.has(callee)) return { rank: 1, name }
      if (HOOKS.has(callee)) return { rank: 4, name }
      // A function held in a constant cannot move before the statements that call it at once (it is not hoisted),
      // so only a handler named on<Action> takes a place in the order.
      if (isFunction(declarator.init)) return /^on[A-Z]/.test(name) ? { rank: 5, name } : null
      return { rank: 3, name }
    }

    return {
      Program(program) {
        let previous = null
        for (const statement of program.body) {
          const placed = classify(statement)
          if (!placed) continue
          if (previous && placed.rank < previous.rank) {
            context.report({
              node: statement,
              messageId: 'outOfOrder',
              data: {
                kind: KINDS[placed.rank] ?? 'statement',
                name: placed.name,
                previous: `${KINDS[previous.rank]} "${previous.name}"`,
              },
            })
          }
          if (!previous || placed.rank > previous.rank) previous = placed
        }
      },
    }
  },
}

export const maxScriptLines = {
  meta: {
    type: 'problem',
    docs: {
      description:
        'Enforce maximum lines of executable code in <script> (excluding comments and blanks)',
    },
    messages: {
      tooManyLines:
        'Script has {{count}} executable code lines (max: {{max}}). Decompose into composables or sub-components.',
    },
    schema: [
      {
        type: 'object',
        properties: {
          max: { type: 'integer', minimum: 1 },
        },
        additionalProperties: false,
      },
    ],
  },
  create(context) {
    const max = context.options[0]?.max ?? 100
    return {
      Program() {
        const docFrag = context.sourceCode.parserServices.getDocumentFragment?.()
        const scripts =
          docFrag?.children?.filter((c) => c.type === 'VElement' && c.name === 'script') ?? []
        if (scripts.length === 0) return

        const codeLines = scripts.reduce(
          (total, script) => total + countScriptCodeLines(context.sourceCode, script),
          0,
        )

        if (codeLines > max) {
          context.report({
            node: scripts[0],
            messageId: 'tooManyLines',
            data: { count: codeLines, max },
          })
        }
      },
    }
  },
}

export const booleanPropNaming = {
  meta: {
    type: 'suggestion',
    docs: {
      description: 'Enforce boolean props to use is/has/can prefix according to AGENTS.md rule 6',
    },
    messages: {
      invalidBooleanPrefix:
        'Boolean prop "{{name}}" must use prefix is/has/can (e.g. is{{capitalized}}).',
    },
  },
  create(context) {
    const services = context.sourceCode.parserServices
    const checker = services?.program?.getTypeChecker() ?? null

    function reportIfInvalidBooleanName(name, reportNode) {
      if (!name || name === 'modelValue' || /^(is|has|can)[A-Z]/.test(name)) return
      const capitalized = name.charAt(0).toUpperCase() + name.slice(1)
      context.report({
        node: reportNode,
        messageId: 'invalidBooleanPrefix',
        data: { name, capitalized },
      })
    }

    function isAstBooleanType(typeAnnotation) {
      if (!typeAnnotation) return false
      if (typeAnnotation.type === 'TSBooleanKeyword') return true
      if (typeAnnotation.type === 'TSUnionType') {
        return typeAnnotation.types.some((t) => t.type === 'TSBooleanKeyword')
      }
      return false
    }

    function isTsBooleanType(type) {
      if (checker.typeToString(type) === 'boolean') return true
      if (!type.isUnion()) return false
      let hasTrue = false
      let hasFalse = false
      for (const one of type.types) {
        const text = checker.typeToString(one)
        if (text === 'boolean') return true
        if (text === 'true') hasTrue = true
        if (text === 'false') hasFalse = true
      }
      return hasTrue && hasFalse
    }

    function checkMembers(members, reportNode) {
      for (const member of members) {
        if (member.type !== 'TSPropertySignature') continue
        const name = member.key?.name || member.key?.value
        if (isAstBooleanType(member.typeAnnotation?.typeAnnotation)) {
          reportIfInvalidBooleanName(name, reportNode ?? member.key)
        }
      }
    }

    return {
      'CallExpression[callee.name="defineProps"] > TSTypeParameterInstantiation'(node) {
        const typeParam = node.params[0]
        if (!typeParam) return
        if (typeParam.type === 'TSTypeLiteral') {
          checkMembers(typeParam.members, null)
          return
        }
        if (checker) {
          const tsNode = services.esTreeNodeToTSNodeMap.get(typeParam)
          if (tsNode) {
            const type = checker.getTypeAtLocation(tsNode)
            for (const prop of type.getProperties()) {
              const declarations = prop.getDeclarations() ?? []
              if (
                declarations.length > 0 &&
                declarations.every((one) => one.getSourceFile().isDeclarationFile)
              ) {
                continue
              }
              const propType = checker.getTypeOfSymbolAtLocation(prop, tsNode)
              if (isTsBooleanType(propType)) {
                reportIfInvalidBooleanName(prop.getName(), typeParam)
              }
            }
            return
          }
        }
        if (typeParam.type !== 'TSTypeReference' || typeParam.typeName.type !== 'Identifier') return
        const declaration = findVariable(context, typeParam, typeParam.typeName.name)?.defs[0]?.node
        if (declaration?.type === 'TSInterfaceDeclaration') {
          checkMembers(declaration.body.body, typeParam)
        } else if (
          declaration?.type === 'TSTypeAliasDeclaration' &&
          declaration.typeAnnotation.type === 'TSTypeLiteral'
        ) {
          checkMembers(declaration.typeAnnotation.members, typeParam)
        }
      },
    }
  },
}
