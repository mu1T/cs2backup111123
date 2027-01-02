#!/usr/bin/env node
/**
 * Real-browser Playwright smoke suite against `vite preview` (production `frontend/dist`).
 *
 * Uses system Microsoft Edge via `playwright-core` (`channel: 'msedge'` with executablePath
 * fallback) so no separate 300MB Chromium download is needed.
 *
 * Usage:
 *   pnpm run test:smoke                                  # Smoke assertions only (keeps git status clean)
 *   node scripts/smoke-browser.mjs --update-screenshots  # Also refresh img/screenshots/*.png
 */

import fs from 'node:fs'
import net from 'node:net'
import path from 'node:path'
import { spawn, spawnSync } from 'node:child_process'
import { fileURLToPath } from 'node:url'
import { chromium } from 'playwright-core'

const __filename = fileURLToPath(import.meta.url)
const __dirname = path.dirname(__filename)
const FRONTEND_DIR = path.resolve(__dirname, '..')
const REPO_ROOT = path.resolve(FRONTEND_DIR, '..')
const DIST_INDEX = path.join(FRONTEND_DIR, 'dist', 'index.html')
const SCREENSHOTS_DIR = path.join(REPO_ROOT, 'img', 'screenshots')

const DESKTOP_VIEWPORT = { width: 1080, height: 680 }
const MOBILE_VIEWPORT = { width: 390, height: 844 }

const args = new Set(process.argv.slice(2))
const UPDATE_SCREENSHOTS = args.has('--update-screenshots')

const MOCK_LAN_INFO = {
  name: 'DESKTOP-CS2',
  pin_enabled: false,
  app_version: '2.5.0',
  port: 8765,
  shared_count: 2,
}

const MOCK_LAN_BACKUPS = {
  backups: [
    {
      id: 'local-123456789',
      backup_name: 'ZywOo_CS2 主力配置',
      account_id: '123456789',
      filename: 'cs2-backup-123456789.zip',
      size: 245760,
      created_at: '2026-12-28T14:30:00.000Z',
      contains_userdata: true,
      contains_cfg: true,
      is_local: true,
    },
    {
      id: 'pkg-nades',
      backup_name: '天梯通用 CFG 共享包',
      account_id: '',
      filename: 'cs2-cfg-pack-20261227.zip',
      size: 84920,
      created_at: '2026-12-27T09:15:00.000Z',
      contains_userdata: false,
      contains_cfg: true,
      is_local: false,
    },
  ],
}

function getFreePort() {
  return new Promise((resolve, reject) => {
    const srv = net.createServer()
    srv.unref()
    srv.on('error', reject)
    srv.listen(0, '127.0.0.1', () => {
      const addr = srv.address()
      const port = typeof addr === 'object' && addr ? addr.port : 0
      srv.close((err) => {
        if (err) reject(err)
        else resolve(port)
      })
    })
  })
}

function ensureDistBuilt() {
  if (fs.existsSync(DIST_INDEX)) return
  console.log('[smoke] frontend/dist missing; running `pnpm run build`...')
  const res = spawnSync('pnpm', ['run', 'build'], {
    cwd: FRONTEND_DIR,
    stdio: 'inherit',
    shell: process.platform === 'win32',
  })
  if (res.status !== 0) {
    throw new Error(`pnpm run build failed with exit code ${res.status ?? 'unknown'}`)
  }
}

function startPreviewServer(port) {
  const viteBin = path.join(FRONTEND_DIR, 'node_modules', 'vite', 'bin', 'vite.js')
  if (!fs.existsSync(viteBin)) {
    throw new Error(`Vite CLI not found at ${viteBin}`)
  }

  const child = spawn(
    process.execPath,
    [viteBin, 'preview', '--host', '127.0.0.1', '--port', String(port), '--strictPort'],
    {
      cwd: FRONTEND_DIR,
      stdio: ['ignore', 'pipe', 'pipe'],
      windowsHide: true,
    }
  )

  let stderr = ''
  let stdout = ''
  child.stdout?.on('data', (chunk) => {
    stdout += chunk.toString()
  })
  child.stderr?.on('data', (chunk) => {
    stderr += chunk.toString()
  })

  return {
    child,
    getLogs: () => ({ stdout: stdout.trim(), stderr: stderr.trim() }),
  }
}

