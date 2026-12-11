import {
  ADVISORY_COMMENT_RULES,
  PHRASE_RULES,
  findDocProseRule,
  findPhraseRule,
  findProseRule,
  findUiWordsRule,
} from './prose-rules.mjs'

export {
  ADVISORY_COMMENT_RULES,
  PHRASE_RULES,
  findDocProseRule,
  findPhraseRule,
  findProseRule,
  findUiWordsRule,
}

export const IGNORED_DIRS = new Set([
  'node_modules',
  '.git',
  'dist',
  'built',
  'build',
  'gen',
  '.direnv',
  '.claude',
  'test-results',
  'coverage',
  'testdata',
])

export const EXTENSIONS = new Set([
  '.ts',
  '.tsx',
  '.js',
  '.jsx',
  '.vue',
  '.go',
  '.proto',
  '.md',
  '.mdx',
  '.css',
  '.scss',
  '.mjs',
])

// 4. Third-person singular verbs used as function names (Rule 2 AGENTS.md)
const BANNED_THIRD_PERSON_FUNCTIONS = [
  'carries',
  'attends',
  'reads',
  'opens',
  'closes',
  'speaks',
  'hears',
  'stands',
  'sits',
  'names',
  'tells',
  'holds',
  'hangs',
  'answers',
  'asks',
  'reaches',
  'leaves',
  'makes',
  'takes',
  'keeps',
  'finds',
  'shows',
  'comes',
  'goes',
  'puts',
  'runs',
  'gives',
  'sets',
  'brings',
  'leads',
  'lies',
  'draws',
  'writes',
  'knows',
  'warns',
  'chooses',
  'destroys',
  'erases',
  'stays',
  'owes',
  'says',
]

// 9. Narrative words in Go test function names
export const NARRATIVE_GO_TEST_WORDS = [
  'Refusal',
  'RatherThan',
  'Says',
  'Stands',
  'Standing',
  'Leaves',
  'Leaving',
  'Holds',
  'Holding',
  'Takes',
  'Brings',
  'Gives',
  'Comes',
  'Hands',
  'Put',
  'Gone',
  'Written',
  'Drawn',
  'Seen',
  'Done',
  'Kept',
  'Told',
  'Cut',
  'Beside',
  'Under',
  'Behind',
  'Wears',
  'Wearing',
  'Worn',
  'Dressed',
  'Dresses',
  'Speaks',
  'Breathes',
  'Eats',
]

/** A Go test function name as words: TestScopeGoes_WhenClosed reads "scope goes when closed". */
export function getGoTestWords(funcName) {
  return funcName
    .replace(/^Test/, '')
    .replace(/_/g, ' ')
    .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
    .replace(/([A-Z])([A-Z][a-z])/g, '$1 $2')
    .toLowerCase()
    .trim()
}

