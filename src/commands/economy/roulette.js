import { userRepo, walletRepo } from '../../database/repositories/index.js'
import { formatNumber }         from '../../utils/format.js'

// Roulette 0-36, warna sesuai roulette Eropa
const RED = [1,3,5,7,9,12,14,16,18,19,21,23,25,27,30,32,34,36]

function spinWheel() {
  return Math.floor(Math.random() * 37)  // 0-36
}

function resolve(bet, betType, number) {
  switch (betType) {
    case 'merah': case 'red':
      return RED.includes(number) ? 2 : 0
    case 'hitam': case 'black':
      return (!RED.includes(number) && number !== 0) ? 2 : 0
    case 'ganjil': case 'odd':
      return (number > 0 && number % 2 !== 0) ? 2 : 0
    case 'genap': case 'even':
      return (number > 0 && number % 2 === 0) ? 2 : 0
    case 'besar': case 'high':
      return (number >= 19) ? 2 : 0
    case 'kecil': case 'low':
      return (number > 0 && number <= 18) ? 2 : 0
    default: {
      // Bet angka langsung (0-36)
      const n = parseInt(betType)
      if (!isNaN(n) && n === number) return 36
      return 0
    }
  }
}

const COLOR_LABEL = (n) => {
  if (n === 0) return '🟢'
  return RED.includes(n) ? '🔴' : '⚫'
}

export default {
  name:        'roulette',
  aliases:     ['rolet', 'rl'],
  category:    'economy',
  description: 'Main roulette — taruh bet lalu putar',
  cooldown:    8_000,

  async execute(ctx) {
    userRepo.ensure(ctx.sender, { pushName: ctx.pushName })
    const wallet = walletRepo.find(ctx.sender)

    if (!ctx.args[0]) return ctx.reply([
      '🎡 *Roulette*',
      '',
      'Usage: `!rl <bet> <jumlah|all|half>`',
      '',
      '*Bet yang tersedia:*',
      '  `merah`/`hitam` → 2×',
      '  `ganjil`/`genap` → 2×',
      '  `besar`/`kecil` → 2×',
      '  `0`–`36` (angka) → 36×',
      '',
      '_Contoh: !rl merah 1000 | !rl 7 500_',
    ].join('\n'))

    const betType   = ctx.args[0].toLowerCase()
    const rawAmount = ctx.args[1]?.toLowerCase()

    if (!rawAmount) return ctx.reply('❌ Sertakan jumlah taruhan.')

    let amount
    if (rawAmount === 'all')       amount = wallet?.cash ?? 0
    else if (rawAmount === 'half') amount = Math.floor((wallet?.cash ?? 0) / 2)
    else                           amount = parseInt(rawAmount)

    if (!amount || amount <= 0)  return ctx.reply('❌ Jumlah tidak valid.')
    if (!wallet || wallet.cash < amount)
      return ctx.reply(`❌ Cash tidak cukup. Punya: 🪙${formatNumber(wallet?.cash ?? 0)}`)

    const number   = spinWheel()
    const mult     = resolve(null, betType, number)
    const gain     = mult > 0 ? amount * mult : 0
    const net      = gain - amount

    walletRepo.addCash(ctx.sender, net)
    const newWallet = walletRepo.find(ctx.sender)

    const colorEmoji = COLOR_LABEL(number)

    await ctx.reply([
      `🎡 *ROULETTE*`,
      ``,
      `${colorEmoji} Angka: *${number}*`,
      `🎯 Bet: *${betType}* | 🪙${formatNumber(amount)}`,
      ``,
      mult > 0
        ? `✅ *MENANG! ${mult}× = +🪙${formatNumber(gain)}*`
        : `❌ *KALAH! -🪙${formatNumber(amount)}*`,
      `💰 Cash: ${formatNumber(newWallet?.cash ?? 0)}`,
    ].join('\n'))
  },
}
