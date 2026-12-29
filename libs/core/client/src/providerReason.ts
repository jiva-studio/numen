import type { ConnectError } from '@connectrpc/connect'
import { StructSchema } from '@bufbuild/protobuf/wkt'

/** Why the plugin behind a call refused it: a key of the locale files of the plugin and the values of its parameters. */
export interface ProviderReason {
  readonly text: string
  readonly params: Readonly<Record<string, string>>
}

/** The reason in the message and the details of a failed call. */
export const readProviderReason = (failure: ConnectError): ProviderReason => ({
  text: failure.rawMessage,
  params: Object.fromEntries(
    Object.entries(failure.findDetails(StructSchema)[0]?.fields ?? {}).flatMap(
      ([name, { kind }]) => (kind.case === 'stringValue' ? [[name, kind.value]] : []),
    ),
  ),
})
