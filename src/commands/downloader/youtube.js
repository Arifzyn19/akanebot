import { youtubeService } from '../../services/youtube.service.js'
import { formatDuration }  from '../../utils/format.js'

const YT_URL_RE = /https?:\/\/(?:www\.youtube\.com\/(?:watch\?(?:.*&)?v=|shorts\/|embed\/)|youtu\.be\/)([A-Za-z0-9_-]{11})/i

export default {
  name:        'youtube',
  aliases:     ['yt', 'ytdl', 'ytvid', 'ytmp3', 'ytmp4'],
  category:    'downloader',
  description: 'Download video/audio YouTube & Shorts',
  cooldown:    20_000,

  async execute(ctx) {
    const url = ctx.text?.match(YT_URL_RE)?.[0]
      ?? ctx.quoted?.text?.match(YT_URL_RE)?.[0]

    if (!url) {
      return ctx.reply([
        '📥 *YouTube Downloader*',
        '',
        'Usage:',
        '  `!yt <url>`           → video (best quality)',
        '  `!yt <url> audio`     → audio (webm/m4a)',
        '  `!yt <url> 720`       → video 720p',
        '  `!yt <url> 480`       → video 480p',
        '  `!yt <url> 360`       → video 360p',
        '',
        '_Mendukung video biasa & Shorts_',
      ].join('\n'))
    }

    // Parse options dari args
    const args       = ctx.args
    const audioOnly  = args.some(a => ['audio', 'mp3', 'music'].includes(a.toLowerCase()))
    const qualityArg = args.find(a => /^\d{3,4}$/.test(a))
    const quality    = qualityArg ?? 'best'

    await ctx.react('⏳')
    await ctx.typing()

    try {
      const result = await youtubeService.resolve(url, { audioOnly, quality })

      // ── Audio ────────────────────────────────────────────────────────────────
      if (result.type === 'audio') {
        const mimetype = result.filename.endsWith('.webm') ? 'audio/webm' : 'audio/mp4'
        const caption  = _caption(result)
        const sendOpts = { mimetype, fileName: result.filename, ptt: false }

        try {
          await ctx.sendMedia('audio', result.url, caption, sendOpts)
        } catch {
          const buf = await youtubeService.toBuffer(result.url)
          await ctx.sendMedia('audio', buf, caption, sendOpts)
        }

        return ctx.react('✅')
      }

      // ── Video ────────────────────────────────────────────────────────────────
      if (result.type === 'video') {
        const caption = _caption(result, `📺 ${result.quality}`)

        try {
          await ctx.sendMedia('video', result.url, caption)
        } catch {
          const buf = await youtubeService.toBuffer(result.url)
          await ctx.sendMedia('video', buf, caption)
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
    `🎬 *${_trunc(result.title, 80)}*`,
    `👤 ${result.author}`,
    result.duration ? `⏱ ${formatDuration(result.duration * 1000)}` : '',
    extra,
  ].filter(Boolean).join('\n')
}

function _trunc(str, max) {
  if (!str) return ''
  return str.length > max ? str.slice(0, max - 3) + '...' : str
}
