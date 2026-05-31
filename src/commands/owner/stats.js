import { db }           from '../../database/index.js'
import { registry }     from '../../core/registry.js'
import { formatNumber, formatDuration, formatBytes } from '../../utils/format.js'

const startTime = Date.now()

export default {
  name:        'stats',
  aliases:     ['botstats', 'status'],
  category:    'owner',
  description: 'Statistik lengkap bot',
  cooldown:    10_000,
  ownerOnly:   true,

  async execute(ctx) {
    const uptime = formatDuration(Date.now() - startTime)
    const mem    = process.memoryUsage()

    // DB stats
    const totalUsers  = db.prepare(`SELECT COUNT(*) as c FROM users`).get()?.c ?? 0
    const totalGroups = db.prepare(`SELECT COUNT(*) as c FROM groups`).get()?.c ?? 0
    const premUsers   = db.prepare(`SELECT COUNT(*) as c FROM users WHERE premium = 1`).get()?.c ?? 0
    const bannedUsers = db.prepare(`SELECT COUNT(*) as c FROM users WHERE banned = 1`).get()?.c ?? 0
    const totalTx     = db.prepare(`SELECT COUNT(*) as c FROM transactions`).get()?.c ?? 0
    const topUser     = db.prepare(`SELECT push_name, level FROM users ORDER BY level DESC LIMIT 1`).get()

    // DB file size (approximate via pragma)
    const pageSize  = db.pragma('page_size', { simple: true })
    const pageCount = db.pragma('page_count', { simple: true })
    const dbSize    = formatBytes(pageSize * pageCount)

    const text = [
      `📊 *AkaneBot Statistics*`,
      ``,
      `⏱ Uptime    : *${uptime}*`,
      `💾 Memory   : *${formatBytes(mem.heapUsed)}* / ${formatBytes(mem.heapTotal)}`,
      `📦 Commands : *${registry.count()}*`,
      `🗄️  DB Size   : *${dbSize}*`,
      ``,
      `👥 Users     : *${formatNumber(totalUsers)}*`,
      `👑 Premium   : *${formatNumber(premUsers)}*`,
      `🚫 Banned    : *${formatNumber(bannedUsers)}*`,
      `🏠 Groups    : *${formatNumber(totalGroups)}*`,
      `💸 Transaksi : *${formatNumber(totalTx)}*`,
      topUser ? `🏆 Top Player: *${topUser.push_name}* (Lv.${topUser.level})` : '',
      ``,
      `🟢 Status    : *Online*`,
    ].filter(s => s !== null).join('\n')

    await ctx.reply(text)
  },
}
