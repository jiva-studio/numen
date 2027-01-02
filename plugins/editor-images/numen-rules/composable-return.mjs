import { findVariable } from './scope.mjs'

/** A function whose name says it builds a part of a window: a composable or a factory. */
const isPartName = (name) => /^(use|create)[A-Z]/.test(name)

/** True when a variable is bound to what a use* or create* call returns, whole or destructured. */
function isBoundToPart(variable) {
  const definition = variable?.defs[0]?.node
  if (definition?.type !== 'VariableDeclarator') return false
  const init =
    definition.init?.type === 'AwaitExpression' ? definition.init.argument : definition.init
  if (init?.type !== 'CallExpression') return false
  const callee = init.callee.type === 'MemberExpression' ? init.callee.property : init.callee
  return callee.type === 'Identifier' && isPartName(callee.name)
}

// The primitive types that hold data, by the name TypeScript prints for them; the literal types are found by the type itself.
const DATA_TYPE_NAMES = new Set([
  'string',
  'number',
  'boolean',
  'bigint',
  'undefined',
  'null',
  'void',
  'never',
  'true',
  'false',
])

// The names of a group that only wraps what a function returns; a group takes the name of the thing it holds.
const WRAPPER_GROUP_NAMES = new Set([
  'base',
  'parts',
  'services',
  'frame',
  'helpers',
  'utils',
  'deps',
])

