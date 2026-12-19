/** The globals a pure segment may not reach: the window, the document, storage, timers, observers and the network. */
const BROWSER_GLOBALS = new Set([
  'window',
  'document',
  'navigator',
  'localStorage',
  'sessionStorage',
  'location',
  'history',
  'screen',
  'performance',
  'getComputedStyle',
  'matchMedia',
  'innerWidth',
  'innerHeight',
  'screenX',
  'screenY',
  'setTimeout',
  'clearTimeout',
  'setInterval',
  'clearInterval',
  'requestAnimationFrame',
  'cancelAnimationFrame',
  'requestIdleCallback',
  'cancelIdleCallback',
  'queueMicrotask',
  'ResizeObserver',
  'IntersectionObserver',
  'MutationObserver',
  'fetch',
  'XMLHttpRequest',
  'WebSocket',
  'EventSource',
  'Worker',
  'CSS',
  'alert',
  'confirm',
  'prompt',
])

/** The DOM types a pure segment may not name when they are the platform's own and no file declares them. */
const DOM_TYPES = new Set([
  'Element',
  'Node',
  'ParentNode',
  'ChildNode',
  'NodeList',
  'Document',
  'DocumentFragment',
  'ShadowRoot',
  'Window',
  'Navigator',
  'Storage',
  'Location',
  'History',
  'EventTarget',
  'Event',
  'KeyboardEvent',
  'MouseEvent',
  'PointerEvent',
  'WheelEvent',
  'DragEvent',
  'ClipboardEvent',
  'FocusEvent',
  'InputEvent',
  'TouchEvent',
  'CustomEvent',
  'UIEvent',
  'CompositionEvent',
  'MessageEvent',
  'StorageEvent',
  'DOMRect',
  'DOMRectReadOnly',
  'DOMTokenList',
  'DOMException',
  'Range',
  'Selection',
  'CSSStyleDeclaration',
  'ResizeObserverSize',
  'ResizeObserverEntry',
  'DataTransfer',
])

const isPlatformElementType = (name) => /^(HTML|SVG|MathML)\w*Element$/.test(name)

/** The members that build, query or listen to the DOM, wherever the object came from. */
const DOM_MEMBERS = new Set([
  'addEventListener',
  'removeEventListener',
  'dispatchEvent',
  'createElement',
  'createElementNS',
  'createTextNode',
  'createRange',
  'createDocumentFragment',
  'querySelector',
  'querySelectorAll',
  'getElementById',
  'getBoundingClientRect',
  'appendChild',
  'replaceChildren',
  'setAttribute',
  'removeAttribute',
  'classList',
  'dataset',
  'innerHTML',
  'execCommand',
  'getSelection',
])

/** The platform ports of `@numen/ui`: a pure segment takes what they provide as a parameter. */
const PLATFORM_PORTS = new Set([
  'doc',
  'win',
  'nav',
  'hasWindow',
  'hasDocument',
  'measureWindow',
  'measureRect',
  'measureElementRect',
  'getNow',
  'getCurrentDate',
  'getMonotonicNow',
  'browserClock',
  'browserViewport',
  'onNextFrame',
  'loadWailsRuntime',
  'openExternalUrl',
  'interceptExternalLinks',
])

const isFrameworkImport = (source) =>
  source === 'vue' ||
  source === 'pinia' ||
  source === 'vue-router' ||
  source.startsWith('@vue/') ||
  source.endsWith('.vue')

const isUndeclared = (reference) => !reference.resolved || reference.resolved.defs.length === 0

