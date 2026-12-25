/**
 * The compiled PDFium of a run. The application compiles PDFium once for an installation and keeps it in the cache
 * folder of the plugin. Every scenario starts a new installation, so the run compiles PDFium before the scenarios and
 * each server starts with a copy.
 */
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { request } from 'playwright/test'
import * as platform from './platform.js'
import { freeFromRemoval, holdForRemoval } from './reaper.js'

const READER = 'md.numen.readers.pdf'
/** The plugins that hold PDFium: they embed the same build and read each other's compilation. */
const PLUGINS = [READER, 'md.numen.engines.ocr'] as const
/** Names the folder of the compilation to the workers, which inherit the environment of the run. */
const FOLDER_VARIABLE = 'NUMEN_ACCEPTANCE_PDFIUM_DIR'

const getCompilationFolder = (state: string, pluginId: string): string =>
  path.join(platform.getPluginCacheFolder(state, pluginId), 'wazero')

/** Copies the compilation of the run into the state folder of a server that has not started; a run without one leaves it as it is. */
export const placeCompilation = (state: string): void => {
  const compiled = process.env[FOLDER_VARIABLE]
  if (compiled === undefined) return
  for (const plugin of PLUGINS) fs.cpSync(compiled, getCompilationFolder(state, plugin), { recursive: true })
}

/** Opens the PDF on the server, which compiles PDFium, and answers when the pages are read. */
export const openPdf = async (baseURL: string, filePath: string): Promise<void> => {
  const context = await request.newContext({ baseURL, ignoreHTTPSErrors: true, timeout: 0 })
  try {
    const answer = await context.post(`/${READER}/GetDocument`, { data: { path: filePath } })
    if (!answer.ok()) throw new Error(`opening "${filePath}" answered ${answer.status()}: ${await answer.text()}`)
  } finally {
    await context.dispose()
  }
}

/** Keeps the compilation of the server with the state folder for the servers that start after it; the result removes it. */
export const keepCompilation = (state: string): (() => void) => {
  const compiled = getCompilationFolder(state, READER)
  if (!fs.existsSync(compiled)) throw new Error(`the server kept no compiled PDFium in ${compiled}`)
  const kept = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), 'numen-pdfium-')))
  holdForRemoval('dir', kept)
  fs.cpSync(compiled, kept, { recursive: true })
  process.env[FOLDER_VARIABLE] = kept
  return () => {
    Reflect.deleteProperty(process.env, FOLDER_VARIABLE)
    fs.rmSync(kept, { recursive: true, force: true })
    freeFromRemoval('dir', kept)
  }
}
