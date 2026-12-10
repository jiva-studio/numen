import { getCollection, type CollectionEntry } from 'astro:content'
import { selectPublishedPosts, type BlogPostMeta } from './feed'

export type BlogEntry = CollectionEntry<'blog'>

/** Returns all published blog posts sorted newest-first. */
export async function listPublishedPosts(): Promise<BlogEntry[]> {
  const entries = await getCollection('blog')
  return selectPublishedPosts(entries)
}

/** Projects a blog collection entry to its plain metadata record. */
export function toBlogPostMeta(entry: BlogEntry): BlogPostMeta {
  return {
    id: entry.id,
    title: entry.data.title,
    description: entry.data.description,
    publishedAt: entry.data.publishedAt,
    updatedAt: entry.data.updatedAt,
    author: entry.data.author,
    tags: entry.data.tags,
    draft: entry.data.draft,
  }
}
