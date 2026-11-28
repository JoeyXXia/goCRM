import { readdirSync, readFileSync } from 'node:fs'
import { resolve, basename } from 'node:path'

/** Only repository-owned SVG assets are inputs; never user uploads. */
export function buildSvgSymbols(sources) {
  const seen = new Set()
  return sources.map(({ id, source }) => {
    if (!/^[A-Za-z_][\w.-]*$/.test(id) || seen.has(id)) throw new Error('Invalid or duplicate local SVG ID: ' + id)
    seen.add(id)
    const svg = source.match(/<svg\b([^>]*)>([\s\S]*)<\/svg>\s*$/i)
    if (!svg) throw new Error('Invalid local SVG: ' + id)
    const attributes = svg[1].replace(/\s+(?:xmlns(?::\w+)?|width|height|id)\s*=\s*(?:"[^"]*"|'[^']*')/gi, '')
    return '<symbol id="' + id + '"' + attributes + '>' + svg[2] + '</symbol>'
  }).join('\n')
}

export function localSvgSprite(roots) {
  function scan(directory) {
    return readdirSync(directory, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name)).flatMap(entry => {
      const path = resolve(directory, entry.name)
      if (entry.isDirectory()) return scan(path)
      if (!entry.isFile() || !entry.name.endsWith('.svg')) return []
      return [{ id: basename(entry.name, '.svg'), source: readFileSync(path, 'utf8') }]
    })
  }
  return {
    name: 'gva-local-svg-sprite',
    transformIndexHtml(html) {
      const symbols = buildSvgSymbols(roots.flatMap(root => scan(resolve(root))))
      return html.replace(/<body\b[^>]*>/i, body => body + '<svg id="gva-svg-sprite" xmlns="http://www.w3.org/2000/svg" aria-hidden="true" style="position:absolute;width:0;height:0;overflow:hidden">' + symbols + '</svg>')
    }
  }
}