async function waitForServerReady(url, child, getLogs, timeoutMs = 15000) {
  const deadline = Date.now() + timeoutMs
  let exitCode = null
  child.once('exit', (code) => {
    exitCode = code ?? 1
  })

  while (Date.now() < deadline) {
    if (exitCode !== null) {
      const { stdout, stderr } = getLogs()
      throw new Error(
        `vite preview exited early (code ${exitCode}).\nstdout: ${stdout}\nstderr: ${stderr}`
      )
    }
    try {
      const res = await fetch(url)
      if (res.ok) return
    } catch {
      // keep polling until server binds
    }
    await new Promise((r) => setTimeout(r, 150))
  }

  const { stdout, stderr } = getLogs()
  throw new Error(
    `Timed out waiting for vite preview at ${url}.\nstdout: ${stdout}\nstderr: ${stderr}`
  )
}

async function stopPreviewServer(child) {
  if (!child || child.exitCode !== null || child.killed) return
  await new Promise((resolve) => {
    const timer = setTimeout(() => {
      try {
        child.kill('SIGKILL')
      } catch {
        // already exited
      }
      resolve()
    }, 3000)
    child.once('exit', () => {
      clearTimeout(timer)
      resolve()
    })
    try {
      child.kill('SIGTERM')
    } catch {
      clearTimeout(timer)
      resolve()
    }
  })
}

async function launchSystemBrowser() {
  const launchAttempts = [
    { label: 'channel:msedge', options: { channel: 'msedge', headless: true } },
  ]

  const candidatePaths = [
    process.env.SMOKE_BROWSER_PATH,
    'C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe',
    'C:\\Program Files\\Microsoft\\Edge\\Application\\msedge.exe',
    'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
    'C:\\Program Files (x86)\\Google\\Chrome\\Application\\chrome.exe',
  ].filter(Boolean)

  for (const exePath of candidatePaths) {
    if (fs.existsSync(exePath)) {
      launchAttempts.push({
        label: `executablePath:${exePath}`,
        options: { executablePath: exePath, headless: true },
      })
    }
  }

  const errors = []
  for (const attempt of launchAttempts) {
    try {
      const browser = await chromium.launch(attempt.options)
      console.log(`[smoke] Launched browser via ${attempt.label}`)
      return browser
    } catch (err) {
      errors.push(`${attempt.label}: ${err?.message || err}`)
    }
  }

  throw new Error(`Unable to launch system Edge/Chrome browser:\n${errors.join('\n')}`)
}

function attachErrorCollector(page) {
  const consoleErrors = []
  const pageErrors = []

  page.on('console', (msg) => {
    if (msg.type() === 'error') {
      consoleErrors.push(msg.text())
    }
  })
  page.on('pageerror', (err) => {
    pageErrors.push(err?.stack || err?.message || String(err))
  })

  return {
    snapshotAndReset() {
      const out = {
        consoleErrors: [...consoleErrors],
        pageErrors: [...pageErrors],
      }
      consoleErrors.length = 0
      pageErrors.length = 0
      return out
    },
  }
}

async function mockLanShareRoutes(page) {
  await page.route('**/api/lan/info', async (route) => {
    await route.fulfill({
      status: 200,
      contentType: 'application/json; charset=utf-8',
      body: JSON.stringify(MOCK_LAN_INFO),
    })
  })
  await page.route('**/api/lan/backups', async (route) => {
    await route.fulfill({
      status: 200,
      contentType: 'application/json; charset=utf-8',
      body: JSON.stringify(MOCK_LAN_BACKUPS),
    })
  })
}

