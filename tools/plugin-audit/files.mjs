/**
 * The files of a plugin as the audit reads them. A file is text when it holds no NUL byte, or
 * starts with a UTF-16 byte order mark, whatever its name: code can be put in a file of any name.
 */
import { readFileSync } from 'node:fs'
import { join } from 'node:path'

const isUtf16 = (bytes) =>
  bytes.length >= 2 &&
  ((bytes[0] === 0xff && bytes[1] === 0xfe) || (bytes[0] === 0xfe && bytes[1] === 0xff))

const decodeUtf16 = (bytes) =>
  bytes[0] === 0xff
    ? bytes.subarray(2).toString('utf16le')
    : Buffer.from(bytes.subarray(2)).swap16().toString('utf16le')

/**
 * The text of the file `rel` of `dir`, or null when the file is binary.
 *
 * @param {string} dir
 * @param {string} rel
 * @returns {string | null}
 */
export const readTextFile = (dir, rel) => {
  const bytes = readFileSync(join(dir, rel))
  if (isUtf16(bytes)) return decodeUtf16(bytes.length % 2 === 0 ? bytes : bytes.subarray(0, -1))
  return bytes.includes(0) ? null : bytes.toString('utf8')
}
