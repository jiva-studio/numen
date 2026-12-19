import assert from 'node:assert/strict'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { test } from 'node:test'
import { getGoReferences } from '../../../lib/graph.mjs'
import {
  MAX_SERVICE_LINES,
  compareDirectories,
  findOversizedServices,
  findPluginBackendLayerInversions,
  findPurePackages,
  findServiceImportsOffAllowList,
  findOversizedBackendPackages,
  findProtocolMismatches,
  readPluginProtocolVersion,
  MAX_FILE_LINES,
  findPluginEntryViolations,
  findPluginSliceShapeViolations,
  lintPlantedFrontend,
  listPluginSlices,
  parseEnabledGoLinters,
  findGoLinterSettingsDrift,
  PLANTED_SLICE_FRONTEND,
  PLANTED_SLICE_REFUSALS,
  readPluginPackageExports,
} from './check.mjs'

const EXPORTS = {
  '@numen/plugin-sdk': {
    '.': './src/index.ts',
    './testing': './src/testing/index.ts',
    './contracts/testing': './src/contracts/testing/index.ts',
    './contracts': './src/contracts/index.ts',
    './vite': './src/vite.ts',
    './internal': './src/internal.ts',
  },
  '@numen/ui': { '.': { import: './dist/index.js' }, './styles.css': './dist/numen-ui.css' },
}

const file = (name, ...values) => ({
  file: name,
  literals: values.map((value, index) => ({ line: index + 1, value })),
})

test('the main entry, the test entries and a stylesheet are clean in a plugin source file', () => {
  const files = [
    file(
      'plugins/a/frontend/index.ts',
      '@numen/plugin-sdk',
      '@numen/plugin-sdk/testing',
      '@numen/plugin-sdk/contracts/testing',
      '@numen/ui',
      '@numen/ui/styles.css',
    ),
  ]
  assert.deepEqual(findPluginEntryViolations(files, EXPORTS), [])
})

test('the contracts entry is clean in a plugin source file, a path below it is reported', () => {
  const found = findPluginEntryViolations(
    [
      file(
        'plugins/a/frontend/index.ts',
        '@numen/plugin-sdk/contracts',
        '@numen/plugin-sdk/contracts/acp',
      ),
    ],
    EXPORTS,
  )
  assert.equal(found.length, 1)
  assert.equal(found[0].line, 2)
  assert.match(found[0].symbol, /is not an entry @numen\/plugin-sdk declares/)
})

test('a contracts entry of a package other than the SDK is reported', () => {
  const exports = {
    ...EXPORTS,
    '@numen/ui': { ...EXPORTS['@numen/ui'], './contracts': './dist/contracts.js' },
  }
  const found = findPluginEntryViolations(
    [file('plugins/a/frontend/index.ts', '@numen/ui/contracts')],
    exports,
  )
  assert.equal(found.length, 1)
  assert.match(found[0].symbol, /reaches past the main entry of @numen\/ui/)
})

test('a build entry is clean in a build configuration file', () => {
  const files = [file('plugins/a/vite.config.ts', '@numen/plugin-sdk/vite')]
  assert.deepEqual(findPluginEntryViolations(files, EXPORTS), [])
})

test('a declared build entry named from a source file is reported with the line', () => {
  const found = findPluginEntryViolations(
    [file('plugins/a/frontend/index.ts', '@numen/ui', '@numen/plugin-sdk/vite')],
    EXPORTS,
  )
  assert.equal(found.length, 1)
  assert.equal(found[0].line, 2)
  assert.match(found[0].symbol, /reaches past the main entry of @numen\/plugin-sdk/)
})

test('a deep path the package does not declare is reported, in a build configuration too', () => {
  const found = findPluginEntryViolations(
    [
      file('plugins/a/vite.config.ts', '@numen/ui/src/index.ts'),
      file('plugins/a/frontend/b.ts', '@numen/plugin-sdk/dist/agent'),
    ],
    EXPORTS,
  )
  assert.equal(found.length, 2)
  assert.match(found[0].symbol, /is not an entry @numen\/ui declares/)
})

test('a package that is not a plugin package is not examined', () => {
  assert.deepEqual(
    findPluginEntryViolations(
      [file('plugins/a/b.ts', 'vue/server-renderer', '@numen/plugin-sdkx/y')],
      EXPORTS,
    ),
    [],
  )
})

