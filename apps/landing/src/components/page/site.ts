/** Where the site points to. */
export const DOCS = 'https://docs.numen.md'
export const FORUM = 'https://forum.numen.md'
export const GITHUB = 'https://github.com/jiva-studio/numen/'
export const STUDIO = 'https://jiva.studio'
export const DOWNLOAD = '/#get'

/** The studio's own profiles on other sites. */
export const STUDIO_PROFILES: readonly string[] = ['https://github.com/jiva-studio', 'https://x.com/jiva_studio']

/** Numen's own pages on other sites. */
export const NUMEN_PROFILES: readonly string[] = [
  GITHUB,
  'https://snapcraft.io/numen-md',
  'https://alternativeto.net/software/numen/',
]

/** The two shelves of the downloads: the newest release and the newest nightly build. */
export type Shelf = 'latest' | 'nightly'

/** The release feed of each shelf. */
export const FEEDS: Readonly<Record<Shelf, string>> = {
  latest: 'https://dl.numen.md/releases/latest/latest.json',
  nightly: 'https://dl.numen.md/releases/nightly/latest.json',
}

/** Where the newest stable release serves its files under names without a version. */
export const LATEST_DOWNLOADS = 'https://dl.numen.md/releases/latest'

function getStatusFeedUrl(configured: string | undefined): string {
  return configured?.trim() || 'https://numen-status.b-cdn.net/'
}

/** The feed the status page reads. */
export const STATUS_FEED = getStatusFeedUrl(import.meta.env.PUBLIC_NUMEN_STATUS_FEED)

function getPromoVideoUrl(
  override: string | undefined,
  downloadsBase: string | undefined,
  filename: string,
): string {
  if (override?.trim()) return override.trim()
  const base = downloadsBase?.replace(/\/+$/, '').replace(/\/(latest|nightly)$/, '')
  return `${base || 'https://dl.numen.md'}/promo/${filename}`
}

/** The page of the Android app on Google Play. */
export const GOOGLE_PLAY = 'https://play.google.com/store/apps/details?id=md.numen.notes'

/** The demo video of Numen on the home page. */
export const PROMO_VIDEO = getPromoVideoUrl(
  import.meta.env.PUBLIC_NUMEN_PROMO_VIDEO,
  import.meta.env.PUBLIC_NUMEN_DOWNLOADS_BASE,
  'numen-promo-5.mp4',
)

/** The demo video of Numen Pro. */
export const PRO_PROMO_VIDEO = getPromoVideoUrl(
  import.meta.env.PUBLIC_NUMEN_PRO_PROMO_VIDEO,
  import.meta.env.PUBLIC_NUMEN_DOWNLOADS_BASE,
  'numen-pro-promo.mp4',
)

/** One download: its file, and the file of the ARM64 build where the system offers one. */
interface Take {
  name: string
  note: string
  file: string
  arm64?: string
}

/** The downloads of each operating system, as files of the newest stable release. */
export const BUILDS: readonly { id: string; name: string; takes: readonly Take[] }[] = [
  {
    id: 'macos',
    name: 'macOS',
    takes: [{ name: 'Universal', note: 'Apple Silicon & Intel (.dmg)', file: 'numen-macos.dmg' }],
  },
  {
    id: 'windows',
    name: 'Windows',
    takes: [
      { name: 'Installer', note: 'x64 (.exe)', file: 'numen-windows-setup.exe' },
      { name: 'Portable', note: 'x64 (.zip)', file: 'numen-windows-amd64.zip' },
    ],
  },
  {
    id: 'linux',
    name: 'Linux',
    takes: [
      {
        name: 'Debian / Ubuntu',
        note: '.deb',
        file: 'numen-linux-amd64.deb',
        arm64: 'numen-linux-arm64.deb',
      },
      {
        name: 'Fedora / RHEL',
        note: '.rpm',
        file: 'numen-linux-amd64.rpm',
        arm64: 'numen-linux-arm64.rpm',
      },
      {
        name: 'Flatpak',
        note: 'any distro',
        file: 'numen-linux-amd64.flatpak',
        arm64: 'numen-linux-arm64.flatpak',
      },
      {
        name: 'Snap',
        note: 'Ubuntu',
        file: 'numen-linux-amd64.snap',
        arm64: 'numen-linux-arm64.snap',
      },
      { name: 'Archive', note: '.tar.gz', file: 'numen-linux-amd64.tar.gz' },
    ],
  },
]

/** The path of the GitHub mark, in a 16 by 16 box. */
export const GITHUB_ICON =
  'M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27s1.36.09 2 .27c1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.01 8.01 0 0 0 16 8c0-4.42-3.58-8-8-8Z'
