import { botSettingsRepo } from '../../database/repositories/index.js'
import config              from '../../config/index.js'

/**
 * Command: botsetting
 *
 * Owner-only command untuk manage semua setting bot yang tersimpan di DB.
 * Perubahan langsung efektif tanpa restart.
 *
 * Usage:
 *   !botsetting                      → lihat semua setting
 *   !botsetting set <key> <value>    → set satu setting
 *   !botsetting reset <key>          → hapus setting (kembali default)
 *   !botsetting list                 → alias lihat semua
 *
 * Keys:
 *   bot_name        → nama bot
 *   bot_prefix      → prefix command (langsung efektif!)
 *   menu_url        → URL link preview di menu
 *   menu_title      → judul link preview menu
 *   menu_desc       → deskripsi link preview menu
 *   thumbnail_url   → URL gambar thumbnail menu
 *   bot_status      → online | busy | dnd
 *   footer_text     → teks footer di menu
 *   maintenance     → 0 | 1
 */

const KEYS = {
  bot_name:     'Nama bot (tampil di menu)',
  bot_prefix:   'Prefix command — langsung efektif',
  menu_url:     'URL link preview menu',
  menu_title:   'Judul link preview menu',
  menu_desc:    'Deskripsi link preview menu',
  thumbnail_url:'URL gambar thumbnail menu (direct image URL)',
  bot_status:   'Status bot: online | busy | dnd',
  footer_text:  'Teks footer di bawah menu',
  maintenance:  'Mode maintenance: 0 = off | 1 = on',
}

export default {
  name:        'botsetting',
  aliases:     ['bset', 'setsetting', 'settings'],
  category:    'owner',
  description: 'Kelola setting bot (owner only)',
  cooldown:    0,
  ownerOnly:   true,

  async execute(ctx) {
    const sub   = ctx.args[0]?.toLowerCase()
    const key   = ctx.args[1]?.toLowerCase()
    const value = ctx.args.slice(2).join(' ').trim()

    // ── Lihat semua ──────────────────────────────────────────────────────────
    if (!sub || sub === 'list' || sub === 'show') {
      const all = botSettingsRepo.getAllWithDefaults()

      let text = `⚙️ *Bot Settings*\n\n`
      for (const [k, desc] of Object.entries(KEYS)) {
        const val = botSettingsRepo.get(k) ?? '_(default)_'
        text += `*${k}*\n`
        text += `  ${desc}\n`
        text += `  Nilai: \`${val}\`\n\n`
      }
      text += `_!botsetting set <key> <value>_\n`
      text += `_!botsetting reset <key>_`

      return ctx.reply(text.trimEnd())
    }

    // ── Set ──────────────────────────────────────────────────────────────────
    if (sub === 'set') {
      if (!key)   return ctx.reply('Usage: `!botsetting set <key> <value>`')
      if (!KEYS[key]) return ctx.reply(`❌ Key tidak valid.\nKey tersedia: ${Object.keys(KEYS).join(', ')}`)
      if (!value) return ctx.reply(`Usage: \`!botsetting set ${key} <value>\``)

      // Special handling untuk prefix — langsung update config runtime
      if (key === 'bot_prefix') {
        config.prefix = value
      }

      // Special handling untuk bot_name — langsung update config runtime
      if (key === 'bot_name') {
        config.botName = value
      }

      botSettingsRepo.set(key, value)

      await ctx.reply([
        `✅ *Setting disimpan!*`,
        ``,
        `🔑 Key  : \`${key}\``,
        `📝 Value: \`${value}\``,
        ``,
        key === 'thumbnail_url' ? `_Thumbnail baru akan muncul di !menu berikutnya_` : '',
        key === 'bot_prefix'    ? `_Prefix langsung berubah ke \`${value}\`_` : '',
        key === 'maintenance'   ? `_Maintenance mode: ${value === '1' ? '🔧 ON' : '✅ OFF'}_` : '',
      ].filter(Boolean).join('\n'))
      return
    }

    // ── Reset ────────────────────────────────────────────────────────────────
    if (sub === 'reset') {
      if (!key) return ctx.reply('Usage: `!botsetting reset <key>`')
      if (!KEYS[key]) return ctx.reply(`❌ Key tidak valid.`)

      botSettingsRepo.reset(key)
      await ctx.reply(`✅ Setting \`${key}\` direset ke default.`)
      return
    }

    // ── Preview thumbnail ────────────────────────────────────────────────────
    if (sub === 'preview') {
      const thumbUrl = botSettingsRepo.get('thumbnail_url')
      if (!thumbUrl) return ctx.reply('❌ `thumbnail_url` belum di-set.\n_!botsetting set thumbnail_url <url gambar>_')

      const { default: axios } = await import('axios')
      try {
        const { data } = await axios.get(thumbUrl, { responseType: 'arraybuffer', timeout: 10_000 })
        await ctx.sendMedia('image', Buffer.from(data), `✅ Ini thumbnail menu kamu\nURL: ${thumbUrl}`)
      } catch (err) {
        await ctx.reply(`❌ Gagal download thumbnail: ${err.message}`)
      }
      return
    }

    await ctx.reply([
      '⚙️ *Bot Setting*',
      '',
      '`!botsetting`              → lihat semua',
      '`!botsetting set <k> <v>` → set nilai',
      '`!botsetting reset <k>`   → reset ke default',
      '`!botsetting preview`     → preview thumbnail',
    ].join('\n'))
  },
}