test('the exports of the plugin packages of this repository are read', () => {
  const read = readPluginPackageExports()
  assert.ok('.' in read['@numen/plugin-sdk'])
  assert.ok('.' in read['@numen/ui'])
})

test('enabled Go linters are read from the YAML structure', () => {
  const yaml =
    'version: "2"\nlinters:\n  default: none\n  enable:\n    - govet\n    # comment\n    - errcheck\n'
  assert.deepEqual(parseEnabledGoLinters(yaml), ['errcheck', 'govet'])
})

test('linter settings that differ from the root are reported, the import rules and aliases of the SDK are not', () => {
  const root = [
    'linters:',
    '  settings:',
    '    gocritic:',
    '      disabled-checks: [argOrder]',
    '    depguard:',
    '      rules: {core: {deny: [{pkg: os}]}}',
    '    importas:',
    '      alias: [{pkg: a, alias: b}]',
    '    usetesting:',
    '      os-temp-dir: true',
  ].join('\n')
  const sdk = [
    'linters:',
    '  settings:',
    '    gocritic:',
    '      disabled-checks: []',
    '    depguard:',
    '      rules: {sdk: {deny: [{pkg: net}]}}',
    '    importas:',
    '      alias: []',
    '    staticcheck:',
    '      checks: [all]',
  ].join('\n')

  assert.deepEqual(
    findGoLinterSettingsDrift(root, sdk, 'sdk/.golangci.yml').map((one) => one.symbol),
    [
      "settings of linter 'gocritic' differ from root .golangci.yml",
      "settings of linter 'staticcheck' differ from root .golangci.yml",
      "settings of linter 'usetesting' differ from root .golangci.yml",
    ],
  )
  assert.deepEqual(findGoLinterSettingsDrift(root, root, 'sdk/.golangci.yml'), [])
})

const SLICED = [
  'plugins/a/frontend/index.ts',
  'plugins/a/frontend/words.ts',
  'plugins/a/frontend/types.ts',
  'plugins/a/frontend/styles.css',
  'plugins/a/frontend/api/wire.ts',
  'plugins/a/frontend/ui/Tab.vue',
  'plugins/a/frontend/deck/index.ts',
  'plugins/a/frontend/deck/ui/Deck.vue',
  'plugins/a/frontend/deck/model/useDeck.ts',
  'plugins/a/frontend/preset/index.ts',
  'plugins/a/frontend/preset/lib/curve.ts',
  'plugins/b/frontend/index.ts',
  'plugins/b/frontend/ui/Tab.vue',
]

test('a frontend of the entry, the shared files, root segments and slices of segments keeps its shape', () => {
  assert.deepEqual(findPluginSliceShapeViolations(SLICED), [])
  assert.deepEqual(listPluginSlices(SLICED), ['a/deck', 'a/preset'])
})

test('tests, stories and test support are not part of the shape', () => {
  const files = [
    ...SLICED,
    'plugins/a/frontend/kind.test.ts',
    'plugins/a/frontend/Tab.stories.ts',
    'plugins/a/frontend/fixtures/host.ts',
    'plugins/a/frontend/deck/fixtures/deck.ts',
    'plugins/a/frontend/deck/testdata/deck.json',
    'plugins/a/frontend/testing/noLayout.ts',
  ]
  assert.deepEqual(findPluginSliceShapeViolations(files), [])
  assert.deepEqual(listPluginSlices(files), ['a/deck', 'a/preset'])
})

test('a file at the frontend root besides the entry, the words, the types and the stylesheet is reported', () => {
  const found = findPluginSliceShapeViolations([
    ...SLICED,
    'plugins/a/frontend/kind.ts',
    'plugins/a/frontend/Tab.vue',
  ])
  assert.deepEqual(
    found.map((one) => one.file),
    ['plugins/a/frontend/kind.ts', 'plugins/a/frontend/Tab.vue'],
  )
})

test('a slice file outside the segments, a folder that is no segment and a slice with no index are reported', () => {
  const found = findPluginSliceShapeViolations([
    ...SLICED,
    'plugins/a/frontend/deck/kind.ts',
    'plugins/a/frontend/deck/wire/errors.ts',
    'plugins/a/frontend/review/ui/Review.vue',
  ])
  assert.deepEqual(
    found.map((one) => one.file),
    [
      'plugins/a/frontend/deck/kind.ts',
      'plugins/a/frontend/deck/wire/errors.ts',
      'plugins/a/frontend/review',
    ],
  )
  assert.match(found[2].symbol, /the slice review has no index.ts/)
})

