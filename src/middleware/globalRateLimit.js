import NodeCache from 'node-cache'

/**
 * Global Rate Limiter
 *
 * Limit total command per user per menit — terlepas dari cooldown per command.
 * Ini mencegah user spam banyak command berbeda sekaligus.
 *
 * Default: max 15 command per menit per user.
 * Owner tidak kena limit.
 */

const GLOBAL_LIMIT    = 15
const WINDOW_SEC      = 60

// Key: sender JID, Value: count dalam window
const rateCache = new NodeCache({ stdTTL: WINDOW_SEC, useClones: false })

export async function globalRateLimit(ctx, _command) {
  if (ctx.isOwner()) return true

  const key   = ctx.sender
  const count = (rateCache.get(key) ?? 0) + 1
  rateCache.set(key, count)

  if (count > GLOBAL_LIMIT) {
    // Hanya reply di pesan pertama yang melebihi limit
    if (count === GLOBAL_LIMIT + 1) {
      await ctx.reply(`⏳ Terlalu banyak command! Tunggu sebentar.`).catch(() => {})
    }
    return false
  }

  return true
}
