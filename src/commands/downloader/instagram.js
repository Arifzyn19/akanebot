import { instagramService } from '../../services/instagram.service.js'

const IG_URL_RE = /https?:\/\/(?:www\.)?instagram\.com\/(?:p|reel|reels|tv)\/[A-Za-z0-9_-]+/i

export default {
  name:        'instagram',
  aliases:     ['ig', 'igdl', 'insta', 'reels'],
  category:    'downloader',
  description: 'Download foto/video/carousel Instagram',
  cooldown:    15_000,

  async execute(ctx) {
    const url = ctx.text?.match(IG_URL_RE)?.[0]
      ?? ctx.quoted?.text?.match(IG_URL_RE)?.[0]

    if (!url) {
      return ctx.reply([
        '📥 *Instagram Downloader*',
        '',
        'Usage: `!ig <url>`',
        '',
        'Mendukung:',
        '  • Post foto / carousel',
        '  • Video & Reels',
        '',
        '_Hanya post publik yang bisa didownload_',
      ].join('\n'))
    }

    await ctx.react('⏳')
    await ctx.typing()

    try {
      const result = await instagramService.resolve(url)
      const cookie = result._cookie ?? ''

      // ── Foto tunggal ────────────────────────────────────────────────────────
      if (result.type === 'image') {
        try {
          await ctx.sendMedia('image', result.url, _caption(result))
        } catch {
          const buf = await instagramService.toBuffer(result.url, cookie)
          await ctx.sendMedia('image', buf, _caption(result))
        }
        return ctx.react('✅')
      }

      // ── Video / Reels ───────────────────────────────────────────────────────
      if (result.type === 'video') {
        try {
          await ctx.sendMedia('video', result.url, _caption(result))
        } catch {
          const buf = await instagramService.toBuffer(result.url, cookie)
          await ctx.sendMedia('video', buf, _caption(result))
        }
        return ctx.react('✅')
      }

      // ── Carousel (multi media) ──────────────────────────────────────────────
      if (result.type === 'carousel') {
        await ctx.react('🖼️')

        for (let i = 0; i < result.items.length; i++) {
          const item    = result.items[i]
          const isLast  = i === result.items.length - 1
          const cap     = isLast ? _caption(result, `📸 ${result.items.length} media`) : ''

          try {
            if (item.type === 'video') {
              await ctx.sendMedia('video', item.url, cap)
            } else {
              await ctx.sendMedia('image', item.url, cap)
            }
          } catch {
            const buf = await instagramService.toBuffer(item.url, cookie)
            const type = item.type === 'video' ? 'video' : 'image'
            await ctx.sendMedia(type, buf, cap)
          }
        }

        return ctx.react('✅')
      }

    } catch (err) {
      await ctx.react('❌')
      await ctx.reply(`❌ ${err.message}`)
    }
  },
}

function _caption(result, extra = '') {
  return [
    result.caption ? `📝 ${result.caption}` : null,
    `👤 @${result.owner}`,
    extra,
  ].filter(Boolean).join('\n')
}
