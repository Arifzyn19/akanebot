import { questRepo, walletRepo, userRepo, inventoryRepo } from '../../database/repositories/index.js'
import { db }          from '../../database/index.js'
import { formatNumber } from '../../utils/format.js'

const STATUS_ICON = (uq) => {
  if (uq.claimed)   return '✅'
  if (uq.completed) return '🎁'
  return '🔄'
}

export default {
  name:        'quest',
  aliases:     ['misi', 'quests'],
  category:    'rpg',
  description: 'Lihat & claim quest harian/mingguan',
  cooldown:    5_000,

  async execute(ctx) {
    userRepo.ensure(ctx.sender, { pushName: ctx.pushName })

    const sub = ctx.args[0]?.toLowerCase()

    // !quest claim <id>
    if (sub === 'claim') {
      const questId = ctx.args[1]
      if (!questId) return ctx.reply('Usage: `!quest claim <quest_id>`')

      const uq = questRepo.getProgress(ctx.sender, questId)
      if (!uq)             return ctx.reply('❌ Quest tidak ditemukan.')
      if (!uq.completed)   return ctx.reply(`❌ Quest belum selesai (${uq.progress}/${uq.goal}).`)
      if (uq.claimed)      return ctx.reply('✅ Reward sudah pernah diclaim.')

      const ok = questRepo.claim(ctx.sender, questId)
      if (!ok) return ctx.reply('❌ Gagal claim.')

      // Berikan reward
      db.transaction(() => {
        if (uq.reward_cash > 0) walletRepo.reward(ctx.sender, uq.reward_cash, `quest: ${questId}`)
        if (uq.reward_exp  > 0) userRepo.addExp(ctx.sender, uq.reward_exp)
        if (uq.reward_item)     inventoryRepo.add(ctx.sender, uq.reward_item, 1)
      })()

      const lines = [
        `🎉 *Quest Completed!*`,
        `📋 ${uq.name}`,
        ``,
      ]
      if (uq.reward_cash) lines.push(`🪙 +${formatNumber(uq.reward_cash)} cash`)
      if (uq.reward_exp)  lines.push(`⭐ +${uq.reward_exp} EXP`)
      if (uq.reward_item) lines.push(`📦 Item: ${uq.reward_item}`)

      return ctx.reply(lines.join('\n'))
    }

    // Default: list semua quest
    const quests = questRepo.getAllProgress(ctx.sender)

    // Ensure semua master quest punya row untuk user ini
    const masters = questRepo.allQuests()
    masters.forEach(q => questRepo.ensure(ctx.sender, q.id))

    const fresh = questRepo.getAllProgress(ctx.sender)
    if (!fresh.length) return ctx.reply('Tidak ada quest aktif saat ini.')

    const daily  = fresh.filter(q => q.type === 'daily')
    const weekly = fresh.filter(q => q.type === 'weekly')

    let text = `📋 *Quest List*\n`

    if (daily.length) {
      text += `\n*[ DAILY ]*\n`
      daily.forEach(uq => {
        const pct = Math.round((uq.progress / uq.goal) * 100)
        text += `${STATUS_ICON(uq)} *${uq.name}* \`${uq.quest_id}\`\n`
        text += `   ${uq.progress}/${uq.goal} (${pct}%)\n`
        text += `   🎁 ${formatNumber(uq.reward_cash)}🪙 · ${uq.reward_exp}⭐\n`
      })
    }

    if (weekly.length) {
      text += `\n*[ WEEKLY ]*\n`
      weekly.forEach(uq => {
        const pct = Math.round((uq.progress / uq.goal) * 100)
        text += `${STATUS_ICON(uq)} *${uq.name}* \`${uq.quest_id}\`\n`
        text += `   ${uq.progress}/${uq.goal} (${pct}%)\n`
        text += `   🎁 ${formatNumber(uq.reward_cash)}🪙 · ${uq.reward_exp}⭐\n`
      })
    }

    text += `\n_!quest claim <id> untuk ambil reward_`
    await ctx.reply(text.trimEnd())
  },
}
