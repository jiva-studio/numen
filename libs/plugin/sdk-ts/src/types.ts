// Disposable is a handle released on teardown.
export interface Disposable {
  dispose(): void
}

// TextRange is a run of text, by where it begins and where it ends.
export interface TextRange {
  readonly start: number
  readonly end: number
}

// AppInfo describes the application build a plugin runs in.
export interface AppInfo {
  readonly name: string
  readonly version: string
  readonly build: number
  readonly platform: 'darwin' | 'windows' | 'linux'
}
