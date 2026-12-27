#!/usr/bin/env node
// Quality gate mirroring ClashGate's check_i18n.py:
// 1. Every t('...') key used across web/src/** has a non-empty English translation in EN_UI.
// 2. No unused keys remain in EN_UI.
// 3. Every Go backend API code in internal/panel/errors.go has both zh and en entries in API_MESSAGES.

import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const webRoot = path.resolve(__dirname, '..')
const repoRoot = path.resolve(webRoot, '..')
const srcDir = path.join(webRoot, 'src')
const i18nFile = path.join(srcDir, 'lib', 'i18n.ts')
const goErrorsFile = path.join(repoRoot, 'internal', 'panel', 'errors.go')

function walk(dir) {
  const out = []
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name)
    if (entry.isDirectory()) out.push(...walk(full))
    else if (/\.(ts|tsx)$/.test(entry.name)) out.push(full)
  }
  return out
}

const i18nSrc = fs.readFileSync(i18nFile, 'utf8')

// Parse EN_UI keys
const enUiBlock = i18nSrc.match(/export const EN_UI: Record<string, string> = \{([\s\S]*?)\n\}/)
if (!enUiBlock) {
  console.error('Could not locate EN_UI block in i18n.ts')
  process.exit(1)
}
const enUiKeys = new Set()
const keyRe = /^\s*'((?:[^'\\]|\\.)*)'\s*:/gm
for (const m of enUiBlock[1].matchAll(keyRe)) {
  enUiKeys.add(m[1].replace(/\\'/g, "'"))
}

// Scan all t('...') / t("...") calls in web/src (excluding lib/i18n.ts)
const usedKeys = new Set()
const tCallRe = /\bt\(\s*(?:'((?:[^'\\]|\\.)*)'|"((?:[^"\\]|\\.)*)")/g
for (const file of walk(srcDir)) {
  if (path.resolve(file) === path.resolve(i18nFile)) continue
  const content = fs.readFileSync(file, 'utf8')
  for (const m of content.matchAll(tCallRe)) {
    const raw = m[1] !== undefined ? m[1].replace(/\\'/g, "'") : m[2].replace(/\\"/g, '"')
    usedKeys.add(raw)
  }
}

let failures = 0
for (const k of usedKeys) {
  if (!enUiKeys.has(k)) {
    console.error(`[i18n] Missing EN_UI translation for key: ${JSON.stringify(k)}`)
    failures++
  }
}
for (const k of enUiKeys) {
  if (!usedKeys.has(k)) {
    console.error(`[i18n] Unused EN_UI key: ${JSON.stringify(k)}`)
    failures++
  }
}

// Verify Go backend API message codes match API_MESSAGES in i18n.ts
const goErrSrc = fs.readFileSync(goErrorsFile, 'utf8')
const goConstMap = new Map()
for (const m of goErrSrc.matchAll(/^\s*(Code\w+)\s*=\s*"([^"]+)"/gm)) {
  goConstMap.set(m[1], m[2])
}
const allCodesBlock = goErrSrc.match(/var AllMessageCodes = \[\]string\{([\s\S]*?)\}/)
if (!allCodesBlock) {
  console.error('Could not locate AllMessageCodes in internal/panel/errors.go')
  process.exit(1)
}
const goCodes = new Set()
for (const m of allCodesBlock[1].matchAll(/\b(Code\w+)\b/g)) {
  const val = goConstMap.get(m[1])
  if (val) goCodes.add(val)
}

const apiMsgBlock = i18nSrc.match(/export const API_MESSAGES[\s\S]*?= \{([\s\S]*?)\n\}/)
if (!apiMsgBlock) {
  console.error('Could not locate API_MESSAGES block in i18n.ts')
  process.exit(1)
}
const tsApiCodes = new Set()
for (const m of apiMsgBlock[1].matchAll(/^\s*([a-z0-9_]+)\s*:\s*\{/gm)) {
  tsApiCodes.add(m[1])
}

for (const code of goCodes) {
  if (!tsApiCodes.has(code)) {
    console.error(`[i18n] Backend API code missing from API_MESSAGES: ${code}`)
    failures++
  }
}
for (const code of tsApiCodes) {
  if (!goCodes.has(code)) {
    console.error(`[i18n] Extra API_MESSAGES code not in Go AllMessageCodes: ${code}`)
    failures++
  }
}

if (failures > 0) {
  console.error(`\ni18n parity check failed with ${failures} issue(s).`)
  process.exit(1)
}
console.log(`i18n parity OK: ${usedKeys.size} UI keys + ${goCodes.size} backend API codes verified across zh/en.`)
