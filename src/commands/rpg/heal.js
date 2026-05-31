import { userRepo, statsRepo, inventoryRepo, walletRepo } from '../../database/repositories/index.js'
import { formatNumber } from '../../utils/format.js'

const HEAL_COST_PER_HP = 10   // 10 cash per 1 HP
const POTION_HEAL = {
  potion_hp_sm: 50,
  potion_hp_md: 150,
  potion_hp_lg: 500,
}

export default {
  name:        'heal',
  aliases:     ['pulihkan', 'hp'],
  category:    'rpg',
  description: 'Pulihkan HP — pakai potion atau bayar cash',
  cooldown:    10_000,

  async execute(ctx) {
    userRepo.ensure(ctx.sender, { pushName: ctx.pushName })
    const stats = statsRepo.ensure(ctx.sender)

    if (stats.hp >= stats.max_hp)
      return ctx.reply('❤️ HP kamu sudah penuh!')

    const missing = stats.max_hp - stats.hp

    // Cek apakah punya potion (prioritas: large → medium → small)
    const potionOrder = ['potion_hp_lg', 'potion_hp_md', 'potion_hp_sm']
    const potionId    = potionOrder.find(id => inventoryRepo.hasItem(ctx.sender, id))

    if (potionId) {
      const healAmt = POTION_HEAL[potionId]
      inventoryRepo.remove(ctx.sender, potionId, 1)
      statsRepo.addHp(ctx.sender, healAmt)
      const newStats = statsRepo.find(ctx.sender)

      return ctx.reply([
        `🧪 *Potion digunakan!*`,
        `❤️ HP: ${stats.hp} → *${newStats.hp}* / ${stats.max_hp}`,
        `+${Math.min(healAmt, missing)} HP dipulihkan`,
      ].join('\n'))
    }

    // Tidak ada potion — bayar cash
    const cost = missing * HEAL_COST_PER_HP
    const wallet = walletRepo.find(ctx.sender)

    if (!wallet || wallet.cash < cost) {
      const canAfford = Math.floor((wallet?.cash ?? 0) / HEAL_COST_PER_HP)
      return ctx.reply([
        `❌ Tidak punya potion & cash tidak cukup.`,
        `💸 Full heal butuh: 🪙${formatNumber(cost)}`,
        `💰 Cash kamu: 🪙${formatNumber(wallet?.cash ?? 0)}`,
        canAfford > 0 ? `\nBisa heal *${canAfford} HP* dengan cash yang ada.` : '',
      ].join('\n'))
    }

    walletRepo.addCash(ctx.sender, -cost)
    statsRepo.addHp(ctx.sender, missing)

    await ctx.reply([
      `❤️ *Full Heal!*`,
      `HP dipulihkan ke *${stats.max_hp}/${stats.max_hp}*`,
      `🪙 -${formatNumber(cost)} cash`,
    ].join('\n'))
  },
}
