import { describe, expect, it } from 'vitest'

interface Manifest {
  readonly version: string
}

const manifests = import.meta.glob('../manifest.json', {
  eager: true,
  import: 'default',
}) as Record<string, Manifest>
const packages = import.meta.glob('../package.json', { eager: true, import: 'default' }) as Record<
  string,
  { version: string }
>
const manifest = Object.values(manifests)[0] as Manifest
const packageJson = Object.values(packages)[0] as { version: string }

describe('the manifest of the Text Editor', () => {
  it('has the version of the package', () => {
    expect(packageJson.version).toBe(manifest.version)
  })
})