export const maxComposableReturnProperties = {
  meta: {
    type: 'problem',
    docs: {
      description:
        'Enforce a maximum number of properties a composable (use*) or a factory (create*) returns, and a factory takes in its input object, whether it returns an object literal, a call result or a typed value, and forbid groups that only bundle',
    },
    messages: {
      tooManyReturnedProperties:
        '"{{name}}" returns {{count}} properties (max: {{max}}). Decompose into smaller focused composables or factories, or group the result into named parts.',
      spreadInReturn:
        '"{{name}}" spreads an object into what it returns, which hides how many properties it returns. Name each property.',
      spreadOfInput:
        '"{{name}}" spreads a value it did not build into what it returns, which hides what the result holds. Name each property.',
      tooManyInputProperties:
        '"{{name}}" takes {{count}} properties in its input (max: {{max}}). Narrow the input to what the function uses, or split the function.',
      singleKeyGroup:
        '"{{name}}" returns the group "{{group}}" with one key. A group of one key adds a level and no meaning: return the key itself.',
      wrapperGroup:
        '"{{name}}" returns the group "{{group}}", a name that wraps and does not say what the group holds. Return its members, or name the group after the thing it holds.',
      reexposedGroup:
        '"{{name}}" returns the group "{{group}}" that only re-exposes {{count}} members of the parts it calls. Let the consumer take the parts, or give the group a meaning of its own.',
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
    const max = context.options[0]?.max ?? 8
    const services = context.sourceCode.parserServices
    const checker = services?.program?.getTypeChecker() ?? null

    // The object literal a returned expression is: the literal itself, or the literal a returned
    // identifier is declared with.
    function getReturnedObject(argument) {
      if (argument?.type === 'ObjectExpression') return argument
      if (argument?.type !== 'Identifier') return null
      const declarator = findVariable(context, argument, argument.name)?.defs[0]?.node
      return declarator?.type === 'VariableDeclarator' &&
        declarator.init?.type === 'ObjectExpression'
        ? declarator.init
        : null
    }

    // True when a value holds data only: primitives, and objects and arrays declared in the project whose
    // members are data in turn. A words constant and a plain record are data; a service, a callback and a
    // type from a declaration file (a Ref, a Map, a Date) are not.
    function isPlainData(type, node, seen = new Set()) {
      if (type.isLiteral() || DATA_TYPE_NAMES.has(checker.typeToString(type))) return true
      if (type.isUnionOrIntersection())
        return type.types.every((one) => isPlainData(one, node, seen))
      if (seen.has(type)) return true
      seen.add(type)
      if (checker.isArrayType(type) || checker.isTupleType(type)) {
        return checker.getTypeArguments(type).every((one) => isPlainData(one, node, seen))
      }
      if (type.getCallSignatures().length > 0 || type.getConstructSignatures().length > 0)
        return false
      const declarations = type.getSymbol()?.getDeclarations() ?? []
      if (
        declarations.length === 0 ||
        declarations.some((one) => one.getSourceFile().isDeclarationFile)
      )
        return false
      return type
        .getProperties()
        .every((one) => isPlainData(checker.getTypeOfSymbolAtLocation(one, node), node, seen))
    }

    // The properties of the project's own object type that are no plain data, or null when there is no such type.
    // A record of data only counts none: it is not a bag of dependencies. A type declared in a declaration file
    // (a Ref, a Promise, an array) is not a bag of the function's own either.
    function countDependencyProperties(argument) {
      if (!checker) return null
      const tsNode = services.esTreeNodeToTSNodeMap.get(argument)
      if (!tsNode) return null
      const type = checker.getNonNullableType(checker.getTypeAtLocation(tsNode))
      const members = type.isUnion() ? type.types : [type]
      let most = null
      for (const member of members) {
        const declarations = member.getSymbol()?.getDeclarations() ?? []
        const isOwn =
          declarations.length > 0 &&
          declarations.every((one) => !one.getSourceFile().isDeclarationFile)
        if (!isOwn || checker.isArrayType(member) || checker.isTupleType(member)) continue
        if (member.getCallSignatures().length > 0) continue
        const count = member
          .getProperties()
          .filter(
            (one) => !isPlainData(checker.getTypeOfSymbolAtLocation(one, tsNode), tsNode),
          ).length
        most = Math.max(most ?? 0, count)
      }
      return most
    }

    // True when the value of a property is plain data, which no count of dependencies includes.
    function isDataValue(value) {
      if (!checker) return false
      const tsNode = services.esTreeNodeToTSNodeMap.get(value)
      return tsNode ? isPlainData(checker.getTypeAtLocation(tsNode), tsNode) : false
    }

    function countTypeProperties(argument) {
      return countDependencyProperties(argument) ?? 0
    }

    // The members of a parameter that is an object pattern, an inline type literal or a type declared in the
    // file, or else the properties of its type when type information is available.
    function countInputProperties(param) {
      const target = param.type === 'AssignmentPattern' ? param.left : param
      const counted = countDependencyProperties(target)
      if (counted !== null) return counted
      if (target.type === 'ObjectPattern') return target.properties.length
      const annotation = target.typeAnnotation?.typeAnnotation
      if (annotation?.type === 'TSTypeLiteral') return annotation.members.length
      if (annotation?.type !== 'TSTypeReference' || annotation.typeName.type !== 'Identifier')
        return 0
      const declaration = findVariable(context, annotation, annotation.typeName.name)?.defs[0]?.node
      if (declaration?.type === 'TSInterfaceDeclaration') return declaration.body.body.length
      if (
        declaration?.type === 'TSTypeAliasDeclaration' &&
        declaration.typeAnnotation.type === 'TSTypeLiteral'
      ) {
        return declaration.typeAnnotation.members.length
      }
      return 0
    }

    function checkInput(params, fnName) {
      if (!fnName.startsWith('create')) return
      for (const param of params) {
        const count = countInputProperties(param)
        if (count > max) {
          context.report({
            node: param,
            messageId: 'tooManyInputProperties',
            data: { name: fnName, count, max },
          })
        }
      }
    }

    // True when a spread takes a value from outside the function: a parameter, a captured variable, a member or a
    // call result. A value the function builds as an object literal is a part it names itself.
    function isSpreadOfInput(argument, fn) {
      if (argument.type !== 'Identifier') return true
      const declarator = findVariable(context, argument, argument.name)?.defs[0]?.node
      const isOwn =
        declarator?.type === 'VariableDeclarator' &&
        declarator.init?.type === 'ObjectExpression' &&
        declarator.range[0] >= fn.range[0] &&
        declarator.range[1] <= fn.range[1]
      return !isOwn
    }

    function isReexport(member) {
      let value = member.value
      if (value.type === 'MemberExpression') {
        while (value.type === 'MemberExpression') value = value.object
      }
      return value.type === 'Identifier' && isBoundToPart(findVariable(context, value, value.name))
    }

    function checkGroups(node, fnName) {
      for (const prop of node.properties) {
        if (prop.type !== 'Property' || prop.value.type !== 'ObjectExpression') continue
        const group = prop.key.name ?? prop.key.value
        const members = prop.value.properties.filter((one) => one.type === 'Property')
        if (WRAPPER_GROUP_NAMES.has(group)) {
          context.report({ node: prop, messageId: 'wrapperGroup', data: { name: fnName, group } })
          continue
        }
        if (members.length === 1) {
          context.report({ node: prop, messageId: 'singleKeyGroup', data: { name: fnName, group } })
          continue
        }
        const count = members.filter(isReexport).length
        if (count >= 3) {
          context.report({
            node: prop,
            messageId: 'reexposedGroup',
            data: { name: fnName, group, count },
          })
        }
      }
    }

    function checkReturnedObject(argument, fnName, fn) {
      if (!fnName || !isPartName(fnName) || !argument) return
      const node = getReturnedObject(argument)
      let count = 0
      let hasFactorySpread = false
      if (node) {
        for (const prop of node.properties) {
          if (prop.type === 'Property') {
            if (!isDataValue(prop.value)) count++
          } else if (prop.type === 'SpreadElement') {
            // A composable names every property it returns; a factory that spreads a part it built is counted by its type, and one that spreads a value it did not build is reported.
            if (fnName.startsWith('use')) {
              context.report({ node: prop, messageId: 'spreadInReturn', data: { name: fnName } })
            } else {
              if (isSpreadOfInput(prop.argument, fn)) {
                context.report({ node: prop, messageId: 'spreadOfInput', data: { name: fnName } })
              }
              hasFactorySpread = true
            }
          }
        }
        if (hasFactorySpread) count = Math.max(count, countTypeProperties(node))
        checkGroups(node, fnName)
      } else {
        count = countTypeProperties(argument)
      }
      if (count > max) {
        context.report({
          node: node ?? argument,
          messageId: 'tooManyReturnedProperties',
          data: { name: fnName, count, max },
        })
      }
    }

    const NESTED_FUNCTION_TYPES = new Set([
      'FunctionDeclaration',
      'FunctionExpression',
      'ArrowFunctionExpression',
    ])

    function collectReturnStatements(node, returns) {
      if (!node || typeof node !== 'object') return
      if (NESTED_FUNCTION_TYPES.has(node.type)) return
      if (node.type === 'ReturnStatement') {
        returns.push(node)
        return
      }
      for (const key of Object.keys(node)) {
        if (key === 'parent') continue
        const child = node[key]
        if (Array.isArray(child)) {
          for (const item of child) {
            if (item && typeof item === 'object' && item.type)
              collectReturnStatements(item, returns)
          }
        } else if (child && typeof child === 'object' && child.type) {
          collectReturnStatements(child, returns)
        }
      }
    }

    function checkBody(body, fnName) {
      if (body.type !== 'BlockStatement') {
        checkReturnedObject(body, fnName, body.parent)
        return
      }
      const returns = []
      collectReturnStatements(body, returns)
      for (const stmt of returns) {
        checkReturnedObject(stmt.argument, fnName, body.parent)
      }
    }

    return {
      'FunctionDeclaration:exit'(node) {
        if (node.id) {
          checkInput(node.params, node.id.name)
          checkBody(node.body, node.id.name)
        }
      },
      'VariableDeclarator:exit'(node) {
        const init = node.init
        if (node.id?.type !== 'Identifier' || !init) return
        if (init.type === 'ArrowFunctionExpression' || init.type === 'FunctionExpression') {
          checkInput(init.params, node.id.name)
          checkBody(init.body, node.id.name)
        }
      },
    }
  },
}
