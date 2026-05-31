import { facebookService } from '../../services/facebook.service.js'

const FB_URL_RE = /https?:\/\/(?:www\.|m\.|mbasic\.)?(?:facebook\.com|fb\.watch)\/\S+/i

export default {
  name:        'facebook',
  aliases:     ['fb', 'fbdl', 'fbd'],
  category:    'downloader',
  description: 'Download video Facebook & Reels',
  cooldown:    15_000,

  async execute(ctx) {
    const url = ctx.text?.match(FB_URL_RE)?.[0]
      ?? ctx.quoted?.text?.match(FB_URL_RE)?.[0]

    if (!url) {
      return ctx.reply([
        '📥 *Facebook Downloader*',
        '',
        'Usage:',
        '  `!fb <url>`       → video HD (default)',
        '  `!fb <url> sd`    → video SD',
        '',
        '_Hanya video publik yang bisa didownload_',
      ].join('\n'))
    }

    const sdMode = ctx.args.some(a => a.toLowerCase() === 'sd')

    await ctx.react('⏳')
    await ctx.typing()

    try {
      const result = await facebookService.resolve(url, { hd: !sdMode })
      const cookie = result._cookie ?? ''

      const caption = [
        result.title ? `🎬 *${result.title}*` : '🎬 *Facebook Video*',
        result.hasHd ? `📺 ${sdMode ? 'SD' : 'HD'}` : '📺 SD',
      ].join('\n')

      try {
        await ctx.sendMedia('video', result.url, caption)
      } catch {
        const buf = await facebookService.toBuffer(result.url, cookie)
        await ctx.sendMedia('video', buf, caption)
      }

      await ctx.react('✅')

    } catch (err) {
      await ctx.react('❌')
      await ctx.reply(`❌ ${err.message}`)
    }
  },
}
