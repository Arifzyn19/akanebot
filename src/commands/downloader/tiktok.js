import { tiktokService } from '../../services/tiktok.service.js'
import { formatDuration } from '../../utils/format.js'

const TIKTOK_URL_RE = /https?:\/\/(?:www\.|vm\.|vt\.)?tiktok\.com\/\S+/i

export default {
  name:        'tiktok',
  aliases:     ['tt', 'tikdown', 'ttdl'],
  category:    'downloader',
  description: 'Download video/audio/slideshow TikTok',
  cooldown:    15_000,

  async execute(ctx) {
    const url = ctx.text?.match(TIKTOK_URL_RE)?.[0]
      ?? ctx.quoted?.text?.match(TIKTOK_URL_RE)?.[0]

    if (!url) {
      return ctx.reply([
        '📥 *TikTok Downloader*',
        '',
        'Usage:',
        '  `!tt <url>`       → video',
        '  `!tt <url> audio` → audio track',
        '  `!tt <url> mp3`   → lagu asli',
        '',
        '_Short link (vt.tiktok.com / vm.tiktok.com) juga didukung_',
      ].join('\n'))
    }

    const mode      = ctx.args.find(a => ['audio', 'mp3', 'music'].includes(a.toLowerCase()))
    const audioOnly = !!mode
    const fullAudio = mode === 'mp3' || mode === 'music'

    await ctx.react('⏳')
    await ctx.typing()

    try {
      // result._cookie berisi cookie dari page fetch — wajib diteruskan ke toBuffer
      const result = await tiktokService.resolve(url, { audioOnly, fullAudio })
      const cookie = result._cookie ?? ''

      // ── Video ──────────────────────────────────────────────────────────────
      if (result.type === 'video') {
        const caption = _caption(result)

        // Coba kirim via URL langsung dulu (lebih cepat, Baileys stream langsung)
        // Kalau 403, fallback ke Buffer dengan cookie
        try {
          await ctx.sendMedia('video', result.url, caption)
        } catch {
          const buf = await tiktokService.toBuffer(result.url, cookie)
          await ctx.sendMedia('video', buf, caption)
        }

        return ctx.react('✅')
      }

      // ── Audio ──────────────────────────────────────────────────────────────
      if (result.type === 'audio') {
        const caption  = _caption(result)
        const mimetype = result.filename.endsWith('.mp3') ? 'audio/mpeg' : 'audio/mp4'
        const sendOpts = { mimetype, fileName: result.filename, ptt: false }

        try {
          await ctx.sendMedia('audio', result.url, caption, sendOpts)
        } catch {
          const buf = await tiktokService.toBuffer(result.url, cookie)
          await ctx.sendMedia('audio', buf, caption, sendOpts)
        }

        return ctx.react('✅')
      }

      // ── Slideshow ──────────────────────────────────────────────────────────
      if (result.type === 'slideshow') {
        await ctx.react('🖼️')

        for (let i = 0; i < result.images.length; i++) {
          const isLast  = i === result.images.length - 1
          const imgCap  = isLast ? _caption(result, `📸 ${result.images.length} foto`) : ''

          try {
            await ctx.sendMedia('image', result.images[i], imgCap)
          } catch {
            const buf = await tiktokService.toBuffer(result.images[i], cookie)
            await ctx.sendMedia('image', buf, imgCap)
          }
        }

        // Audio slideshow (optional)
        if (result.audio) {
          const buf = await tiktokService.toBuffer(result.audio, cookie).catch(() => null)
          if (buf) {
            await ctx.sock.sendMessage(ctx.jid, {
              audio:    buf,
              mimetype: 'audio/mp4',
              fileName: result.audioFilename + '.m4a',
              ptt:      false,
            }).catch(() => {})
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
  const lines = [
    `🎵 *${_trunc(result.title || result.musicTitle, 80) || 'TikTok'}*`,
    `👤 @${result.author}`,
    result.duration ? `⏱ ${formatDuration(result.duration * 1000)}` : '',
    extra,
  ].filter(Boolean)
  return lines.join('\n')
}

function _trunc(str, max) {
  if (!str) return ''
  return str.length > max ? str.slice(0, max - 3) + '...' : str
}