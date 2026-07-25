import { registry }           from './registry.js'
import { buildContext }       from './context.js'
import { runMiddleware }      from '../middleware/index.js'
import { groupRepo,
         botSettingsRepo }    from '../database/repositories/index.js'
import { logger }             from '../utils/logger.js'
import config                 from '../config/index.js'

const prefixRegex = () => new RegExp(`^[${escapeRegex(config.prefix)}]`)

export async function route(serialized, sock) {
  const { text, fromMe } = serialized

  if (!text) return
  if (fromMe && !config.respondToSelf) return

  // ── Mute grup check ───────────────────────────────────────────────────────
  if (serialized.isGroup) {
    const group = groupRepo.find(serialized.jid)
    if (group?.mute) return
  }

  if (!prefixRegex().test(text)) return

  const withoutPrefix = text.slice(config.prefix.length).trim()
  if (!withoutPrefix) return

  const [commandName] = withoutPrefix.split(/\s+/)
  if (!commandName) return

  const command = registry.get(commandName.toLowerCase())
  if (!command) return

  const ctx = buildContext(serialized, sock)

  // ── Maintenance mode — baca dari DB, owner bypass ─────────────────────────
  if (botSettingsRepo.isMaintenanceMode() && !ctx.isOwner()) {
    return ctx.reply('🔧 Bot sedang dalam maintenance. Coba lagi nanti.').catch(() => {})
  }

  logger.debug({ command: command.name, sender: ctx.sender }, 'Command dispatched')

  try {
    if (!await runMiddleware(ctx, command)) return
    await ctx.typing()
    await command.execute(ctx)
  } catch (err) {
    logger.error({ err, command: command.name, sender: ctx.sender }, 'Command error')
    await ctx.reply(`❌ *Error:* ${err.message}`).catch(() => {})
  }
}

function escapeRegex(str) {
  return str.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}
