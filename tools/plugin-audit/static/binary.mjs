/**
 * Checks the binary files of a plugin by their bytes, since a name says nothing about what a file
 * holds. Programs and archives are critical: a plugin ships them only to run or unpack code the
 * audit cannot read. A file of an unknown format, or an image with bytes after its end, is a
 * warning.
 */

const startsWith = (bytes, signature, at = 0) =>
  bytes.length >= at + signature.length &&
  signature.every((value, index) => bytes[at + index] === value)

const ascii = (text) => [...text].map((char) => char.charCodeAt(0))

const PROGRAMS = [
  { name: 'ELF program', signature: [0x7f, ...ascii('ELF')] },
  { name: 'Mach-O program', signature: [0xfe, 0xed, 0xfa, 0xce] },
  { name: 'Mach-O program', signature: [0xfe, 0xed, 0xfa, 0xcf] },
  { name: 'Mach-O program', signature: [0xce, 0xfa, 0xed, 0xfe] },
  { name: 'Mach-O program', signature: [0xcf, 0xfa, 0xed, 0xfe] },
  { name: 'Mach-O universal program', signature: [0xca, 0xfe, 0xba, 0xbe] },
  { name: 'Windows program', signature: ascii('MZ') },
  { name: 'WebAssembly module', signature: [0x00, ...ascii('asm')] },
  { name: 'zip archive', signature: ascii('PK') },
  { name: 'gzip archive', signature: [0x1f, 0x8b] },
  { name: 'xz archive', signature: [0xfd, ...ascii('7zXZ')] },
  { name: '7z archive', signature: [...ascii('7z'), 0xbc, 0xaf] },
  { name: 'bzip2 archive', signature: ascii('BZh') },
  { name: 'zstd archive', signature: [0x28, 0xb5, 0x2f, 0xfd] },
]

const readUint32LE = (bytes, at) =>
  bytes[at] + bytes[at + 1] * 0x100 + bytes[at + 2] * 0x10000 + bytes[at + 3] * 0x1000000

const readUint32BE = (bytes, at) =>
  bytes[at] * 0x1000000 + bytes[at + 1] * 0x10000 + bytes[at + 2] * 0x100 + bytes[at + 3]

/** A PNG chunk is a 4-byte length, a 4-byte type, the data and a 4-byte CRC. */
const getPngLength = (bytes) => {
  let at = 8
  while (at + 8 <= bytes.length) {
    const end = at + 12 + readUint32BE(bytes, at)
    if (end > bytes.length) {
      return null
    }
    if (startsWith(bytes, ascii('IEND'), at + 4)) {
      return end
    }
    at = end
  }
  return null
}

/** The bytes a known format declares it ends at, or null when the format does not say. */
const MEDIA = [
  {
    name: 'WebP image',
    extensions: ['webp'],
    matches: (bytes) => startsWith(bytes, ascii('RIFF')) && startsWith(bytes, ascii('WEBP'), 8),
    getLength: (bytes) => readUint32LE(bytes, 4) + 8 + (readUint32LE(bytes, 4) % 2),
  },
  {
    name: 'PNG image',
    extensions: ['png'],
    matches: (bytes) => startsWith(bytes, [0x89, ...ascii('PNG'), 0x0d, 0x0a, 0x1a, 0x0a]),
    getLength: getPngLength,
  },
  {
    name: 'JPEG image',
    extensions: ['jpg', 'jpeg'],
    matches: (bytes) => startsWith(bytes, [0xff, 0xd8, 0xff]),
    getLength: () => null,
  },
  {
    name: 'GIF image',
    extensions: ['gif'],
    matches: (bytes) => startsWith(bytes, ascii('GIF8')),
    getLength: () => null,
  },
  {
    name: 'icon',
    extensions: ['ico'],
    matches: (bytes) => startsWith(bytes, [0x00, 0x00, 0x01, 0x00]),
    getLength: () => null,
  },
  {
    name: 'font',
    extensions: ['woff', 'woff2', 'ttf', 'otf'],
    matches: (bytes) =>
      startsWith(bytes, ascii('wOFF')) ||
      startsWith(bytes, ascii('wOF2')) ||
      startsWith(bytes, [0x00, 0x01, 0x00, 0x00]) ||
      startsWith(bytes, ascii('OTTO')),
    getLength: () => null,
  },
]

const finding = (severity, rule, file, message) => ({
  severity,
  layer: 'static',
  rule,
  file,
  line: null,
  message,
})

/**
 * Scans the binary file `file` of the bytes `bytes`.
 *
 * @param {string} file - relative path
 * @param {Buffer} bytes
 * @returns {object[]}
 */
export function scanBinary(file, bytes) {
  const program = PROGRAMS.find((one) => startsWith(bytes, one.signature))
  if (program) {
    return [finding('critical', 'binary-program', file, `${file} is a ${program.name}.`)]
  }
  const media = MEDIA.find((one) => one.matches(bytes))
  if (!media) {
    return [
      finding('warning', 'binary-unknown', file, `${file} is a binary file of unknown format.`),
    ]
  }
  const extension = file.split('.').pop()?.toLowerCase() ?? ''
  const findings = []
  if (!media.extensions.includes(extension)) {
    findings.push(
      finding(
        'warning',
        'binary-extension',
        file,
        `${file} is a ${media.name} under another name.`,
      ),
    )
  }
  const length = media.getLength(bytes)
  if (length !== null && bytes.length > length) {
    findings.push(
      finding(
        'warning',
        'binary-trailing-data',
        file,
        `${file} holds ${bytes.length - length} bytes after the end of the ${media.name}.`,
      ),
    )
  }
  return findings
}
