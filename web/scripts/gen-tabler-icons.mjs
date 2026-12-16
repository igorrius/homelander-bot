// Writes the Tabler outline icons as one gzipped JSON (name → SVG nodes) for the server, which sends module pages the
// nodes of the icons they use. Run after updating @tabler/icons: node scripts/gen-tabler-icons.mjs
import { readFileSync, writeFileSync } from 'node:fs'
import { createRequire } from 'node:module'
import { gzipSync } from 'node:zlib'

const require = createRequire(import.meta.url)
const file = require.resolve('@tabler/icons/tabler-nodes-outline.json')
const nodes = JSON.parse(readFileSync(file, 'utf8'))
const { version } = JSON.parse(readFileSync(file.replace('tabler-nodes-outline.json', 'package.json'), 'utf8'))
const out = new URL('../../internal/domain/pageicons/tabler-outline.json.gz', import.meta.url)
writeFileSync(out, gzipSync(JSON.stringify({ version, icons: nodes }), { level: 9 }))
console.log(`${Object.keys(nodes).length} icons of @tabler/icons ${version}`)
