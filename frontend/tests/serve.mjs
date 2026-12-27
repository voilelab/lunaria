// 複製初始 Vault 再啟動 App，測試可任意修改。
import { spawn } from 'node:child_process'
import { cpSync, rmSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('../..', import.meta.url))
const vault = fileURLToPath(new URL('../test-results-vault', import.meta.url))
rmSync(vault, { recursive: true, force: true })
const pack = fileURLToPath(new URL('../test-results-pack', import.meta.url)) // 選資料夾時固定選這個
cpSync(root + 'starter/Lunaria-Vault', vault, { recursive: true })
const app = spawn(root + 'bin/lunaria-server', { stdio: 'inherit', env: { ...process.env, LUNARIA_VAULT: vault, LUNARIA_PICK_FOLDER: pack } })
for (const signal of ['SIGINT', 'SIGTERM']) process.on(signal, () => app.kill(signal))
app.on('exit', (code) => process.exit(code ?? 0))
