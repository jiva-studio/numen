import { create } from '@bufbuild/protobuf'
import { ManifestSchema } from '@numen/protocol'
import type { Manifest } from '../manifest'

/** What a manifest declares that its plugin registers, each as the ids the plugin registers. */
interface Declarations {
  readers?: readonly string[]
  tabKinds?: readonly (string | { readonly kind: string; readonly title: string })[]
  commands?: readonly string[]
  handlers?: readonly string[]
  dropTypes?: readonly string[]
  editorExtensions?: readonly string[]
  settingsViews?: readonly string[]
  capabilities?: readonly string[]
}

function createContributes(fields: Declarations & { viewCapabilities?: readonly string[] }) {
  const { readers = [], tabKinds = [], commands = [], handlers = [], dropTypes = [] } = fields
  const { editorExtensions = [] } = fields
  return {
    ...(fields.viewCapabilities ? { viewCapabilities: [...fields.viewCapabilities] } : {}),
    readers: readers.map((id) => ({ id })),
    tabKinds: tabKinds.map((one) => (typeof one === 'string' ? { kind: one } : { ...one })),
    commands: commands.map((id) => ({ id })),
    handlers: handlers.map((command) => ({ command })),
    ...(editorExtensions.length > 0
      ? {
          editor: {
            extensions: editorExtensions.map((id) => ({ id, title: id, description: id })),
          },
        }
      : {}),
    ...(dropTypes.length > 0 ? { dropHandlers: [{ types: [...dropTypes] }] } : {}),
  }
}

/** A manifest for a test: the fields given, and the schema's default for the rest. */
export function createMockManifest(
  id: string,
  fields: Declarations & {
    name?: string
    version?: string
    permissions?: readonly string[]
    legal?: readonly { id: string; title: string; url: string }[]
    frontend?: boolean
    viewCapabilities?: readonly string[]
  } = {},
): Manifest {
  const { name = id, version = '1.0.0', permissions = [], capabilities = [] } = fields
  const { settingsViews = [], legal = [] } = fields
  return create(ManifestSchema, {
    id,
    name,
    version,
    permissions: [...permissions],
    capabilities: [...capabilities],
    settingsViews: settingsViews.map((view) => ({ id: view })),
    legal: legal.map((document) => ({ ...document })),
    ...(fields.frontend ? { frontend: {} } : {}),
    contributes: createContributes(fields),
  })
}
