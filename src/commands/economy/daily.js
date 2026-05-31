import { userRepo, walletRepo } from '../../database/repositories/index.js'
import { formatNumber }         from '../../utils/format.js'

const DAILY_AMOUNT     = 5_000
const DAILY_EXP        = 50
const DAILY_COOLDOWN   = 20 * 60 * 60 * 1000   // 20 jam

export default {
  name:        'daily',
  aliases:     ['claim', 'harian'],
  category:    'economy',
  description: 'Klaim reward harian kamu',
  cooldown:    DAILY_COOLDOWN,

  async execute(ctx) {
    const user = userRepo.ensure(ctx.sender, { pushName: ctx.pushName })

    // Reward cash
    walletRepo.reward(ctx.sender, DAILY_AMOUNT, 'daily reward')

    // Reward EXP + cek levelup
    const { leveledUp, newLevel } = userRepo.addExp(ctx.sender, DAILY_EXP)

    let text = [
      `🎁 *Daily Reward!*`,
      ``,
      `🪙 +${formatNumber(DAILY_AMOUNT)} cash`,
      `⭐ +${DAILY_EXP} EXP`,
    ].join('\n')

    if (leveledUp) {
      text += `\n\n🎉 *LEVEL UP!* Kamu sekarang level *${newLevel}*!`
    }

    await ctx.reply(text)
  },
}
