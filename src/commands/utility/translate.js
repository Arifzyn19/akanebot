import axios from 'axios'

// Shortcut bahasa populer
const LANG_ALIASES = {
  id: 'id', indo: 'id', indonesia: 'id',
  en: 'en', eng: 'en', inggris: 'en', english: 'en',
  jp: 'ja', jepang: 'ja', ja: 'ja',
  kr: 'ko', korea: 'ko', ko: 'ko',
  ar: 'ar', arab: 'ar',
  zh: 'zh', china: 'zh', mandarin: 'zh',
  fr: 'fr', prancis: 'fr',
  de: 'de', jerman: 'de',
  es: 'es', spanyol: 'es',
  pt: 'pt', portugis: 'pt',
  ru: 'ru', rusia: 'ru',
  it: 'it', italia: 'it',
  ms: 'ms', melayu: 'ms',
}

export default {
  name:        'translate',
  aliases:     ['tr', 'tl', 'trans'],
  category:    'utility',
  description: 'Translate teks ke bahasa lain',
  cooldown:    5_000,

  async execute(ctx) {
    const [langArg, ...rest] = ctx.args
    let text = rest.join(' ').trim()

    // Support reply ke pesan
    if (!text && ctx.quoted?.text) text = ctx.quoted.text

    if (!langArg || !text) {
      return ctx.reply([
        '🌐 *Translate*',
        '',
        'Usage: `!tr <bahasa> <teks>`',
        '       `!tr <bahasa>` (reply ke pesan)',
        '',
        'Contoh:',
        '  `!tr en Halo dunia`',
        '  `!tr jp Selamat pagi`',
        '  `!tr id Hello world`',
      ].join('\n'))
    }

    const lang = LANG_ALIASES[langArg.toLowerCase()] ?? langArg.toLowerCase()

    await ctx.react('🌐')

    try {
      // Google Translate internal API
      const url = `https://translate.googleapis.com/translate_a/single?client=gtx&sl=auto&tl=${lang}&dt=t&q=${encodeURIComponent(text)}`

      const { data } = await axios.get(url, { timeout: 10_000 })

      // Response structure: [[["translated", "original", null, null, 1]]]
      const translated = data?.[0]?.map(seg => seg?.[0]).filter(Boolean).join('') ?? ''
      const detectedLang = data?.[2] ?? 'auto'

      if (!translated) return ctx.reply('❌ Gagal translate, coba lagi.')

      await ctx.reply([
        `🌐 *Translate*`,
        ``,
        `📝 Dari: \`${detectedLang}\` → \`${lang}\``,
        ``,
        translated,
      ].join('\n'))

    } catch (err) {
      await ctx.react('❌')
      await ctx.reply(`❌ Translate gagal: ${err.message}`)
    }
  },
}
