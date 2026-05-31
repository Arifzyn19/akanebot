import { downloadMediaMessage } from 'baileys'
import { logger }               from '../../utils/logger.js'

export default {
  name:        'toimg',
  aliases:     ['toimage', 'stickertoimg', 'sticker2img'],
  category:    'utility',
  description: 'Convert sticker ke gambar',
  cooldown:    10_000,

  async execute(ctx) {
    const isSticker = ctx.msg.type === 'stickerMessage'
    const isQuotedSticker = ctx.quoted?.type === 'stickerMessage'

    if (!isSticker && !isQuotedSticker)
      return ctx.reply('❌ Reply ke sticker dengan `!toimg`')

    const targetRaw = isSticker
      ? ctx.raw
      : { message: ctx.quoted.message, key: ctx.quoted.key }

    await ctx.react('⏳')

    try {
      const buffer = await downloadMediaMessage(
        targetRaw,
        'buffer',
        {},
        {
          logger:          logger.child({ name: 'baileys-dl', level: 'silent' }),
          reuploadRequest: ctx.sock.updateMediaMessage,
        }
      )

      if (!buffer?.length) return ctx.reply('❌ Gagal download sticker.')

      // WebP sticker langsung kirim sebagai image — Baileys/WA handle convert
      await ctx.sock.sendMessage(ctx.jid, {
        image:   buffer,
        caption: '🖼️ Converted from sticker',
        mimetype: 'image/webp',
      }, { quoted: ctx.raw })

      await ctx.react('✅')

    } catch (err) {
      logger.error({ err: err.message }, '[toimg] Error')
      await ctx.react('❌')
      await ctx.reply(`❌ Gagal convert: ${err.message}`)
    }
  },
}