test('the slice rule of the golden configuration refuses a deep import and a sibling slice in a planted frontend', () => {
  assert.deepEqual(lintPlantedFrontend(PLANTED_SLICE_FRONTEND), PLANTED_SLICE_REFUSALS)
})

test('the slice rule of the golden configuration passes a frontend that reaches a slice through its index', () => {
  const files = {
    ...PLANTED_SLICE_FRONTEND,
    'frontend/index.ts': "import { alpha } from './alpha'\nexport const both = [alpha]\n",
    'frontend/beta/ui/count.ts':
      "import { shared } from '../../lib/shared'\nexport const count = shared\n",
    'frontend/lib/shared.ts': 'export const shared = 2\n',
  }
  assert.deepEqual(lintPlantedFrontend(files), {})
})

test('a service within the limit is clean', () => {
  const backends = [{ plugin: 'a', serviceLines: MAX_SERVICE_LINES, innerPackages: [] }]
  assert.deepEqual(findOversizedServices(backends), [])
})

test('a service over the limit is reported with the inner packages it lacks', () => {
  const backends = [
    { plugin: 'big', serviceLines: MAX_SERVICE_LINES + 1, innerPackages: ['api', 'domain'] },
    {
      plugin: 'split',
      serviceLines: MAX_SERVICE_LINES + 1,
      innerPackages: ['domain', 'usecase/read', 'ports'],
    },
  ]
  const found = findOversizedServices(backends)
  assert.equal(found.length, 2)
  assert.match(found[0].symbol, /no usecase, ports package/)
  assert.doesNotMatch(found[1].symbol, /; the backend has no/)
})

const serviceImports = (plugin, imports) => {
  const source = `package service\n\nimport (\n${imports.map((one) => `\t"${one}"\n`).join('')})\n`
  return findServiceImportsOffAllowList([
    { file: `plugins/${plugin}/backend/service/x.go`, imports: getGoReferences(source).imports },
  ]).map((one) => one.symbol.split(',')[0])
}

test('a service source imports only the allow list: machine access, state and other packages are refused', () => {
  const own = 'github.com/jiva-studio/numen/plugins/a/backend'
  assert.deepEqual(
    serviceImports('a', [
      'os',
      'sync',
      'log',
      'io',
      'net',
      'os/exec',
      'github.com/google/uuid',
      `${own}/internal/vaulttest`,
      `${own}/internal`,
      `${own}/cards`,
      'github.com/jiva-studio/numen/plugins/b/backend/api',
      'github.com/jiva-studio/numen/plugins/b/backend/wire/x',
      'github.com/jiva-studio/numen/plugins/b/backend/internal/adapter/files',
      'github.com/jiva-studio/numen/libs/core/kernel/container',
    ]),
    [
      'service imports os',
      'service imports sync',
      'service imports log',
      'service imports io',
      'service imports net',
      'service imports os/exec',
      'service imports github.com/google/uuid',
      `service imports ${own}/internal/vaulttest`,
      `service imports ${own}/internal`,
      `service imports ${own}/cards`,
      'service imports github.com/jiva-studio/numen/plugins/b/backend/api',
      'service imports github.com/jiva-studio/numen/plugins/b/backend/wire/x',
      'service imports github.com/jiva-studio/numen/plugins/b/backend/internal/adapter/files',
      'service imports github.com/jiva-studio/numen/libs/core/kernel/container',
    ],
  )
})

test('a service source with listed standard packages, SDK packages and its own api, domain, usecase, ports, wire, assembly and adapters is accepted', () => {
  const own = 'github.com/jiva-studio/numen/plugins/a/backend'
  assert.deepEqual(
    serviceImports('a', [
      'context',
      'errors',
      'fmt',
      'net/http',
      'time',
      'encoding/json',
      'github.com/jiva-studio/numen/libs/plugin/sdk-go/server',
      'github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain',
      `${own}/api`,
      `${own}/domain`,
      `${own}/usecase/links`,
      `${own}/ports`,
      `${own}/wire/cardwire`,
      `${own}/assembly`,
      `${own}/internal/adapter/hostclient`,
    ]),
    [],
  )
})

