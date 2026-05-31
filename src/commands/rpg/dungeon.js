import { dungeonService }  from '../../services/dungeon.service.js'
import { statsRepo }       from '../../database/repositories/index.js'
import { formatNumber }    from '../../utils/format.js'

const HP_LEN = 8
const bar = (cur, max) => {
  const f = Math.round((cur / max) * HP_LEN)
  return '█'.repeat(f) + '░'.repeat(HP_LEN - f)
}

export default {
  name:        'dungeon',
  aliases:     ['dg', 'explore', 'pve'],
  category:    'rpg',
  description: 'Masuki dungeon dan lawan monster PvE',
  cooldown:    15_000,

  async execute(ctx) {
    const sub = ctx.args[0]?.toLowerCase()

    // !dungeon monsters — lihat daftar monster
    if (sub === 'monsters' || sub === 'list') {
      const monsters = dungeonService.getMonsters()
      let text = `👾 *Daftar Monster*\n\n`
      monsters.forEach(m => {
        text += `${m.emoji} *${m.name}* _(${m.rarity})_\n`
        text += `  ❤️${m.hp} ⚔️${m.atk} 🛡️${m.def}\n`
        text += `  💰 ${formatNumber(m.reward[0])}–${formatNumber(m.reward[1])} · ⭐${m.exp} EXP\n`
      })
      return ctx.reply(text.trimEnd())
    }

    const pStats = statsRepo.ensure(ctx.sender)
    if (pStats.hp <= 0) return ctx.reply('❤️ HP kamu 0! Pakai `!heal` dulu.')

    await ctx.react('⚔️')
    await ctx.typing()

    try {
      const result = dungeonService.explore(ctx.sender)
      const { monster, rounds, won, rewardCash, rewardExp, drop, finalHp } = result

      // Ambil max 4 ronde untuk log
      const roundLog = rounds.slice(0, 4).map(r => {
        const p = r.events.find(e => e.by === 'player')
        const m = r.events.find(e => e.by === 'monster')
        return [
          p && `  ⚔️ Kamu hit *${formatNumber(p.dmg)}*`,
          m && `  💢 ${monster.emoji} hit *${formatNumber(m.dmg)}*`,
          `  ❤️ ${r.pHp} vs 👾 ${r.mHp}`,
        ].filter(Boolean).join('\n')
      }).join('\n\n')

      const newStats = statsRepo.find(ctx.sender)
      const hpBar   = bar(finalHp, newStats?.max_hp ?? 100)

      let text = [
        `${monster.emoji} *DUNGEON — ${monster.name}*`,
        ``,
        roundLog,
        rounds.length > 4 ? `\n  _...${rounds.length - 4} ronde lagi..._` : '',
        ``,
        won ? `🏆 *MENANG!*` : `💀 *KALAH!*`,
        `❤️ HP: [${hpBar}] ${finalHp}`,
      ].filter(s => s !== null).join('\n')

      if (won) {
        text += `\n\n🎁 *Reward:*`
        text += `\n  🪙 +${formatNumber(rewardCash)}`
        text += `\n  ⭐ +${rewardExp} EXP`
        if (drop) text += `\n  📦 Drop: *${drop}*`
      } else {
        text += `\n⭐ +${rewardExp} EXP (consolation)`
      }

      await ctx.reply(text)
      await ctx.react(won ? '✅' : '💀')

    } catch (err) {
      await ctx.react('❌')
      await ctx.reply(`❌ ${err.message}`)
    }
  },
}
