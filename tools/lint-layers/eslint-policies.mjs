/** The globals a pure core is not allowed to reach for, and the port for each. */
export const lifetimes = [
  { name: 'requestAnimationFrame', port: 'the schedule a Clock carries' },
  { name: 'cancelAnimationFrame', port: 'the cancel a Clock carries' },
  { name: 'matchMedia', port: 'a prop, or CSS where the browser already knows' },
]

/** The globals of the browser page, which `model/` code and components take through a port. */
export const pageGlobals = ['window', 'document', 'navigator', 'location']

/** The lookups by which a component would find its own children in the document. */
export const templateRefProperties = ['querySelector', 'querySelectorAll', 'getElementById'].map(
  (property) => ({
    object: 'document',
    property,
    message: 'a component finding its own children takes a template ref',
  }),
)

/**
 * The rules that ban globals in one block: the lifetimes always, and, where `pagePort` says how
 * the files reach them instead, the page globals, bare and through `globalThis`. ESLint replaces
 * the options of a rule set again in a later block instead of merging them, so every block that
 * bans globals takes its whole list from here.
 *
 * @param {string | undefined} pagePort How the files reach the page globals
 * @param {Array<object>} properties The other properties the block bans
 * @returns {Record<string, unknown>}
 */
export function createGlobalRules(pagePort, properties = []) {
  const lifetimeGlobals = lifetimes.map(({ name, port }) => ({
    name,
    message: `${name} has a lifetime a test must hold still — take ${port}`,
  }))
  if (!pagePort) return { 'no-restricted-globals': ['error', ...lifetimeGlobals] }
  const message = (name) => `${name} belongs to the browser page — ${pagePort}`
  return {
    'no-restricted-globals': [
      'error',
      ...lifetimeGlobals,
      ...pageGlobals.map((name) => ({ name, message: message(name) })),
    ],
    'no-restricted-properties': [
      'error',
      ...properties,
      ...pageGlobals.map((property) => ({
        object: 'globalThis',
        property,
        message: message(property),
      })),
    ],
  }
}

/**
 * Selectors that ban the wall clock (`Date.now()`, `new Date()`) and the monotonic clock
 * (`performance.now()`). When `clockFunction` names a function declaration, the wall clock is
 * allowed inside that declaration only; `monotonicFunction` does the same for `performance.now()`.
 *
 * @param {string | undefined} clockFunction Name of the one function that reads the wall clock
 * @param {string | undefined} monotonicFunction Name of the one function that reads the monotonic clock
 * @returns {Array<{ selector: string, message: string }>}
 */
export function createClockSelectors(clockFunction, monotonicFunction) {
  const inside = (name) => (name ? `:not(FunctionDeclaration[id.name="${name}"] *)` : '')
  const message = 'the clock is a port — take the now a Clock carries'
  return [
    {
      selector: `MemberExpression[object.name="Date"][property.name="now"]${inside(clockFunction)}`,
      message,
    },
    {
      selector: `MemberExpression[object.type="MemberExpression"][object.object.name="globalThis"][object.property.name="Date"][property.name="now"]${inside(clockFunction)}`,
      message,
    },
    {
      selector: `NewExpression[callee.name="Date"][arguments.length=0]${inside(clockFunction)}`,
      message,
    },
    {
      selector: `NewExpression[callee.type="MemberExpression"][callee.object.name="globalThis"][callee.property.name="Date"][arguments.length=0]${inside(clockFunction)}`,
      message,
    },
    { selector: `CallExpression[callee.name="Date"]${inside(clockFunction)}`, message },
    {
      selector: `CallExpression[callee.type="MemberExpression"][callee.object.name="globalThis"][callee.property.name="Date"]${inside(clockFunction)}`,
      message,
    },
    {
      selector: `MemberExpression[object.name="performance"][property.name="now"]${inside(monotonicFunction)}`,
      message,
    },
  ]
}

/**
 * Selectors that ban scheduling with the machine's timers. A pure module takes the schedule it
 * runs on from its caller.
 *
 * @returns {Array<{ selector: string, message: string }>}
 */
export function createTimerSelectors() {
  const message = 'a timer has a lifetime a test must control — take the schedule a Clock carries'
  return [
    { selector: 'CallExpression[callee.name=/^(setTimeout|setInterval)$/]', message },
    { selector: 'CallExpression[callee.property.name=/^(setTimeout|setInterval)$/]', message },
  ]
}

