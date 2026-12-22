import { STUDIO, STUDIO_PROFILES } from './site'

/** A schema.org node, written into a page as JSON-LD. */
export type StructuredData = Readonly<Record<string, unknown>>

const ORGANIZATION_ID = `${STUDIO}/#organization`

/** Returns the schema.org Organization of the studio that makes Numen. */
export function buildOrganization(logoUrl: string): StructuredData {
  return {
    '@context': 'https://schema.org',
    '@type': 'Organization',
    '@id': ORGANIZATION_ID,
    name: 'Jiva Studio',
    url: STUDIO,
    logo: logoUrl,
    sameAs: STUDIO_PROFILES,
  }
}

/** Returns the schema.org SoftwareApplication of a free app of Numen. */
export function buildSoftwareApplication(app: {
  name: string
  description: string
  url: string
  applicationCategory: string
  operatingSystem: string
  sameAs?: readonly string[]
}): StructuredData {
  return {
    '@context': 'https://schema.org',
    '@type': 'SoftwareApplication',
    name: app.name,
    description: app.description,
    url: app.url,
    applicationCategory: app.applicationCategory,
    operatingSystem: app.operatingSystem,
    offers: { '@type': 'Offer', price: '0', priceCurrency: 'USD' },
    publisher: { '@id': ORGANIZATION_ID },
    ...(app.sameAs ? { sameAs: app.sameAs } : {}),
  }
}

/** Serializes a schema.org node for a `<script type="application/ld+json">` element. */
export function serializeStructuredData(node: StructuredData): string {
  return JSON.stringify(node).replaceAll('<', '\\u003c')
}
