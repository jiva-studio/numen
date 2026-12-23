/**
 * What the built site tells search engines and link previews, read from `dist/` after `npm run build`.
 */
import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join, relative, sep } from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import sharp from 'sharp'

const SITE = 'https://numen.md'
const DIST = fileURLToPath(new URL('../dist/', import.meta.url))
const IN_APP_ROOT = '/in-app/'
const IN_APP = [
  '/in-app/compute/privacy/',
  '/in-app/compute/terms/',
  '/in-app/privacy/',
  '/in-app/sync/privacy/',
  '/in-app/sync/refunds/',
  '/in-app/sync/terms/',
]
const UNLISTED = ['/pro/checkout/', '/pro/key/', ...IN_APP]

function listFiles(dir) {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) =>
    entry.isDirectory() ? listFiles(join(dir, entry.name)) : [join(dir, entry.name)],
  )
}

function readText(path) {
  return readFileSync(join(DIST, path), 'utf8')
}

function getAttribute(tag, name) {
  return tag.match(new RegExp(`\\s${name}="([^"]*)"`))?.[1]
}

function getMeta(html, key) {
  const tag = html.match(new RegExp(`<meta (?:name|property)="${key}"[^>]*>`))?.[0]
  return tag && getAttribute(tag, 'content')
}

function getCanonical(html) {
  const tag = html.match(/<link rel="canonical"[^>]*>/)?.[0]
  return tag && getAttribute(tag, 'href')
}

function getStructuredData(html) {
  return [...html.matchAll(/<script type="application\/ld\+json">([\s\S]*?)<\/script>/g)].map((match) =>
    JSON.parse(match[1]),
  )
}

function getSitemapUrls() {
  const index = readText('sitemap-index.xml')
  const sitemaps = [...index.matchAll(/<loc>([^<]+)<\/loc>/g)].map((match) => new URL(match[1]).pathname)
  return sitemaps.flatMap((path) => [...readText(path).matchAll(/<loc>([^<]+)<\/loc>/g)].map((match) => match[1]))
}

function getArticle(html) {
  const article = html.match(/<article[^>]*>([\s\S]*?)<\/article>/)?.[1]
  assert.ok(article, 'the page has an article')
  return article.replace(/\s+/g, ' ').trim()
}

const pages = listFiles(DIST)
  .filter((file) => file.endsWith(`${sep}index.html`))
  .map((file) => {
    const dir = relative(DIST, file).slice(0, -'index.html'.length).split(sep).join('/')
    return { path: `/${dir}`, html: readFileSync(file, 'utf8') }
  })

function getPage(path) {
  const page = pages.find((one) => one.path === path)
  assert.ok(page, `${path} is built`)
  return page
}

test('the sitemap lists every built page but the checkout, the lost key page and the pages the phone opens', () => {
  const listed = getSitemapUrls()
  const expected = pages
    .map((page) => page.path)
    .filter((path) => !UNLISTED.includes(path))
    .map((path) => `${SITE}${path}`)
  assert.deepEqual([...listed].sort(), expected.sort())
  for (const path of ['/', '/flashcards/', '/pro/', '/status/', '/privacy/', '/blog/', '/plugins/', '/vs/obsidian/']) {
    assert.ok(listed.includes(`${SITE}${path}`), `${path} is in the sitemap`)
  }
  assert.ok(listed.some((url) => /\/blog\/[^/]+\/$/.test(url)), 'a blog post is in the sitemap')
  assert.ok(listed.some((url) => /\/plugins\/[^/]+\/$/.test(url)), 'a plugin page is in the sitemap')
})

test('the checkout, the lost key page and the pages the phone opens are not indexed, and every other page is', () => {
  for (const page of pages) {
    assert.equal(getMeta(page.html, 'robots'), UNLISTED.includes(page.path) ? 'noindex' : undefined, page.path)
  }
})

test('robots.txt names the sitemap index, which is built', () => {
  const robots = readText('robots.txt')
  assert.match(robots, /^User-agent: \*$/m)
  assert.match(robots, /^Sitemap: https:\/\/numen\.md\/sitemap-index\.xml$/m)
  assert.ok(existsSync(join(DIST, 'sitemap-index.xml')))
})

test('the canonical URL and og:url of a page are its own address, ending in a slash', () => {
  for (const page of pages) {
    assert.equal(getCanonical(page.html), `${SITE}${page.path}`, page.path)
    assert.equal(getMeta(page.html, 'og:url'), `${SITE}${page.path}`, page.path)
  }
})

