import axios              from 'axios'
import { registry }       from '../../core/registry.js'
import { botSettingsRepo } from '../../database/repositories/index.js'
import config             from '../../config/index.js'

export default {
  name:        'help',
  aliases:     ['h', 'menu'],
  category:    'general',
  description: 'Lihat semua command yang tersedia',
  cooldown:    5_000,

  async execute(ctx) {
    const categories = registry.getCategories()
    const settings   = botSettingsRepo.getMenuConfig()

    // Ambil nama dan prefix dari settings DB, fallback ke config/.env
    const botName  = botSettingsRepo.get('bot_name')  || config.botName
    const prefix   = botSettingsRepo.get('bot_prefix') || config.prefix

    // ── Build teks menu ────────────────────────────────────────────────────
    const now    = new Date().toLocaleString('id-ID', { timeZone: config.timezone ?? 'Asia/Jakarta' })
    let text = `╭━━━〔 *${botName}* 〕━━━╮\n`
    text += `┃ 🕐 ${now}\n`
    text += `┃ 📦 ${registry.count()} commands tersedia\n`
    text += `┃ 🔑 Prefix: \`${prefix}\`\n`
    text += `╰━━━━━━━━━━━━━━━━━━━╯\n\n`

    for (const cat of categories) {
      const cmds = registry.getByCategory(cat)
      if (!cmds.length) continue

      const icons = {
        general:    '📋', economy: '💰', rpg:   '⚔️',
        shop:       '🛒', group:   '👥', owner: '👑',
        downloader: '📥', utility: '🔧',
      }
      const icon = icons[cat] ?? '📁'

      text += `${icon} *${cat.toUpperCase()}*\n`
      for (const cmd of cmds) {
        text += `  ┗ \`${prefix}${cmd.name}\` — ${cmd.description ?? 'No description'}\n`
      }
      text += '\n'
    }

    if (settings.footerText) {
      text += `_${settings.footerText}_\n`
    }

    text = text.trimEnd()

    // ── Coba kirim dengan thumbnail ────────────────────────────────────────
    const thumbUrl = settings.thumbnailUrl
    if (thumbUrl) {
      try {
        // Download thumbnail
        const { data } = await axios.get(thumbUrl, {
          responseType: 'arraybuffer',
          timeout: 10_000,
        })
        const thumbBuffer = Buffer.from(data)

        // Kirim sebagai link preview dengan thumbnail
        await ctx.sendLinkPreview(
          text,
          settings.url,
          settings.title,
          settings.desc,
          thumbBuffer
        )
        return
      } catch {
        // Gagal download thumbnail atau upload → fallback ke teks biasa
      }
    }

    // Fallback: kirim sebagai teks biasa
    await ctx.reply(text)
  },
}
