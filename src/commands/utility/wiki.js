import axios from 'axios'

export default {
  name:        'wiki',
  aliases:     ['wikipedia', 'cari'],
  category:    'utility',
  description: 'Cari informasi di Wikipedia',
  cooldown:    8_000,

  async execute(ctx) {
    const query = ctx.rawArgs.trim()
    if (!query) return ctx.reply('Usage: `!wiki <kata kunci>`')

    await ctx.react('🔍')

    try {
      // Wikipedia API — cari summary dalam Bahasa Indonesia, fallback English
      const langs = ['id', 'en']
      let result  = null

      for (const lang of langs) {
        try {
          const { data } = await axios.get(
            `https://${lang}.wikipedia.org/api/rest_v1/page/summary/${encodeURIComponent(query)}`,
            { timeout: 10_000 }
          )
          if (data?.extract) { result = { ...data, lang }; break }
        } catch { /* try next lang */ }
      }

      if (!result) {
        // Fallback: search endpoint
        const { data: searchData } = await axios.get('https://id.wikipedia.org/w/api.php', {
          params: { action: 'query', list: 'search', srsearch: query, format: 'json', srlimit: 1 },
          timeout: 10_000,
        })
        const firstResult = searchData?.query?.search?.[0]
        if (!firstResult) return ctx.reply(`❌ Tidak ada hasil untuk "*${query}*".`)

        const { data } = await axios.get(
          `https://id.wikipedia.org/api/rest_v1/page/summary/${encodeURIComponent(firstResult.title)}`,
          { timeout: 10_000 }
        )
        result = { ...data, lang: 'id' }
      }

      const extract = result.extract?.slice(0, 700)
      const more    = result.extract?.length > 700 ? '...' : ''
      const url     = result.content_urls?.desktop?.page ?? ''

      await ctx.reply([
        `📖 *${result.title}*`,
        result.description ? `_${result.description}_` : '',
        ``,
        extract + more,
        url ? `\n🔗 ${url}` : '',
      ].filter(Boolean).join('\n'))

    } catch (err) {
      await ctx.react('❌')
      await ctx.reply(`❌ Wiki gagal: ${err.message}`)
    }
  },
}