/**
 * The selectors every non-test source file obeys: the clocks, randomness and measuring the window.
 * `measureFunction` names the one function declaration that measures an element.
 *
 * @param {{ clockFunction?: string, monotonicFunction?: string, measureFunction?: string }} options The sanctioned functions
 * @returns {Array<{ selector: string, message: string }>}
 */
export function createDeterminismSelectors({
  clockFunction,
  monotonicFunction,
  measureFunction,
} = {}) {
  const inside = (name) => (name ? `:not(FunctionDeclaration[id.name="${name}"] *)` : '')
  return [
    ...createClockSelectors(clockFunction, monotonicFunction),
    {
      selector: 'MemberExpression[object.name="Math"][property.name="random"]',
      message: 'the same input gives the same numbers on any machine on any day',
    },
    {
      selector: `MemberExpression[property.name="getBoundingClientRect"]${inside(measureFunction)}`,
      message: 'what the window measures is a port — take it as a value',
    },
    {
      selector: 'MemberExpression[property.name="matchMedia"]',
      message: 'a reader who asks for less motion is answered in CSS',
    },
  ]
}

/**
 * The block for the pure segments (`lib/`, `domain/`): the determinism selectors and the timers.
 * A package that sets `no-restricted-syntax` for its sources adds this block after its own.
 *
 * @param {{ clockFunction?: string, monotonicFunction?: string }} options The sanctioned clock functions
 * @returns {object}
 */
export function createPureSegmentConfig(options = {}) {
  return {
    files: ['**/lib/**/*.ts', '**/domain/**/*.ts'],
    ignores: [
      '**/*.test.ts',
      '**/*.stories.ts',
      '**/fixtures/**',
      '**/testing/**',
      '.storybook/**',
      ...(options.portIgnores || []),
    ],
    rules: {
      'no-restricted-syntax': [
        'error',
        ...createDeterminismSelectors(options),
        ...createTimerSelectors(),
      ],
    },
  }
}

/**
 * The blocks that ban, in the sources of `files`, the calls that read the clock, randomness or the
 * window, and the pure segments' own block after them. A block replaces the `no-restricted-syntax`
 * of an earlier one instead of merging with it, so the port block alone would drop the timers the
 * base bans in `lib/` and `domain/`. It sets no `no-restricted-globals`: the base configuration bans
 * the globals, and a list set here would replace the one of the base.
 *
 * @param {{ files: string[], ignores?: string[], clockFunction?: string, monotonicFunction?: string, measureFunction?: string }} options
 * @returns {Array<object>}
 */
export function createPortConfig({ files, ignores = [], ...clockFunctions }) {
  return [
    {
      files,
      ignores,
      rules: {
        'no-restricted-syntax': ['error', ...createDeterminismSelectors(clockFunctions)],
      },
    },
    createPureSegmentConfig(clockFunctions),
  ]
}

/**
 * The rules every package enforces on every file, tests included. A promise is awaited, returned
 * or given an error channel; `void` never discards a value; no block or function body is empty.
 *
 * @param {{ isTyped?: boolean }} options `isTyped` adds the rules that need type information
 * @returns {Record<string, unknown>}
 */
export function createStrictRules({ isTyped = true } = {}) {
  return {
    'no-void': 'error',
    'no-empty': ['error', { allowEmptyCatch: false }],
    'no-empty-function': 'off',
    '@typescript-eslint/no-empty-function': 'error',
    '@typescript-eslint/consistent-type-imports': 'error',
    '@typescript-eslint/no-non-null-assertion': 'error',
    ...(isTyped
      ? {
          '@typescript-eslint/no-unnecessary-condition': 'error',
          '@typescript-eslint/no-unnecessary-type-assertion': 'error',
          '@typescript-eslint/require-await': 'error',
          '@typescript-eslint/unbound-method': 'error',
          '@typescript-eslint/no-floating-promises': ['error', { ignoreVoid: false }],
          '@typescript-eslint/no-misused-promises': 'error',
          '@typescript-eslint/await-thenable': 'error',
          '@typescript-eslint/switch-exhaustiveness-check': [
            'error',
            { considerDefaultExhaustiveForUnions: true },
          ],
        }
      : {}),
  }
}

/**
 * The strict rules for plain JavaScript files, which carry no TypeScript plugin and no type
 * information.
 *
 * @returns {Record<string, unknown>}
 */
export function createStrictScriptRules() {
  return {
    'no-void': 'error',
    'no-empty': ['error', { allowEmptyCatch: false }],
    'no-empty-function': 'error',
  }
}
