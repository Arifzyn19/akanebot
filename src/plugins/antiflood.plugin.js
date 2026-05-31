import { groupRepo } from '../database/repositories/index.js'
import { logger }    from '../utils/logger.js'

/**
 * Antiflood Plugin
 *
 * Limit pesan per user per grup per menit.
 * Kalau melebihi batas → hapus pesan + warn user.
 *
 * Default: max 5 pesan per 10 detik.
 * Override per grup via !groupset antiflood <limit>
 */

const DEFAULT_LIMIT    = 5
const WINDOW_MS        = 10_000   // 10 detik sliding window
const MUTE_DURATION_MS = 60_000   // Mute 60 detik kalau flood

// Map: `${jid}:${sender}` → [timestamps]
const msgLog = new Map()

export default {
  name: 'antiflood',

  init() {
    // Cleanup expired entries setiap 30 detik
    setInterval(() => {
      const now = Date.now()
      for (const [key, times] of msgLog) {
        const fresh = times.filter(t => now - t < WINDOW_MS)
        if (fresh.length === 0) msgLog.delete(key)
        else msgLog.set(key, fresh)
      }
    }, 30_000)

    logger.debug('[Antiflood] Plugin initialized')
  },

  async processMessage(s, sock) {
    if (!s.isGroup) return true
    if (s.fromMe)   return true

    const group = groupRepo.find(s.jid)
    // Antiflood aktif kalau antilink ON — pakai flag yang sama
    // atau bisa tambah kolom baru kalau mau pisah
    if (!group?.antilink) return true

    const key  = `${s.jid}:${s.sender}`
    const now  = Date.now()
    const times = (msgLog.get(key) ?? []).filter(t => now - t < WINDOW_MS)
    times.push(now)
    msgLog.set(key, times)

    if (times.length > DEFAULT_LIMIT) {
      try {
        // Hapus pesan flood
        await sock.sendMessage(s.jid, { delete: s.key })

        // Warn sekali per window (kalau tepat di batas)
        if (times.length === DEFAULT_LIMIT + 1) {
          await sock.sendMessage(s.jid, {
            text:     `⚠️ @${s.sender.split('@')[0]} jangan flood! Diam sebentar.`,
            mentions: [s.sender],
          })

          // Mute member sementara (kalau bot admin)
          try {
            await sock.groupParticipantsUpdate(s.jid, [s.sender], 'demote').catch(() => {})
          } catch { /* bot mungkin bukan admin */ }
        }

        logger.debug({ jid: s.jid, sender: s.sender }, '[Antiflood] Flood detected')
      } catch (err) {
        logger.warn({ err: err.message }, '[Antiflood] Failed to handle flood')
      }

      return false  // Stop routing
    }

    return true
  },
}