test('a service source may import a shared library but not a library named like one', () => {
  assert.deepEqual(
    serviceImports('a', [
      'github.com/jiva-studio/numen/libs/shared/onnx',
      'github.com/jiva-studio/numen/libs/shared/tokenizer',
      'github.com/jiva-studio/numen/libs/sharedx',
    ]),
    ['service imports github.com/jiva-studio/numen/libs/sharedx'],
  )
})

test('a backend file over the file limit and a package over the package limit are reported, tests are not counted by the caller', () => {
  const lines = (file, count) => ({ file, lines: count })
  assert.deepEqual(
    findOversizedBackendPackages([lines('plugins/a/backend/x/a.go', MAX_FILE_LINES)]),
    [],
  )
  const long = findOversizedBackendPackages([lines('plugins/a/backend/x/a.go', MAX_FILE_LINES + 1)])
  assert.deepEqual(
    long.map((one) => [one.file, one.symbol.split(',')[0]]),
    [['plugins/a/backend/x/a.go', `file holds ${MAX_FILE_LINES + 1} lines`]],
  )
  const many = Array.from({ length: 7 }, (_, at) => lines(`plugins/a/backend/y/f${at}.go`, 450))
  assert.deepEqual(
    findOversizedBackendPackages(many).map((one) => [one.file, one.symbol.split(',')[0]]),
    [['plugins/a/backend/y', 'package holds 3150 non-test lines']],
  )
  assert.deepEqual(
    findOversizedBackendPackages([...many.slice(0, 6), lines('plugins/a/backend/z/f.go', 450)]),
    [],
  )
})

const layerImports = (file, imports) => {
  const source = `package x\n\nimport (\n${imports.map((one) => `\t"${one}"\n`).join('')})\n`
  return findPluginBackendLayerInversions([{ file, imports: getGoReferences(source).imports }]).map(
    (one) => one.file,
  )
}

test('an inner package importing wire, and wire importing service, engine or an adapter, are refused', () => {
  const own = 'github.com/jiva-studio/numen/plugins/a/backend'
  assert.deepEqual(
    layerImports('plugins/a/backend/usecase/x/x.go', [
      `${own}/wire/cardwire`,
      `${own}/assembly`,
      `${own}/service`,
      `${own}/engine`,
    ]),
    [
      'plugins/a/backend/usecase/x/x.go',
      'plugins/a/backend/usecase/x/x.go',
      'plugins/a/backend/usecase/x/x.go',
    ],
  )
  assert.deepEqual(
    layerImports('plugins/a/backend/wire/cardwire/x.go', [
      `${own}/service`,
      `${own}/engine`,
      `${own}/internal/adapter/files`,
    ]),
    [
      'plugins/a/backend/wire/cardwire/x.go',
      'plugins/a/backend/wire/cardwire/x.go',
      'plugins/a/backend/wire/cardwire/x.go',
    ],
  )
})

test('wire imports the api, domain, use cases, ports and its sibling wire packages; the service imports wire', () => {
  const own = 'github.com/jiva-studio/numen/plugins/a/backend'
  assert.deepEqual(
    layerImports('plugins/a/backend/wire/cardwire/x.go', [
      `${own}/api`,
      `${own}/domain/format`,
      `${own}/usecase/cards`,
      `${own}/ports`,
      `${own}/wire/filewire`,
      `${own}/internal/enumtest`,
    ]),
    [],
  )
  assert.deepEqual(
    layerImports('plugins/a/backend/service/x.go', [
      `${own}/wire/cardwire`,
      `${own}/assembly`,
      `${own}/internal/adapter/files`,
    ]),
    [],
  )
})