test('every link to a page of the site is the address of a built page, ending in a slash', () => {
  const built = new Set(pages.map((page) => page.path))
  for (const page of pages) {
    for (const match of page.html.matchAll(/<a\s[^>]*?href="(\/(?!\/)[^"]*)"/g)) {
      const path = match[1].split(/[?#]/)[0]
      if (path.slice(path.lastIndexOf('/')).includes('.')) {
        assert.ok(existsSync(join(DIST, path)), `${page.path} links to the file ${path}`)
        continue
      }
      assert.ok(built.has(path), `${page.path} links to ${match[1]}, which is not the address of a built page`)
    }
  }
})

test('the site builds the legal documents the phone opens without the header and the footer', () => {
  assert.deepEqual(pages.map((page) => page.path).filter((path) => path.startsWith(IN_APP_ROOT)).sort(), IN_APP)
  for (const path of IN_APP) {
    const { html } = getPage(path)
    assert.doesNotMatch(html, /<(?:header|footer|nav)[\s>]/, path)
    const original = getPage(path.replace(IN_APP_ROOT, '/')).html
    assert.equal(getArticle(html).replaceAll('href="/in-app/', 'href="/'), getArticle(original), path)
  }
})

test('the legal pages the phone opens link to no page of the site but each other', () => {
  for (const path of IN_APP) {
    const { html } = getPage(path)
    assert.doesNotMatch(html, /\/pro\//, path)
    for (const match of html.matchAll(/<a\s[^>]*?href="([^"]*)"/g)) {
      const url = new URL(match[1], `${SITE}${path}`)
      if (!/(^|\.)numen\.md$/.test(url.hostname)) continue
      assert.ok(url.origin === SITE && IN_APP.includes(url.pathname), `${path} links to ${match[1]}`)
    }
  }
})

test('every page carries the 1200 by 630 social image, which is built', async () => {
  const image = getMeta(getPage('/').html, 'og:image')
  assert.ok(image?.startsWith(`${SITE}/`), 'the social image is an absolute address on the site')
  const { width, height, format } = await sharp(join(DIST, new URL(image).pathname)).metadata()
  assert.deepEqual({ width, height, format }, { width: 1200, height: 630, format: 'jpeg' })
  for (const page of pages) {
    assert.equal(getMeta(page.html, 'og:image'), image, page.path)
    assert.equal(getMeta(page.html, 'twitter:image'), image, page.path)
    assert.equal(getMeta(page.html, 'og:image:width'), '1200', page.path)
    assert.equal(getMeta(page.html, 'og:image:height'), '630', page.path)
    assert.ok(getMeta(page.html, 'og:image:alt'), page.path)
  }
})

test('every page names the studio as an Organization in JSON-LD', () => {
  for (const page of pages) {
    const organization = getStructuredData(page.html).find((node) => node['@type'] === 'Organization')
    assert.equal(organization?.name, 'Jiva Studio', page.path)
    assert.equal(organization.url, 'https://jiva.studio')
    assert.ok(existsSync(join(DIST, new URL(organization.logo).pathname)), `${page.path} links a built logo`)
  }
})

test('the Numen and Numen Cards pages describe a free app and its systems in JSON-LD', () => {
  for (const [path, name, systems] of [
    ['/', 'Numen', 'macOS, Windows, Linux, Android'],
    ['/flashcards/', 'Numen Cards', 'macOS, Windows, Linux'],
  ]) {
    const application = getStructuredData(getPage(path).html).find((node) => node['@type'] === 'SoftwareApplication')
    assert.equal(application?.name, name)
    assert.equal(application.url, `${SITE}${path}`)
    assert.equal(application.operatingSystem, systems)
    assert.ok(application.applicationCategory)
    assert.deepEqual(application.offers, { '@type': 'Offer', price: '0', priceCurrency: 'USD' })
    assert.equal(application.aggregateRating, undefined)
  }
})

test('the IndexNow key is served at the root of the site', () => {
  assert.match(readText('indexnow.txt'), /^[0-9a-f]{32}$/)
})

test('the status page shows the cards of Site, Sync, Account and Compute under their headings, in this order', () => {
  const html = getPage('/status/').html
  const groups = [...html.matchAll(/<section class="st-group"[^>]*>([\s\S]*?)<\/section>/g)].map((match) => [
    match[1].match(/<h2[^>]*>([^<]*)<\/h2>/)?.[1],
    [...match[1].matchAll(/data-card="([^"]*)"/g)].map((card) => card[1]),
  ])
  assert.deepEqual(groups, [
    ['Site', ['Website', 'Docs', 'Forum']],
    ['Sync', ['Sync', 'Files']],
    ['Account', ['Account']],
    ['Compute', ['Compute', 'Agent', 'Search', 'Transcription']],
  ])
})