async function measureViewportOverflow(page, containerSelector = null) {
  return page.evaluate((sel) => {
    const container = sel ? document.querySelector(sel) : null
    return {
      scrollWidth: document.documentElement.scrollWidth,
      clientWidth: document.documentElement.clientWidth,
      innerWidth: window.innerWidth,
      innerHeight: window.innerHeight,
      containerScrollWidth: container ? container.scrollWidth : null,
      containerClientWidth: container ? container.clientWidth : null,
    }
  }, containerSelector)
}

async function settleUi(page, ms = 200) {
  await page.evaluate(async () => {
    if (document.fonts && document.fonts.ready) {
      await document.fonts.ready
    }
  })
  await page.waitForTimeout(ms)
}

async function run() {
  ensureDistBuilt()

  const port = await getFreePort()
  const baseUrl = `http://127.0.0.1:${port}`
  const { child: server, getLogs } = startPreviewServer(port)
  let browser = null

  const failures = []
  const recordCheck = (name, ok, detail) => {
    const tag = ok ? 'PASS' : 'FAIL'
    console.log(`[smoke] ${tag} | ${name} | ${detail}`)
    if (!ok) failures.push(`${name}: ${detail}`)
  }

  const checkErrors = (label, collector) => {
    const { consoleErrors, pageErrors } = collector.snapshotAndReset()
    const ok = consoleErrors.length === 0 && pageErrors.length === 0
    if (!ok) {
      recordCheck(
        `${label} runtime errors`,
        false,
        `console.error=${JSON.stringify(consoleErrors)} pageerror=${JSON.stringify(pageErrors)}`
      )
    }
    return ok
  }

  try {
    await waitForServerReady(baseUrl, server, getLogs)
    console.log(`[smoke] vite preview ready at ${baseUrl}`)

    browser = await launchSystemBrowser()

    // =========================================================================
    // 1. Production root `/` MUST keep rendering LanWebShare (never desktop)
    // =========================================================================
    {
      const context = await browser.newContext({ viewport: DESKTOP_VIEWPORT })
      const page = await context.newPage()
      const errors = attachErrorCollector(page)
      await mockLanShareRoutes(page)

      await page.goto(`${baseUrl}/`, { waitUntil: 'networkidle' })
      await page.locator('.lan-web-container').waitFor({ state: 'visible', timeout: 8000 })
      await page.locator('.backup-card').first().waitFor({ state: 'visible', timeout: 8000 })
      await settleUi(page, 150)

      const desktopCount = await page.locator('.app-layout').count()
      const cardCount = await page.locator('.backup-card').count()
      const vp = await measureViewportOverflow(page, '.lan-web-container')
      const noErr = checkErrors('prod root `/`', errors)

      recordCheck(
        'prod root `/` renders LanWebShare',
        desktopCount === 0 &&
          cardCount === 2 &&
          vp.scrollWidth <= vp.innerWidth + 1 &&
          (vp.containerScrollWidth ?? 0) <= (vp.containerClientWidth ?? 0) + 1 &&
          noErr,
        `desktopCount=${desktopCount}, cards=${cardCount}, scrollWidth=${vp.scrollWidth}/${vp.innerWidth}`
      )
      await context.close()
    }

    // =========================================================================
    // 2. Desktop workbench at 1080x680 (`/?mode=desktop`)
    // =========================================================================
    {
      const context = await browser.newContext({
        viewport: DESKTOP_VIEWPORT,
        deviceScaleFactor: 1,
      })
      const page = await context.newPage()
      const errors = attachErrorCollector(page)

      await page.goto(`${baseUrl}/?mode=desktop`, { waitUntil: 'networkidle' })
      await page.locator('.app-layout').waitFor({ state: 'visible', timeout: 10000 })
      await page.locator('.winui-command-bar').waitFor({ state: 'visible', timeout: 10000 })
      await page.locator('.card-account-config .profile-username').waitFor({ state: 'visible', timeout: 10000 })
      await page.locator('.card-game-cfg').waitFor({ state: 'visible', timeout: 10000 })
      await settleUi(page, 350)

      const initialVp = await measureViewportOverflow(page, '.local-backup-view')
      const initialNoErr = checkErrors('desktop initial load', errors)
      recordCheck(
        'desktop 1080x680 viewport overflow',
        initialVp.scrollWidth <= initialVp.innerWidth + 1 &&
          (initialVp.containerScrollWidth ?? 0) <= (initialVp.containerClientWidth ?? 0) + 1 &&
          initialNoErr,
        `scrollWidth=${initialVp.scrollWidth}/${initialVp.innerWidth}, viewScroll=${initialVp.containerScrollWidth}/${initialVp.containerClientWidth}, height=${initialVp.innerHeight}`
      )

      // LocalCommandBar single-row + zero clipped/overflowing buttons
      const cmdBar = await page.evaluate(() => {
        const bar = document.querySelector('.winui-command-bar')
        if (!bar) return null
        const barRect = bar.getBoundingClientRect()
        const buttons = Array.from(bar.querySelectorAll('button')).map((btn) => {
          const r = btn.getBoundingClientRect()
          return {
            text: (btn.textContent || '').trim().replace(/\s+/g, ' '),
            left: Math.round(r.left * 10) / 10,
            top: Math.round(r.top * 10) / 10,
            right: Math.round(r.right * 10) / 10,
            bottom: Math.round(r.bottom * 10) / 10,
            width: Math.round(r.width * 10) / 10,
            height: Math.round(r.height * 10) / 10,
            clipped:
              r.left < barRect.left - 0.5 ||
              r.right > barRect.right + 0.5 ||
              r.right > window.innerWidth + 0.5,
          }
        })
        const tops = buttons.map((b) => b.top)
        const rowSpreadPx =
          tops.length > 0 ? Math.round((Math.max(...tops) - Math.min(...tops)) * 10) / 10 : 0
        return {
          scrollWidth: bar.scrollWidth,
          clientWidth: bar.clientWidth,
          left: Math.round(barRect.left * 10) / 10,
          right: Math.round(barRect.right * 10) / 10,
          height: Math.round(barRect.height * 10) / 10,
          rowSpreadPx,
          buttons,
        }
      })

      const cmdBarOk =
        Boolean(cmdBar) &&
        cmdBar.scrollWidth <= cmdBar.clientWidth + 1 &&
        cmdBar.right <= DESKTOP_VIEWPORT.width + 0.5 &&
        cmdBar.rowSpreadPx <= 4 &&
        cmdBar.buttons.length >= 7 &&
        cmdBar.buttons.every((b) => !b.clipped && b.width > 0 && b.height > 0)

      const clippedButtons = (cmdBar?.buttons || [])
        .filter((b) => b.clipped)
        .map((b) => `${b.text}(right=${b.right})`)
      recordCheck(
        'LocalCommandBar single-row & no clipping',
        cmdBarOk,
        cmdBar
          ? `scrollWidth=${cmdBar.scrollWidth}/${cmdBar.clientWidth}, height=${cmdBar.height}px, buttons=${cmdBar.buttons.length}, rowSpread=${cmdBar.rowSpreadPx}px, clipped=[${clippedButtons.join(', ')}]`
          : 'missing .winui-command-bar'
      )

      // Check TopBar, main cards horizontal integrity & loaded images on desktop 1080x680
      const mainCards = await page.evaluate(() => {
        const selectors = [
          'header.topbar',
          '.card-account-config',
          '.card-game-cfg',
        ]
        const cards = selectors.map((sel) => {
          const el = document.querySelector(sel)
          if (!el) return { sel, missing: true }
          const r = el.getBoundingClientRect()
          return {
            sel,
            scrollWidth: el.scrollWidth,
            clientWidth: el.clientWidth,
            right: Math.round(r.right * 10) / 10,
            overflow: el.scrollWidth > el.clientWidth + 1 || r.right > window.innerWidth + 1,
          }
        })
        const brokenImages = Array.from(document.images)
          .filter((img) => !img.complete || img.naturalWidth === 0)
          .map((img) => img.getAttribute('src') || img.alt || '<img?>')
        return { cards, brokenImages, imageCount: document.images.length }
      })
      const mainCardsOk =
        mainCards.cards.every((c) => !c.missing && !c.overflow) &&
        mainCards.brokenImages.length === 0
      recordCheck(
        'desktop core cards & images fit 1080px without overflow',
        mainCardsOk,
        `${mainCards.cards
          .map((c) =>
            c.missing
              ? `${c.sel}=MISSING`
              : `${c.sel}=${c.scrollWidth}/${c.clientWidth}(R:${c.right})`
          )
          .join(', ')}, images=${mainCards.imageCount}, broken=[${mainCards.brokenImages.join(', ')}]`
      )

      if (UPDATE_SCREENSHOTS) {
        fs.mkdirSync(SCREENSHOTS_DIR, { recursive: true })
        const mainShot = path.join(SCREENSHOTS_DIR, '01-main-workbench.png')
        await page.screenshot({ path: mainShot, fullPage: false })
        console.log(`[smoke] Updated screenshot: ${path.relative(REPO_ROOT, mainShot)}`)
      }

      // Switch through all 3 top tabs: 本地备份, 局域网共享, 云同步
      const tabs = [
        {
          name: '本地备份',
          selector: 'header.topbar button[role="tab"]:has-text("本地备份")',
          viewSelector: '.local-backup-view',
        },
        {
          name: '局域网共享',
          selector: 'header.topbar button[role="tab"]:has-text("局域网共享")',
          viewSelector: '.lan-sharing-view',
        },
        {
          name: '云同步',
          selector: 'header.topbar [data-testid="tab-cloud"]',
          viewSelector: '[data-testid="cloud-sync-view"]',
        },
      ]

      for (const tab of tabs) {
        const btn = page.locator(tab.selector)
        await btn.click()
        await page.locator(tab.viewSelector).waitFor({ state: 'visible', timeout: 8000 })
        await settleUi(page, 250)

        const selected = await btn.getAttribute('aria-selected')
        const vp = await measureViewportOverflow(page, tab.viewSelector)
        const noErr = checkErrors(`tab ${tab.name}`, errors)
        const tabOk =
          selected === 'true' &&
          vp.scrollWidth <= vp.innerWidth + 1 &&
          (vp.containerScrollWidth ?? 0) <= (vp.containerClientWidth ?? 0) + 1 &&
          noErr

        recordCheck(
          `tab "${tab.name}"`,
          tabOk,
          `aria-selected=${selected}, docScroll=${vp.scrollWidth}/${vp.innerWidth}, viewScroll=${vp.containerScrollWidth}/${vp.containerClientWidth}`
        )

        if (tab.name === '云同步' && UPDATE_SCREENSHOTS) {
          const cloudShot = path.join(SCREENSHOTS_DIR, '09-cloud-sync.png')
          await page.screenshot({ path: cloudShot, fullPage: false })
          console.log(`[smoke] Updated screenshot: ${path.relative(REPO_ROOT, cloudShot)}`)
        }
      }

      // Return to 本地备份 tab before modal sweep
      await page.locator('header.topbar button[role="tab"]:has-text("本地备份")').click()
      await page.locator('.local-backup-view').waitFor({ state: 'visible', timeout: 8000 })
      await page.locator('.winui-command-bar').waitFor({ state: 'visible', timeout: 8000 })
      await settleUi(page, 250)

      // Open & close key v2.5 modals at 1080x680
      const modals = [
        {
          name: '导入 CFG / 片段',
          trigger: '[data-testid="game-cfg-import-btn"]',
          dialog: '[data-testid="cfg-import-modal"]',
          readySelector: '#cfg-import-textarea',
        },
        {
          name: '场景方案',
          trigger: '[data-testid="cmd-scene-profiles"]',
          dialog: '[data-testid="scene-profiles-modal"]',
          readySelector: '[data-testid="scene-profiles-modal"] .modal-title',
        },
        {
          name: '克隆到小号',
          trigger: '[data-testid="cmd-smurf-clone"]',
          dialog: '[data-testid="smurf-clone-modal"]',
          readySelector: '[data-testid="smurf-step-1"]',
        },
        {
          name: '网吧模式',
          trigger: '[data-testid="cmd-netcafe-mode"]',
          dialog: '[data-testid="netcafe-session-modal"]',
          readySelector: '[data-testid="netcafe-flow-explain"]',
        },
        {
          name: '录像清理',
          trigger: '[data-testid="btn-open-demo-inspector"]',
          dialog: '[data-testid="demo-inspector-overlay"] [role="dialog"]',
          readySelector: '[data-testid="demo-summary-bar"]',
        },
        {
          name: '历史备份与对比',
          trigger: '.winui-command-bar button:has-text("历史快照")',
          dialog: '.snapshots-modal-container[role="dialog"]',
          readySelector: '.snapshots-list .snapshot-item-card',
        },
        {
          name: '设置',
          trigger: 'header.topbar button.settings-trigger-btn',
          dialog: '.path-dialog[role="dialog"]',
          readySelector: '[data-testid="tab-general"]',
          secondaryTab: '[data-testid="tab-paths"]',
        },
      ]

      for (const modal of modals) {
        const triggerLoc = page.locator(modal.trigger).first()
        await triggerLoc.waitFor({ state: 'visible', timeout: 8000 })
        await triggerLoc.scrollIntoViewIfNeeded()
        await triggerLoc.click()

        const dialogLoc = page.locator(modal.dialog).first()
        await dialogLoc.waitFor({ state: 'visible', timeout: 8000 })
        if (modal.readySelector) {
          await page.locator(modal.readySelector).first().waitFor({ state: 'visible', timeout: 8000 })
        }
        await settleUi(page, 250)

        const measureDialog = () =>
          dialogLoc.evaluate((el) => {
            const r = el.getBoundingClientRect()
            return {
              left: Math.round(r.left * 10) / 10,
              top: Math.round(r.top * 10) / 10,
              right: Math.round(r.right * 10) / 10,
              bottom: Math.round(r.bottom * 10) / 10,
              width: Math.round(r.width * 10) / 10,
              height: Math.round(r.height * 10) / 10,
              scrollWidth: el.scrollWidth,
              clientWidth: el.clientWidth,
              docScrollWidth: document.documentElement.scrollWidth,
            }
          })

        const metrics = await measureDialog()

        let secondaryOk = true
        let secondaryDetail = ''
        if (modal.secondaryTab) {
          await page.locator(modal.secondaryTab).click()
          await settleUi(page, 200)
          const m2 = await measureDialog()
          secondaryOk =
            m2.left >= 0 &&
            m2.top >= 0 &&
            m2.right <= DESKTOP_VIEWPORT.width &&
            m2.bottom <= DESKTOP_VIEWPORT.height &&
            m2.scrollWidth <= m2.clientWidth + 1 &&
            m2.docScrollWidth <= DESKTOP_VIEWPORT.width + 1
          secondaryDetail = `, pathsTab=[L:${m2.left}, T:${m2.top}, R:${m2.right}, B:${m2.bottom}]`
        }

        const inViewport =
          metrics.width > 100 &&
          metrics.height > 100 &&
          metrics.left >= 0 &&
          metrics.top >= 0 &&
          metrics.right <= DESKTOP_VIEWPORT.width &&
          metrics.bottom <= DESKTOP_VIEWPORT.height &&
          metrics.scrollWidth <= metrics.clientWidth + 1 &&
          metrics.docScrollWidth <= DESKTOP_VIEWPORT.width + 1 &&
          secondaryOk

        // Press Escape to verify clean close
        await page.keyboard.press('Escape')
        let closedOnEscape = true
        try {
          await dialogLoc.waitFor({ state: 'hidden', timeout: 3000 })
        } catch {
          closedOnEscape = false
          const closeBtn = page
            .locator(`${modal.dialog} button[aria-label="关闭"], ${modal.dialog} button[title*="关闭"]`)
            .first()
          if (await closeBtn.isVisible().catch(() => false)) {
            await closeBtn.click().catch(() => {})
            await dialogLoc.waitFor({ state: 'hidden', timeout: 2000 }).catch(() => {})
          }
        }
        await settleUi(page, 120)

        const noErr = checkErrors(`modal ${modal.name}`, errors)
        recordCheck(
          `modal "${modal.name}"`,
          inViewport && closedOnEscape && noErr,
          `rect=[L:${metrics.left}, T:${metrics.top}, R:${metrics.right}, B:${metrics.bottom}] (${metrics.width}x${metrics.height}), dialogOverflow=${metrics.scrollWidth}/${metrics.clientWidth}${secondaryDetail}, escClosed=${closedOnEscape}`
        )
      }

      await context.close()
    }

    // =========================================================================
    // 3. Mobile `?mode=share` at 390x844
    // =========================================================================
    {
      const context = await browser.newContext({
        viewport: MOBILE_VIEWPORT,
        deviceScaleFactor: 2,
        isMobile: true,
        hasTouch: true,
      })
      const page = await context.newPage()
      const errors = attachErrorCollector(page)
      await mockLanShareRoutes(page)

      await page.goto(`${baseUrl}/?mode=share`, { waitUntil: 'networkidle' })
      await page.locator('.lan-web-container').waitFor({ state: 'visible', timeout: 8000 })
      await page.locator('.backup-card').first().waitFor({ state: 'visible', timeout: 8000 })
      await settleUi(page, 250)

      const metrics = await page.evaluate(() => {
        const container = document.querySelector('.lan-web-container')
        const cards = Array.from(document.querySelectorAll('.backup-card'))
        const maxCardRight = cards.reduce(
          (max, el) => Math.max(max, el.getBoundingClientRect().right),
          0
        )
        const brokenImages = Array.from(document.images)
          .filter((img) => !img.complete || img.naturalWidth === 0)
          .map((img) => img.getAttribute('src') || img.alt || '<img?>')
        return {
          docScrollWidth: document.documentElement.scrollWidth,
          innerWidth: window.innerWidth,
          innerHeight: window.innerHeight,
          containerScrollWidth: container ? container.scrollWidth : -1,
          containerClientWidth: container ? container.clientWidth : -1,
          cardCount: cards.length,
          maxCardRight: Math.round(maxCardRight * 10) / 10,
          desktopCount: document.querySelectorAll('.app-layout').length,
          brokenImages,
        }
      })

      const noErr = checkErrors('mobile ?mode=share', errors)
      const mobileOk =
        metrics.desktopCount === 0 &&
        metrics.cardCount === 2 &&
        metrics.docScrollWidth <= metrics.innerWidth + 1 &&
        metrics.containerScrollWidth <= metrics.containerClientWidth + 1 &&
        metrics.maxCardRight <= metrics.innerWidth + 1 &&
        metrics.brokenImages.length === 0 &&
        noErr

      recordCheck(
        'mobile `?mode=share` (390x844)',
        mobileOk,
        `cards=${metrics.cardCount}, maxCardRight=${metrics.maxCardRight}/${metrics.innerWidth}, docScroll=${metrics.docScrollWidth}/${metrics.innerWidth}, containerScroll=${metrics.containerScrollWidth}/${metrics.containerClientWidth}, brokenImages=[${metrics.brokenImages.join(', ')}]`
      )

      await context.close()
    }
  } finally {
    if (browser) {
      await browser.close().catch(() => {})
    }
    await stopPreviewServer(server)
  }

  if (failures.length > 0) {
    console.error(`\n[smoke] FAILED (${failures.length} issue(s)):`)
    for (const f of failures) {
      console.error(`  - ${f}`)
    }
    process.exit(1)
  }

  console.log('\n[smoke] ALL CHECKS PASSED.')
}

run().catch((err) => {
  console.error('[smoke] Fatal error:', err)
  process.exit(1)
})
