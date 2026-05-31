import { battleService }              from '../../services/battle.service.js'
import { userRepo, statsRepo }        from '../../database/repositories/index.js'
import { formatNumber }               from '../../utils/format.js'
import { phoneToJid }                 from '../../utils/jid.js'

export default {
  name:        'battle',
  aliases:     ['fight', 'lawan', 'duel'],
  category:    'rpg',
  description: 'Tantang user lain untuk battle',
  cooldown:    30_000,   // 30 detik antar battle

  async execute(ctx) {
    const targetJid = ctx.mentions[0] ?? (ctx.args[0] ? phoneToJid(ctx.args[0]) : null)

    if (!targetJid)
      return ctx.reply('Usage: `!battle @tag` atau `!battle nomor`')

    if (targetJid === ctx.sender)
      return ctx.reply('❌ Tidak bisa battle sama diri sendiri.')

    // Ensure kedua player terdaftar
    userRepo.ensure(ctx.sender, { pushName: ctx.pushName })
    const target = userRepo.findById(targetJid)
    if (!target) return ctx.reply('❌ User tersebut belum terdaftar.')

    const aStats = statsRepo.ensure(ctx.sender)
    const dStats = statsRepo.ensure(targetJid)

    if (aStats.hp <= 0)
      return ctx.reply('❤️ HP kamu 0! Pakai `!heal` dulu.')
    if (dStats.hp <= 0)
      return ctx.reply('❤️ HP lawan sedang 0, tunggu dia heal dulu.')

    try {
      await ctx.react('⚔️')
      const result = battleService.fight(ctx.sender, targetJid)

      const winnerUser = userRepo.findById(result.winner)
      const loserUser  = userRepo.findById(result.loser)

      // Format ronde — ambil max 3 ronde biar tidak terlalu panjang
      const roundLines = result.rounds.slice(0, 3).map((r) => {
        const evts = r.events.map((e) => {
          if (e.type === 'dodge') return `  💨 @${e.by.split('@')[0]} dodge!`
          const icon = e.type === 'crit' ? '💥' : '⚔️'
          return `  ${icon} @${e.by.split('@')[0]} hit *${formatNumber(e.dmg)}*${e.type === 'crit' ? ' CRIT!' : ''}`
        }).join('\n')
        return `*Ronde ${r.round}*\n${evts}\n  ❤️ ${r.aHp} vs ${r.dHp}`
      }).join('\n\n')

      const text = [
        `⚔️ *BATTLE RESULT!*`,
        ``,
        roundLines,
        result.rounds.length > 3 ? `\n  _...${result.rounds.length - 3} ronde lagi..._` : '',
        ``,
        `🏆 *Menang: @${result.winner.split('@')[0]}*`,
        `💀 Kalah : @${result.loser.split('@')[0]}`,
        ``,
        `🎁 Reward pemenang:`,
        `  🪙 +${formatNumber(result.reward.cash)}`,
        `  ⭐ +${result.reward.exp} EXP`,
      ].join('\n')

      await ctx.reply(text, {
        mentions: [result.winner, result.loser],
      })

    } catch (err) {
      await ctx.reply(`❌ ${err.message}`)
    }
  },
}
