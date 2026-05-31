import { readdirSync, statSync, existsSync } from 'fs'
import { join, resolve }  from 'path'
import { pathToFileURL }  from 'url'
import { registry }       from './registry.js'
import { pluginManager }  from '../plugins/manager.js'
import { logger }         from '../utils/logger.js'

const COMMANDS_DIR = resolve('src/commands')
const PLUGINS_DIR  = resolve('src/plugins')
const IGNORE_FILES = new Set(['manager.js'])

function findJsFiles(dir) {
  const result = []
  for (const entry of readdirSync(dir)) {
    const full = join(dir, entry)
    if (statSync(full).isDirectory()) result.push(...findJsFiles(full))
    else if (entry.endsWith('.js') && !entry.startsWith('_') && !IGNORE_FILES.has(entry)) result.push(full)
  }
  return result
}

/**
 * Register satu command object — reusable untuk default & named exports
 */
function registerCmd(cmd, file) {
  if (!cmd?.name || typeof cmd.execute !== 'function') return false
  registry.register(cmd)
  return true
}

export async function loadCommands() {
  if (!existsSync(COMMANDS_DIR)) { logger.warn('Commands dir not found'); return }
  const files = findJsFiles(COMMANDS_DIR)
  let loaded = 0, skipped = 0

  for (const file of files) {
    try {
      const mod = await import(pathToFileURL(file).href)

      // Support default export (single command)
      if (mod.default && registerCmd(mod.default, file)) {
        loaded++
        continue
      }

      // Support named exports (multiple commands per file)
      // Konvensi: nama export harus diakhiri 'Command' e.g. kickCommand
      let namedCount = 0
      for (const [key, val] of Object.entries(mod)) {
        if (key !== 'default' && key.endsWith('Command') && registerCmd(val, file)) {
          namedCount++
        }
      }

      if (namedCount > 0) { loaded += namedCount; continue }

      skipped++
      logger.warn({ file }, 'Skipped: no valid command export')

    } catch (err) {
      logger.error({ err, file }, 'Failed to load command')
    }
  }
  logger.info(`Commands: ${loaded} loaded, ${skipped} skipped`)
}

export async function loadPlugins() {
  if (!existsSync(PLUGINS_DIR)) { logger.warn('Plugins dir not found'); return }
  const files = findJsFiles(PLUGINS_DIR)
  let loaded  = 0

  for (const file of files) {
    try {
      const mod    = await import(pathToFileURL(file).href)
      const plugin = mod.default
      if (!plugin) continue
      if (typeof plugin.init === 'function') await plugin.init()
      pluginManager.register(plugin)
      loaded++
      logger.debug({ name: plugin.name ?? file }, 'Plugin loaded')
    } catch (err) {
      logger.error({ err, file }, 'Failed to load plugin')
    }
  }
  logger.info(`Plugins: ${loaded} loaded`)
}

export async function reloadCommand(file) {
  try {
    const url = `${pathToFileURL(file).href}?t=${Date.now()}`
    const mod  = await import(url)
    let count  = 0

    if (mod.default?.name) {
      registry.unregister(mod.default.name)
      registry.register(mod.default)
      count++
    }

    for (const [key, val] of Object.entries(mod)) {
      if (key !== 'default' && key.endsWith('Command') && val?.name) {
        registry.unregister(val.name)
        registry.register(val)
        count++
      }
    }

    if (count > 0) logger.info({ file, count }, 'Command(s) hot-reloaded')
    return count > 0
  } catch (err) {
    logger.error({ err, file }, 'Hot reload failed')
    return false
  }
}