export const pureSegment = {
  meta: {
    type: 'problem',
    docs: {
      description:
        'Keep a lib segment pure TypeScript: no Vue, DOM, browser global, timer, clock or platform port',
    },
    messages: {
      framework: 'A pure segment imports no Vue, Pinia or component: "{{ source }}".',
      global:
        'A pure segment does not reach the browser global "{{ name }}"; take it as a parameter.',
      domType:
        'A pure segment does not name the DOM type "{{ name }}"; describe the fields it reads.',
      domMember: 'A pure segment does not build, query or listen to the DOM: "{{ name }}".',
      port: 'A pure segment does not import the platform port "{{ name }}"; take it as a parameter.',
      clock: 'A pure segment does not read the clock; take the time as a parameter.',
      random:
        'A pure segment does not draw random numbers or identities; take them as a parameter.',
      computed:
        'A pure segment does not reach "{{ name }}" through a computed key; name the member.',
    },
  },
  create(context) {
    const sourceCode = context.sourceCode
    const reportReference = (reference) => {
      const name = reference.identifier.name
      if (!isUndeclared(reference)) return
      if (BROWSER_GLOBALS.has(name)) {
        context.report({ node: reference.identifier, messageId: 'global', data: { name } })
      } else if (DOM_TYPES.has(name) || isPlatformElementType(name)) {
        context.report({ node: reference.identifier, messageId: 'domType', data: { name } })
      }
    }
    const findVariable = (node) => {
      for (let one = sourceCode.getScope(node); one; one = one.upper) {
        const found = one.set.get(node.name)
        if (found) return found
      }
      return undefined
    }
    /** The name of a member written `.name` or `['name']`, undefined for a computed key that is not a string. */
    const getMemberName = (node) => {
      if (!node.computed) return node.property.name
      if (node.property.type === 'Literal' && typeof node.property.value === 'string')
        return node.property.value
      if (node.property.type === 'TemplateLiteral' && node.property.expressions.length === 0)
        return node.property.quasis[0].value.cooked
      return undefined
    }
    /**
     * The global an expression stands for: the name `Date`, `globalThis.Date`, `globalThis['Date']`, a constant
     * initialised with one of them (`const D = Date`) and a name destructured from `globalThis` (`const { Date: D } = globalThis`).
     */
    const resolveGlobal = (node, seen = new Set()) => {
      if (node.type === 'MemberExpression') {
        const name = getMemberName(node)
        return name && resolveGlobal(node.object, seen) === 'globalThis' ? name : undefined
      }
      if (node.type !== 'Identifier') return undefined
      const variable = findVariable(node)
      if (!variable || variable.defs.length === 0) return node.name
      if (variable.defs.length !== 1 || seen.has(variable)) return undefined
      seen.add(variable)
      const def = variable.defs[0].node
      if (def?.type !== 'VariableDeclarator' || !def.init) return undefined
      if (def.id.type === 'Identifier') return resolveGlobal(def.init, seen)
      if (def.id.type !== 'ObjectPattern' || resolveGlobal(def.init, seen) !== 'globalThis')
        return undefined
      const property = def.id.properties.find(
        (one) =>
          one.type === 'Property' &&
          one.value.type === 'Identifier' &&
          one.value.name === node.name,
      )
      return property && !property.computed && property.key.type === 'Identifier'
        ? property.key.name
        : undefined
    }
    const isGlobalName = (node, name) => resolveGlobal(node) === name
    /** The message for reaching member `member` of the global `owner`, or undefined when the member is pure. */
    const getImpureMessage = (owner, member) => {
      if (owner === 'Date' && member === 'now') return 'clock'
      if (owner === 'Math' && member === 'random') return 'random'
      if (owner === 'crypto' && (member === 'randomUUID' || member === 'getRandomValues'))
        return 'random'
      return undefined
    }
    const IMPURE_OWNERS = new Map([
      ['Date', 'clock'],
      ['Math', 'random'],
      ['crypto', 'random'],
    ])
    return {
      Program() {
        for (const scope of sourceCode.scopeManager.scopes) {
          for (const reference of scope.references) reportReference(reference)
        }
      },
      ImportDeclaration(node) {
        const source = String(node.source.value)
        if (isFrameworkImport(source))
          context.report({ node, messageId: 'framework', data: { source } })
        if (source !== '@numen/ui') return
        for (const specifier of node.specifiers) {
          const name = specifier.type === 'ImportSpecifier' ? specifier.imported.name : ''
          if (PLATFORM_PORTS.has(name))
            context.report({ node: specifier, messageId: 'port', data: { name } })
        }
      },
      MemberExpression(node) {
        const owner = resolveGlobal(node.object)
        const property = getMemberName(node)
        if (
          owner === 'globalThis' &&
          property !== undefined &&
          (BROWSER_GLOBALS.has(property) || DOM_TYPES.has(property))
        ) {
          context.report({ node, messageId: 'global', data: { name: property } })
        }
        if (property && DOM_MEMBERS.has(property)) {
          context.report({ node: node.property, messageId: 'domMember', data: { name: property } })
        }
        const impure =
          owner && property !== undefined ? getImpureMessage(owner, property) : undefined
        if (impure) context.report({ node, messageId: impure })
        if (owner && property === undefined && node.computed && IMPURE_OWNERS.has(owner)) {
          context.report({ node, messageId: 'computed', data: { name: owner } })
        }
        if (owner === 'globalThis' && property === undefined && node.computed) {
          context.report({ node, messageId: 'computed', data: { name: owner } })
        }
      },
      VariableDeclarator(node) {
        if (node.id.type !== 'ObjectPattern' || !node.init) return
        const owner = resolveGlobal(node.init)
        if (!owner) return
        for (const property of node.id.properties) {
          if (property.type !== 'Property') continue
          const name = property.computed
            ? property.key.type === 'Literal'
              ? String(property.key.value)
              : undefined
            : property.key.name
          const impure = name === undefined ? undefined : getImpureMessage(owner, name)
          if (impure) context.report({ node: property, messageId: impure })
          if (name === undefined && IMPURE_OWNERS.has(owner))
            context.report({ node: property, messageId: 'computed', data: { name: owner } })
          if (
            owner === 'globalThis' &&
            name !== undefined &&
            IMPURE_OWNERS.has(name) === false &&
            (BROWSER_GLOBALS.has(name) || DOM_TYPES.has(name))
          ) {
            context.report({ node: property, messageId: 'global', data: { name } })
          }
        }
      },
      CallExpression(node) {
        if (isGlobalName(node.callee, 'Date')) context.report({ node, messageId: 'clock' })
      },
      NewExpression(node) {
        if (!isGlobalName(node.callee, 'Date')) return
        if (
          node.arguments.length === 0 ||
          node.arguments.some((one) => one.type === 'SpreadElement')
        ) {
          context.report({ node, messageId: 'clock' })
        }
      },
    }
  },
}
