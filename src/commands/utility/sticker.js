import { downloadMediaMessage } from 'baileys'
import { toStickerBuffer }      from '../../services/sticker.service.js'
import { logger }               from '../../utils/logger.js'

export default {
  name:        'sticker',
  aliases:     ['s', 'stiker', 'make'],
  category:    'utility',
  description: 'Convert gambar/video ke sticker WhatsApp',
  cooldown:    10_000,

  async execute(ctx) {
    // Support: kirim langsung + caption, atau reply ke media
    const isCurrentMedia = ctx.msg.isMedia
    const isQuotedMedia  = !!ctx.quoted?.isMedia

    if (!isCurrentMedia && !isQuotedMedia) {
      return ctx.reply([
        '🖼️ *Sticker Maker*',
        '',
        'Cara pakai:',
        '  • Kirim gambar/video + caption `!s`',
        '  • Reply ke gambar/video dengan `!s`',
        '  • `!s <pack> <author>` untuk set nama pack',
      ].join('\n'))
    }

    // Tentukan raw message yang akan di-download
    const targetRaw = isCurrentMedia
      ? ctx.raw
      : { message: ctx.quoted.message, key: ctx.quoted.key }

    const msgType = Object.keys(targetRaw.message ?? {})[0] ?? ''
    const allowed = ['imageMessage', 'videoMessage', 'stickerMessage', 'ptvMessage']

    if (!allowed.includes(msgType)) {
      return ctx.reply('❌ Hanya gambar atau video yang didukung.')
    }

    await ctx.react('⏳')
    await ctx.typing()

    try {
      // Download media
      const buffer = await downloadMediaMessage(
        targetRaw,
        'buffer',
        {},
        {
          logger:          logger.child({ name: 'baileys-dl', level: 'silent' }),
          reuploadRequest: ctx.sock.updateMediaMessage,
        }
      )

      if (!buffer?.length) return ctx.reply('❌ Gagal download media.')

      // Pack name & author dari args (opsional)
      const packName    = ctx.args[0] ?? undefined
      const packPublish = ctx.args[1] ?? undefined

      // Convert ke sticker buffer pakai writeExif (fluent-ffmpeg + node-webpmux)
      const stickerBuffer = await toStickerBuffer(buffer, { packName, packPublish })

      await ctx.sock.sendMessage(ctx.jid, { sticker: stickerBuffer }, { quoted: ctx.raw })
      await ctx.react('✅')

    } catch (err) {
      logger.error({ err: err.message }, '[Sticker] Error')
      await ctx.react('❌')
      await ctx.reply(`❌ Gagal buat sticker: ${err.message}`)
    }
  },
}
