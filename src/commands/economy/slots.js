import { userRepo, walletRepo } from '../../database/repositories/index.js'
import { formatNumber }         from '../../utils/format.js'

const SYMBOLS = ['🍒', '🍋', '🍊', '🍇', '⭐', '💎', '7️⃣']

// Multiplier per kombinasi
const PAYOUTS = {
  '7️⃣7️⃣7️⃣': 50,
  '💎💎💎': 20,
  '⭐⭐⭐': 10,
  '🍇🍇🍇': 7,
  '🍊🍊🍊': 5,
  '🍋🍋🍋': 4,
  '🍒🍒🍒': 3,
}

// Minimal 2 sama = 1.5×, semua beda = 0
function calcPayout(reels) {
  const key = reels.join('')
  if (PAYOUTS[key]) return PAYOUTS[key]
  if (reels[0] === reels[1] || reels[1] === reels[2] || reels[0] === reels[2]) return 1.5
  return 0
}

// Weight — simbol langka lebih jarang muncul
const WEIGHTED = [
  ...Array(12).fill('🍒'),
  ...Array(10).fill('🍋'),
  ...Array(8).fill('🍊'),
  ...Array(7).fill('🍇'),
  ...Array(5).fill('⭐'),
  ...Array(3).fill('💎'),
  ...Array(2).fill('7️⃣'),
]

export default {
  name:        'slots',
  aliases:     ['slot', 'mesin'],
  category:    'economy',
  description: 'Main slot machine',
  cooldown:    8_000,

  async execute(ctx) {
    userRepo.ensure(ctx.sender, { pushName: ctx.pushName })
    const wallet = walletRepo.find(ctx.sender)

    const rawAmount = ctx.args[0]?.toLowerCase()
    if (!rawAmount) return ctx.reply([
      '🎰 *Slot Machine*',
      '',
      'Usage: `!slots <jumlah|all|half>`',
      '',
      '*Payout:*',
      '  7️⃣7️⃣7️⃣ → 50×',
      '  💎💎💎 → 20×',
      '  ⭐⭐⭐ → 10×',
      '  Lainnya → 3×–7×',
      '  2 sama  → 1.5×',
    ].join('\n'))

    let amount
    if (rawAmount === 'all')  amount = wallet?.cash ?? 0
    else if (rawAmount === 'half') amount = Math.floor((wallet?.cash ?? 0) / 2)
    else amount = parseInt(rawAmount)

    if (!amount || amount <= 0)  return ctx.reply('❌ Jumlah tidak valid.')
    if (!wallet || wallet.cash < amount)
      return ctx.reply(`❌ Cash tidak cukup. Punya: 🪙${formatNumber(wallet?.cash ?? 0)}`)

    const reels = Array(3).fill(null).map(() => WEIGHTED[Math.floor(Math.random() * WEIGHTED.length)])
    const mult  = calcPayout(reels)
    const gain  = mult > 0 ? Math.floor(amount * mult) : 0
    const net   = gain - amount   // bisa negatif

    walletRepo.addCash(ctx.sender, net)
    const newWallet = walletRepo.find(ctx.sender)

    let result
    if (mult >= 20)  result = `🎊 *JACKPOT! ${mult}×!*`
    else if (mult > 1) result = `✅ Menang *${mult}×* = 🪙+${formatNumber(gain)}!`
    else if (mult === 1.5) result = `👌 2 sama, balik modal tipis`
    else result = `❌ Tidak ada yang cocok. -🪙${formatNumber(amount)}`

    await ctx.reply([
      `🎰 *SLOT MACHINE*`,
      `┌───────────────┐`,
      `│  ${reels.join('  ')}  │`,
      `└───────────────┘`,
      '',
      result,
      `💰 Cash: ${formatNumber(newWallet?.cash ?? 0)}`,
    ].join('\n'))
  },
}