const VENDOR_LISTING = new Map([
  [
    'golang.org/x/text/unicode/norm',
    ['encoding/binary', 'fmt', 'golang.org/x/text/transform', 'io', 'sync'],
  ],
  ['golang.org/x/text/transform', ['bytes', 'errors', 'io', 'unicode/utf8']],
  ['golang.org/x/text/cases', ['golang.org/x/text/transform', 'strings', 'unicode']],
  [
    'golang.org/x/net/html',
    ['bufio', 'bytes', 'fmt', 'golang.org/x/net/html/atom', 'io', 'strings'],
  ],
  ['golang.org/x/net/html/atom', []],
  ['github.com/open-spaced-repetition/go-fsrs/v3', ['fmt', 'math', 'strconv', 'time']],
  ['github.com/go-shiori/go-readability', ['net/http', 'golang.org/x/net/html']],
  ['modernc.org/sqlite', ['database/sql', 'unsafe']],
  ['example.com/wraps', ['example.com/touchesfiles']],
  ['example.com/touchesfiles', ['os']],
  ['example.com/missing', ['example.com/not-listed']],
  ['github.com/jiva-studio/numen/libs/shared/netaddr/checkedint', ['math']],
])
const PURE = findPurePackages(VENDOR_LISTING)

test('a third-party package is pure when every import of it, and of what it imports, computes on its arguments', () => {
  assert.deepEqual([...PURE].sort(), [
    'github.com/jiva-studio/numen/libs/shared/netaddr/checkedint',
    'github.com/open-spaced-repetition/go-fsrs/v3',
    'golang.org/x/net/html',
    'golang.org/x/net/html/atom',
    'golang.org/x/text/cases',
    'golang.org/x/text/transform',
    'golang.org/x/text/unicode/norm',
  ])
})

const refusedImports = (file, imports) => {
  const source = `package x\n\nimport (\n${imports.map((one) => `\t"${one}"\n`).join('')})\n`
  return findPluginBackendLayerInversions(
    [{ file, imports: getGoReferences(source).imports }],
    PURE,
  ).map((one) => one.symbol.split(' in plugins/')[0])
}

test('a use case importing another use case, the api, os, the SDK server or an adapter is refused', () => {
  const own = 'github.com/jiva-studio/numen/plugins/a/backend'
  const sdk = 'github.com/jiva-studio/numen/libs/plugin/sdk-go'
  assert.deepEqual(
    refusedImports('plugins/a/backend/usecase/cards/x.go', [
      `${own}/usecase/note`,
      `${own}/usecase/cards/deckedit`,
      `${own}/api`,
      'os',
      `${sdk}/server`,
      `${own}/internal/adapter/clock`,
    ]),
    [
      `use case usecase/cards imports ${own}/usecase/note`,
      `use case usecase/cards imports ${own}/usecase/cards/deckedit`,
      `use case usecase/cards imports ${own}/api`,
      'use case usecase/cards imports os',
      `use case usecase/cards imports ${sdk}/server`,
      `use case usecase/cards imports ${own}/internal/adapter/clock`,
    ],
  )
})

test('a use case imports its ports and domain, the listed standard and SDK packages and the pure third-party modules', () => {
  const own = 'github.com/jiva-studio/numen/plugins/a/backend'
  const sdk = 'github.com/jiva-studio/numen/libs/plugin/sdk-go'
  assert.deepEqual(
    refusedImports('plugins/a/backend/usecase/cards/deckedit/x.go', [
      'context',
      'strings',
      `${own}/ports`,
      `${own}/domain/format`,
      `${own}/epub/cfi`,
      `${sdk}/host/domain`,
      `${sdk}/contracts/llm`,
      'golang.org/x/text/unicode/norm',
    ]),
    [],
  )
  assert.deepEqual(
    refusedImports('plugins/a/backend/usecase/cards/x.go', [
      'os/exec',
      'path/filepath',
      `${sdk}/hostcall`,
      'github.com/jiva-studio/numen/plugins/b/backend/domain/format',
    ]),
    [
      'use case usecase/cards imports os/exec',
      'use case usecase/cards imports path/filepath',
      `use case usecase/cards imports ${sdk}/hostcall`,
      'use case usecase/cards imports github.com/jiva-studio/numen/plugins/b/backend/domain/format',
    ],
  )
})

