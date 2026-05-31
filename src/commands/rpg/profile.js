import { userRepo, walletRepo, statsRepo, inventoryRepo } from '../../database/repositories/index.js'
import { formatNumber } from '../../utils/format.js'

const RARITY_EMOJI = { common: '⬜', uncommon: '🟩', rare: '🟦', epic: '🟪', legendary: '🟨' }

const HP_BAR_LEN = 10
function hpBar(hp, maxHp) {
  const filled = Math.round((hp / maxHp) * HP_BAR_LEN)
  return '█'.repeat(filled) + '░'.repeat(HP_BAR_LEN - filled)
}

export default {
  name:        'profile',
  aliases:     ['profil', 'rpg', 'char', 'character'],
  category:    'rpg',
  description: 'Lihat profil RPG kamu',
  cooldown:    5_000,

  async execute(ctx) {
    const jid = ctx.mentions[0] ?? ctx.sender

    const user   = userRepo.ensure(jid, { pushName: ctx.pushName })
    const wallet = walletRepo.find(jid)
    const stats  = statsRepo.ensure(jid)
    const items  = inventoryRepo.getAll(jid)

    userRepo.checkPremiumExpiry(jid)

    const total      = (wallet?.cash ?? 0) + (wallet?.bank ?? 0)
    const expNeeded  = userRepo.expForLevel(user.level + 1)
    const expPct     = Math.round((user.exp / expNeeded) * 100)
    const winrate    = statsRepo.winrate(jid)

    const weapon = items.find(i => i.item_id === stats.weapon_id)
    const armor  = items.find(i => i.item_id === stats.armor_id)

    const premiumBadge = user.premium ? ' 👑' : ''

    const text = [
      `╔══ 👤 *${user.push_name || 'Unknown'}*${premiumBadge}`,
      `║`,
      `║  ⭐ Level  : *${user.level}*`,
      `║  📊 EXP    : ${user.exp} / ${expNeeded} (${expPct}%)`,
      `║`,
      `║  ❤️  HP    : ${hpBar(stats.hp, stats.max_hp)} ${stats.hp}/${stats.max_hp}`,
      `║  ⚔️  ATK   : *${stats.atk}*`,
      `║  🛡️  DEF   : *${stats.def}*`,
      `║  💨 SPD   : *${stats.spd}*`,
      `║`,
      `║  🗡️  Weapon: *${weapon?.name ?? 'Kosong'}*`,
      `║  🥋 Armor : *${armor?.name  ?? 'Kosong'}*`,
      `║`,
      `║  🪙 Cash  : *${formatNumber(wallet?.cash ?? 0)}*`,
      `║  🏦 Bank  : *${formatNumber(wallet?.bank ?? 0)}*`,
      `║  📦 Total : *${formatNumber(total)}*`,
      `║`,
      `║  🏆 W/L   : *${stats.win}W* / ${stats.loss}L (${winrate}%)`,
      `╚══════════════════`,
    ].join('\n')

    await ctx.reply(text)
  },
}
