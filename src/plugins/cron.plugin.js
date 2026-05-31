import { db }          from '../database/index.js'
import { cooldownRepo } from '../database/repositories/index.js'
import { logger }       from '../utils/logger.js'

/**
 * Cron Plugin
 *
 * Scheduled tasks tanpa dependency eksternal.
 * Pakai setInterval — cukup untuk kebutuhan bot.
 *
 * Kalau butuh cron expression (*/5 * * * *), install node-cron:
 *   npm install node-cron
 *   import cron from 'node-cron'
 *   cron.schedule('0 0 * * *', () => this._dailyReset())
 *
 * Tasks:
 *  - Setiap 10 menit : cleanup expired cooldowns
 *  - Setiap jam      : cleanup expired premium
 *  - Setiap hari     : log statistik harian
 */

export default {
  name:      'cron',
  _timers:   [],

  init() {
    // Cooldown cleanup — setiap 10 menit
    this._timers.push(
      setInterval(() => this._cleanupCooldowns(), 10 * 60 * 1000)
    )

    // Premium expiry check — setiap jam
    this._timers.push(
      setInterval(() => this._cleanupPremium(), 60 * 60 * 1000)
    )

    // Daily stats log — setiap 24 jam
    this._timers.push(
      setInterval(() => this._dailyStats(), 24 * 60 * 60 * 1000)
    )

    // Jalankan langsung saat startup
    this._cleanupCooldowns()
    this._cleanupPremium()

    logger.info('[Cron] Plugin initialized — 3 jobs scheduled')
  },

  destroy() {
    this._timers.forEach(t => clearInterval(t))
    this._timers = []
    logger.debug('[Cron] All timers cleared')
  },

  _cleanupCooldowns() {
    try {
      const deleted = cooldownRepo.cleanup()
      if (deleted > 0) logger.debug(`[Cron] Cleaned ${deleted} expired cooldowns`)
    } catch (err) {
      logger.warn({ err: err.message }, '[Cron] Cooldown cleanup failed')
    }
  },

  _cleanupPremium() {
    try {
      const { changes } = db.prepare(`
        UPDATE users
        SET premium = 0, premium_exp = 0, updated_at = unixepoch()
        WHERE premium = 1
          AND premium_exp > 0
          AND premium_exp < unixepoch()
      `).run()

      if (changes > 0) logger.info(`[Cron] ${changes} expired premium users cleaned`)
    } catch (err) {
      logger.warn({ err: err.message }, '[Cron] Premium cleanup failed')
    }
  },

  _dailyStats() {
    try {
      const users    = db.prepare(`SELECT COUNT(*) as c FROM users`).get()?.c ?? 0
      const groups   = db.prepare(`SELECT COUNT(*) as c FROM groups`).get()?.c ?? 0
      const premium  = db.prepare(`SELECT COUNT(*) as c FROM users WHERE premium = 1`).get()?.c ?? 0
      const todayTx  = db.prepare(`
        SELECT COUNT(*) as c FROM transactions
        WHERE created_at > unixepoch() - 86400
      `).get()?.c ?? 0

      logger.info({
        users, groups, premium, todayTransactions: todayTx,
      }, '[Cron] Daily stats')
    } catch (err) {
      logger.warn({ err: err.message }, '[Cron] Daily stats failed')
    }
  },
}
