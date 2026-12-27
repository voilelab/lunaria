// 收集打包進 App 的第三方套件授權。用法：node notices.mjs <輸出檔> [go build tags] [Go 套件] [vite mode]
// Go 的目標平台取自 GOOS、GOARCH 與 CGO_ENABLED。
import { execFileSync } from 'node:child_process'
import { readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { build } from 'vite'

const [output, tags = '', target = '.', mode = 'production'] = process.argv.slice(2)
if (!output) throw new Error('缺少輸出檔')
const here = import.meta.dirname
const root = join(here, '..')
const go = (...args) => execFileSync('go', args, { cwd: root, encoding: 'utf8', maxBuffer: 1 << 26 })

/** 讀取資料夾內的授權與 NOTICE，找不到授權時中止。 */
function texts(name, dir) {
  const files = readdirSync(dir).filter((f) => /^(licen[sc]e|copying|notice)/i.test(f)).sort()
  if (!files.some((f) => !/^notice/i.test(f))) throw new Error(`${name} 沒有授權檔`)
  return files.map((f) => readFileSync(join(dir, f), 'utf8').trim()).join('\n\n')
}

// 只列真正進到成品的 npm 套件
const packages = new Set()
await build({
  root: here,
  mode,
  logLevel: 'warn',
  build: { write: false },
  plugins: [{
    name: 'notices',
    generateBundle(_, bundle) {
      for (const chunk of Object.values(bundle)) {
        for (const [id, module] of Object.entries(chunk.modules ?? {})) {
          const found = id.match(/.*\/node_modules\/((?:@[^/]+\/)?[^/]+)/)
          if (found && module.renderedLength) packages.add(found[1])
        }
      }
    },
  }],
})
if (!packages.size) throw new Error('找不到任何 npm 套件')

// 沒附授權檔的套件：前者出自 Wails 的 repo，後者寫在原始碼開頭
const special = {
  '@wailsio/runtime': () => texts('Wails', go('list', '-m', '-f', '{{.Dir}}', 'github.com/wailsapp/wails/v3').trim()),
  'astronomy-engine': (dir) => {
    const header = readFileSync(join(dir, 'esm/astronomy.js'), 'utf8').match(/^\/\*\*([\s\S]*?)\*\//)?.[1] ?? ''
    if (!header.includes('MIT License')) throw new Error('astronomy-engine 的授權位置改變了')
    return header.replace('@preserve', '').replace(/^ {4}/gm, '').trim()
  },
}
const entries = [...packages].sort().map((name) => {
  const dir = join(here, 'node_modules', name)
  return [`${name} ${JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8')).version}`, special[name]?.(dir) ?? texts(name, dir)]
})
const modules = new Set(go('list', '-tags', tags, '-deps', '-f', '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}}\t{{.Dir}}{{end}}{{end}}', target).split('\n').filter(Boolean))
if (!modules.size) throw new Error('找不到任何 Go 模組')
for (const line of [...modules].sort()) {
  const [name, dir] = line.split('\t')
  entries.push([name, texts(name, dir)])
}
entries.push([go('env', 'GOVERSION').trim(), texts('Go', go('env', 'GOROOT').trim())])

const rule = '='.repeat(72)
writeFileSync(output, `Lunaria includes the following third-party software.\n\n${entries.map(([name, text]) => `${rule}\n${name}\n${rule}\n\n${text}\n`).join('\n')}`)