test('a use case can import identity and a pure shared library, and cannot import the Sync protocol', () => {
  const own = 'github.com/jiva-studio/numen/plugins/a/backend'
  const shared = 'github.com/jiva-studio/numen/libs/shared'
  assert.deepEqual(
    refusedImports('plugins/a/backend/usecase/cards/x.go', [
      `${shared}/identity`,
      `${shared}/netaddr/checkedint`,
      `${shared}/syncprotocol`,
      `${shared}/syncprotocol/blobcipher`,
      `${shared}/syncprotocol/gen/numen/sync/v1`,
      `${shared}/syncprotocol/client`,
      `${shared}/syncprotocol/gen/numen/sync/v1/syncv1connect`,
      `${shared}/onnx`,
      `${own}/ports`,
    ]),
    [
      `use case usecase/cards imports ${shared}/syncprotocol`,
      `use case usecase/cards imports ${shared}/syncprotocol/blobcipher`,
      `use case usecase/cards imports ${shared}/syncprotocol/gen/numen/sync/v1`,
      `use case usecase/cards imports ${shared}/syncprotocol/client`,
      `use case usecase/cards imports ${shared}/syncprotocol/gen/numen/sync/v1/syncv1connect`,
      `use case usecase/cards imports ${shared}/onnx`,
    ],
  )
})

test('plugin domain packages refuse protocol clients and adapters accept them', () => {
  const shared = 'github.com/jiva-studio/numen/libs/shared'
  const clients = [
    `${shared}/syncprotocol/client`,
    `${shared}/syncprotocol/gen/numen/sync/v1/syncv1connect`,
    `${shared}/accountprotocol/client`,
    `${shared}/accountprotocol/gen/numen/account/v1/accountv1connect`,
  ]
  assert.deepEqual(
    refusedImports('plugins/a/backend/domain/catalog/x.go', [
      `${shared}/identity`,
      `${shared}/syncprotocol/gen/numen/sync/v1`,
      ...clients,
    ]),
    clients.map((client) => `domain package domain/catalog imports ${client}`),
  )
  assert.deepEqual(
    refusedImports('plugins/a/backend/catalog/x.go', clients),
    clients.map((client) => `domain package catalog imports ${client}`),
  )
  assert.deepEqual(refusedImports('plugins/a/backend/internal/adapter/cloud/x.go', clients), [])
})

test('a use case importing crypto/rand or runtime is refused: the entropy and the cores come through its inputs', () => {
  assert.deepEqual(
    refusedImports('plugins/a/backend/usecase/cards/x.go', ['crypto/rand', 'runtime']),
    ['use case usecase/cards imports crypto/rand', 'use case usecase/cards imports runtime'],
  )
})

test('an adapter importing the api, wire, service, engine or another technology is refused', () => {
  const own = 'github.com/jiva-studio/numen/plugins/a/backend'
  assert.deepEqual(
    refusedImports('plugins/a/backend/internal/adapter/rpc/x.go', [
      `${own}/api`,
      `${own}/wire/cardwire`,
      `${own}/assembly`,
      `${own}/service`,
      `${own}/engine`,
      `${own}/internal/adapter/clock`,
      `${own}/internal/vaulttest`,
    ]),
    [
      `adapter internal/adapter/rpc imports ${own}/api`,
      `adapter internal/adapter/rpc imports ${own}/wire/cardwire`,
      `adapter internal/adapter/rpc imports ${own}/service`,
      `adapter internal/adapter/rpc imports ${own}/engine`,
      `adapter internal/adapter/rpc imports ${own}/internal/adapter/clock`,
      `adapter internal/adapter/rpc imports ${own}/internal/vaulttest`,
    ],
  )
})

test('an adapter imports the machine, the SDK, its ports, domain and use case, and its own technology folder', () => {
  const own = 'github.com/jiva-studio/numen/plugins/a/backend'
  assert.deepEqual(
    refusedImports('plugins/a/backend/internal/adapter/engine/segmenter/x.go', [
      'os',
      'os/exec',
      'github.com/jiva-studio/numen/libs/plugin/sdk-go/server',
      `${own}/ports`,
      `${own}/domain/settings`,
      `${own}/pdf`,
      `${own}/usecase/transcribe`,
      `${own}/internal/adapter/engine`,
      `${own}/internal/adapter/engine/onnx`,
    ]),
    [],
  )
})

test('the plugin protocol version is read from the constant of the protocol library', () => {
  assert.equal(
    readPluginProtocolVersion('package protocol\n\nconst PluginProtocolVersion = 3\n'),
    3,
  )
  assert.throws(() => readPluginProtocolVersion('package protocol\n'), /not declared/)
})

