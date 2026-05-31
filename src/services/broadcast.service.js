import { db }     from '../database/index.js'
import { sleep }  from '../utils/format.js'
import { logger } from '../utils/logger.js'

/**
 * Broadcast Service
 *
 * Kirim pesan ke banyak JID dengan delay antar pesan.
 * WHY delay? WA rate-limit bot yang kirim burst — delay 2-3 detik per
 * pesan adalah sweet spot antara kecepatan dan keamanan dari ban.
 *
 * Features:
 *  - Delay configurable per kirim
 *  - Retry sekali kalau gagal
 *  - Progress callback untuk update status di chat
 *  - Support teks, gambar, video
 */
export class BroadcastService {
  /**
   * @param {import('baileys').WASocket} sock
   * @param {string[]} targets    Array of JIDs
   * @param {object}   content   Baileys message content
   * @param {object}   opts
   * @param {number}   opts.delayMs     Delay antar pesan (default 2500ms)
   * @param {Function} opts.onProgress  Callback(sent, failed, total)
   */
  async send(sock, targets, content, opts = {}) {
    const { delayMs = 2500, onProgress } = opts

    let sent = 0, failed = 0
    const errors = []

    for (const jid of targets) {
      try {
        await sock.sendMessage(jid, content)
        sent++
      } catch (err) {
        // Retry sekali setelah 3 detik
        await sleep(3000)
        try {
          await sock.sendMessage(jid, content)
          sent++
        } catch (retryErr) {
          failed++
          errors.push({ jid, err: retryErr.message })
          logger.warn({ jid, err: retryErr.message }, '[Broadcast] Failed after retry')
        }
      }

      if (onProgress) onProgress(sent, failed, targets.length)

      // Delay sebelum pesan berikutnya
      if (sent + failed < targets.length) await sleep(delayMs)
    }

    logger.info({ sent, failed, total: targets.length }, '[Broadcast] Complete')
    return { sent, failed, errors }
  }

  /**
   * Broadcast ke semua grup yang terdaftar di DB.
   */
  async toAllGroups(sock, content, opts = {}) {
    const groups = db.prepare(`SELECT jid FROM groups WHERE mute = 0`).all()
    return this.send(sock, groups.map(g => g.jid), content, opts)
  }

  /**
   * Broadcast ke semua user terdaftar (DM).
   * PERINGATAN: Sangat berisiko terkena ban — gunakan dengan sangat bijak.
   */
  async toAllUsers(sock, content, opts = {}) {
    const users = db.prepare(`SELECT jid FROM users WHERE banned = 0`).all()
    return this.send(sock, users.map(u => u.jid), content, {
      delayMs: 5000,   // Lebih lambat untuk DM
      ...opts,
    })
  }
}

export const broadcastService = new BroadcastService()
