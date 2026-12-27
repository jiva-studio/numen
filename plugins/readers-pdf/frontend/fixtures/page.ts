/** A white page of the paper size 612 by 792 at `width`, with its number in the middle, as the address of a picture. */
export const renderPage = (page: number, width: number): string => {
  const tall = Math.round((width * 792) / 612)
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${tall}">
    <rect width="100%" height="100%" fill="#ffffff"/>
    <text x="50%" y="52%" text-anchor="middle" font-family="serif" font-size="${Math.round(width / 5)}" fill="#1d1f22">${page + 1}</text>
  </svg>`
  return `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`
}