test('a manifest that names another protocol version, or none, is reported', () => {
  const manifests = [
    { name: 'a', manifest: { protocol: 1 } },
    { name: 'b', manifest: { protocol: 2 } },
    { name: 'c', manifest: { protocol: 0 } },
  ]

  assert.deepEqual(findProtocolMismatches(manifests, 1), [
    'b: protocol 2, want 1',
    'c: protocol 0, want 1',
  ])
})

test('a use case refuses a format, template or reflection package and a third-party package that is not pure', () => {
  assert.deepEqual(
    refusedImports('plugins/a/backend/usecase/cards/x.go', [
      'encoding/json',
      'html/template',
      'reflect',
      'image/jpeg',
      'github.com/go-shiori/go-readability',
      'golang.org/x/text/cases',
      'golang.org/x/net/html',
      'github.com/open-spaced-repetition/go-fsrs/v3',
    ]),
    [
      'use case usecase/cards imports encoding/json',
      'use case usecase/cards imports html/template',
      'use case usecase/cards imports reflect',
      'use case usecase/cards imports image/jpeg',
      'use case usecase/cards imports github.com/go-shiori/go-readability',
    ],
  )
})

test('a domain package refuses a third-party package that is not pure and accepts one that is', () => {
  assert.deepEqual(
    refusedImports('plugins/a/backend/domain/deck/x.go', [
      'golang.org/x/text/unicode/norm',
      'github.com/open-spaced-repetition/go-fsrs/v3',
      'github.com/go-shiori/go-readability',
      'modernc.org/sqlite',
      'example.com/wraps',
    ]),
    [
      'domain package domain/deck imports github.com/go-shiori/go-readability',
      'domain package domain/deck imports modernc.org/sqlite',
      'domain package domain/deck imports example.com/wraps',
    ],
  )
})

test('a top-level package that imports a vendor module is an engine and no domain package', () => {
  const own = 'github.com/jiva-studio/numen/plugins/a/backend'
  const parse = (imports) =>
    getGoReferences(`package x\n\nimport (\n${imports.map((one) => `\t"${one}"\n`).join('')})\n`)
      .imports
  const found = findPluginBackendLayerInversions(
    [
      {
        file: 'plugins/a/backend/readability/x.go',
        imports: parse(['github.com/go-shiori/go-readability']),
      },
      { file: 'plugins/a/backend/epub/x.go', imports: parse(['golang.org/x/net/html']) },
      {
        file: 'plugins/a/backend/usecase/pages/x.go',
        imports: parse([`${own}/readability`, `${own}/epub`]),
      },
    ],
    PURE,
  )
  assert.deepEqual(
    found.map((one) => one.symbol.split(' in plugins/')[0]),
    [`use case usecase/pages imports ${own}/readability`],
  )
})

test('compareDirectories reports missing, extra, and drifted files and passes identical directories', () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'numen-compare-dirs-'))
  try {
    const expected = path.join(root, 'expected')
    const actual = path.join(root, 'actual')
    fs.mkdirSync(expected)
    fs.writeFileSync(path.join(expected, 'a.mjs'), 'export const a = 1\n')
    fs.writeFileSync(path.join(expected, 'b.mjs'), 'export const b = 2\n')

    assert.equal(compareDirectories(expected, actual, 'expected', 'actual').length, 1)

    fs.mkdirSync(actual)
    fs.writeFileSync(path.join(actual, 'a.mjs'), 'export const a = 1\n')
    fs.writeFileSync(path.join(actual, 'b.mjs'), 'export const b = 2\n')
    assert.deepEqual(compareDirectories(expected, actual, 'expected', 'actual'), [])

    fs.writeFileSync(path.join(actual, 'a.mjs'), 'export const a = 9\n')
    fs.unlinkSync(path.join(actual, 'b.mjs'))
    fs.writeFileSync(path.join(actual, 'c.mjs'), 'export const c = 3\n')
    const findings = compareDirectories(expected, actual, 'expected', 'actual')
    assert.deepEqual(
      findings.map((one) => `${one.file}: ${one.symbol}`),
      [
        'actual/a.mjs: drifted from expected/a.mjs',
        'actual/b.mjs: missing file (must match expected/b.mjs)',
        'actual/c.mjs: extra file not in expected',
      ],
    )
  } finally {
    fs.rmSync(root, { recursive: true, force: true })
  }
})
