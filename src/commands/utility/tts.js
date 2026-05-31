import axios from 'axios'

export default {
  name:        'tts',
  aliases:     ['speak', 'suara'],
  category:    'utility',
  description: 'Convert teks ke suara (Text to Speech)',
  cooldown:    10_000,

  async execute(ctx) {
    const text = ctx.rawArgs.trim()
    if (!text) return ctx.reply('Usage: `!tts <teks>`')
    if (text.length > 200) return ctx.reply('❌ Maksimal 200 karakter.')

    await ctx.react('🔊')
    await ctx.typing()

    try {
      // Google TTS — public endpoint, no API key needed
      const url = `https://translate.google.com/translate_tts?ie=UTF-8&q=${encodeURIComponent(text)}&tl=id&client=tw-ob`

      const { data } = await axios.get(url, {
        responseType: 'arraybuffer',
        headers: {
          'user-agent': 'Mozilla/5.0 (Windows NT 10.0; Win64; x64)',
          'referer':    'https://translate.google.com/',
        },
        timeout: 15_000,
      })

      const buffer = Buffer.from(data)

      await ctx.sock.sendMessage(ctx.jid, {
        audio:    buffer,
        mimetype: 'audio/mpeg',
        ptt:      true,   // Voice note supaya langsung play
      }, { quoted: ctx.raw })

      await ctx.react('✅')

    } catch (err) {
      await ctx.react('❌')
      await ctx.reply(`❌ TTS gagal: ${err.message}`)
    }
  },
}