export const RE_GO_SUBTEST = /\bt\.Run\(\s*"((?:[^"\\]|\\.)*)"/
export const MANIFEST_TEXT_KEYS = new Set([
  'title',
  'description',
  'detail',
  'label',
  'placeholder',
  'message',
  'name',
])
export const RE_ANY_STRING = /"((?:[^"\\]|\\.)*)"|'((?:[^'\\]|\\.)*)'|`([^`]*)`/g
export const RE_GO_TEST_MESSAGE = /\bt\.(?:Errorf|Fatalf|Fatal|Error|Logf|Log)\s*\(/

export const RE_TS_THIRD_PERSON_FUNC = new RegExp(
  `\\b(?:function|const)\\s+(${BANNED_THIRD_PERSON_FUNCTIONS.join('|')})\\s*(?:=\\s*(?:async\\s*)?\\(|\\()`,
)

export const RE_GO_THIRD_PERSON_FUNC = new RegExp(
  `func\\s+(?:\\([^)]+\\)\\s*)?(${BANNED_THIRD_PERSON_FUNCTIONS.map((w) => `[${w[0]}${w[0].toUpperCase()}]${w.slice(1)}`).join('|')})\\s*\\(`,
)

// A function named with a verb and one bare participle or adjective (`getActive`, `createResponded`,
// `getEmitted`) does not say what it returns or acts on. The name takes an object (`getActiveTab`,
// `getEmittedEvents`) or becomes a predicate (`isActive`, `hasEmitted`). Names with `is`, `has`, `can`,
// `assert`, `expect` and `set` are not matched: they are predicates, assertions or property setters.
const STATE_NAME_VERBS = [
  'get',
  'find',
  'list',
  'read',
  'check',
  'create',
  'load',
  'make',
  'build',
  'resolve',
  'fetch',
  'write',
  'count',
  'collect',
  'take',
  'wait',
  'run',
  'open',
  'start',
  'stop',
  'close',
  'select',
  'pick',
  'locate',
  'lookup',
  'walk',
  'parse',
  'format',
  'render',
  'remove',
  'save',
  'update',
  'apply',
  'use',
  'new',
  'mount',
]
const RE_STATE_NAME = new RegExp(`^(?:${STATE_NAME_VERBS.join('|')})([A-Z][a-z0-9]+)$`)
const STATE_WORDS = new Set([
  'Known',
  'Shown',
  'Chosen',
  'Drawn',
  'Spoken',
  'Forgotten',
  'Hidden',
  'Kept',
  'Led',
  'Lit',
  'Done',
  'Seen',
  'Given',
  'Active',
  'Live',
  'Idle',
  'Empty',
  'Pending',
  'Other',
  'Stale',
  'Fake',
  'Raw',
  'Wide',
  'Rough',
  'Coarse',
  'Sole',
  'Due',
  'Distinct',
  'Nearest',
  'Closest',
  'Furthest',
  'Longest',
  'Tallest',
  'Largest',
  'Quietest',
  'Upper',
  'Ahead',
  'Before',
  'After',
  'Manual',
  'Ready',
  'Positive',
])
const STATE_NOUNS = new Set([
  'Heading',
  'Listing',
  'Setting',
  'Mapping',
  'Padding',
  'Binding',
  'Routing',
  'Spacing',
  'Warning',
  'Building',
  'Wiring',
  'Ranking',
  'Timing',
  'Reading',
  'Ending',
  'Sizing',
  'Drawing',
  'Rendering',
  'Offering',
  'Training',
  'String',
  'Thing',
  'Spring',
  'Ring',
  'Morning',
  'Evening',
  'Opening',
  'Beginning',
  'Meaning',
  'Saving',
  'Finding',
  'Greeting',
  'Casing',
  'Coding',
  'Encoding',
  'Logging',
  'Tracing',
  'Indexing',
  'Hashing',
  'Sampling',
  'Proofreading',
  'Scheduling',
  'Chunking',
  'Embedding',
  'Recording',
  'Handling',
  'Nesting',
  'Filing',
  'Engineering',
  'Feed',
  'Seed',
  'Speed',
  'Need',
  'Embed',
  'Bed',
  'Shed',
  'Sled',
  'Red',
  'Fed',
  'Wed',
  'Weed',
  'Keybinding',
  'Bookkeeping',
  'Ping',
  'Spelling',
  'Deferred',
])

export function isStateName(name) {
  const m = RE_STATE_NAME.exec(name)
  if (!m) return false
  const word = m[1]
  if (STATE_NOUNS.has(word)) return false
  return (
    STATE_WORDS.has(word) ||
    /(?:ed|ing)$/.test(word) ||
    /^Un(?!d|der|it|ion|iq|ix|til|icode)[a-z]{3,}/.test(word)
  )
}

const RE_GO_FUNC_NAME = /^func\s+(?:\([^)]*\)\s*)?([A-Za-z0-9_]+)\s*[[(]/
const RE_TS_FUNC_NAMES = [
  /\bfunction\*?\s+([A-Za-z0-9_$]+)\s*[(<]/,
  /\b(?:const|let|var)\s+([A-Za-z0-9_$]+)\s*(?::[^=]+)?=\s*(?:async\s+)?(?:\(|[A-Za-z0-9_$]+\s*=>|function\b|vi\.fn\b)/,
  /^\s+(?:(?:public|private|protected|static|async|override)\s+)*([A-Za-z0-9_$]+)\s*(?:<[^>]*>)?\([^)]*\)\s*(?::[^{=;]+)?\{\s*$/,
]

export function findDeclaredFunctionName(line, isGo) {
  if (isGo) return RE_GO_FUNC_NAME.exec(line)?.[1]
  for (const re of RE_TS_FUNC_NAMES) {
    const m = re.exec(line)
    if (m) return m[1]
  }
  return undefined
}

export const RE_TS_TEST_TITLE = /\b(?:describe|it|test)\s*\(\s*['"`]([^'"`]*)['"`]/
export const RE_GO_TEST_FUNC = /^func\s+(Test[A-Za-z0-9_]+)\s*\(/
export const RE_GO_TEST_ASSERTION_NARRATIVE =
  /\bt\.(?:Errorf|Fatalf|Fatal|Error)\s*\(\s*["`']([^"`']*(?:stands\s+(?:at|in|under|on|over|against|behind)|told\s+(?:to|of|apart)|never\s+told|was\s+told|held\s+by|held\s+open|held\s+apart|held\s+to|left\s+behind|nobody\s+asked|nobody\s+named|nobody\s+has\s+answered)[^"`']*)["`']/i
export const RE_PROMISE_WAKE = /\bnew\s+Promise(?:\s*<[^>]+>)?\s*\(\s*\(\s*wake\s*[,)]/
export const RE_FUNC_NAP = /\b(?:const|let|var|function)\s+nap\s*(?:=|\()/
export const RE_WORDS_FILE = /(?:^|[A-Za-z])[Ww]ords\.ts$/
export const RE_UI_STRING = /'((?:[^'\\]|\\.)*)'|"((?:[^"\\]|\\.)*)"|`([^`]*)`/g
export const RE_ERROR_STRING =
  /(?:errors\.New|fmt\.Errorf|throw\s+new\s+Error|new\s+ConnectError)\s*\(\s*["`']([^"`']*)["`']/
export const MAX_GO_TEST_NAME_LENGTH = 60
export const MAX_TS_TEST_TITLE_LENGTH = 90
