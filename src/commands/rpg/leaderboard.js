import { userRepo, statsRepo } from '../../database/repositories/index.js'
import { formatNumber }        from '../../utils/format.js'

const MEDALS = ['🥇', '🥈', '🥉']

export default {
  name:        'leaderboard',
  aliases:     ['lb', 'top', 'ranking'],
  category:    'rpg',
  description: 'Top 10 player berdasarkan level atau W/L',
  cooldown:    15_000,

  async execute(ctx) {
    const mode = ctx.args[0]?.toLowerCase()

    if (mode === 'battle' || mode === 'win' || mode === 'pvp') {
      // Top by battle wins
      const rows = statsRepo.topWins(10)
      if (!rows.length) return ctx.reply('Belum ada data battle.')

      let text = `🏆 *Top Battle*\n\n`
      rows.forEach((r, i) => {
        const medal = MEDALS[i] ?? `${i + 1}.`
        const wr    = r.win + r.loss > 0
          ? Math.round((r.win / (r.win + r.loss)) * 100) : 0
        text += `${medal} *${r.push_name || 'Unknown'}*\n`
        text += `   ⚔️ ${r.win}W/${r.loss}L (${wr}%)\n`
      })

      return ctx.reply(text.trimEnd())
    }

    // Default: top by level
    const rows = userRepo.leaderboard(10)
    if (!rows.length) return ctx.reply('Belum ada data user.')

    let text = `🏆 *Top Level*\n\n`
    rows.forEach((r, i) => {
      const medal = MEDALS[i] ?? `${i + 1}.`
      text += `${medal} *${r.push_name || 'Unknown'}*\n`
      text += `   ⭐ Lv.${r.level} · 🪙 ${formatNumber(r.total_balance ?? 0)}\n`
    })

    text += `\n_!lb battle_ untuk top W/L`
    await ctx.reply(text.trimEnd())
  },
}
