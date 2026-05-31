import { userRepo, walletRepo } from '../../database/repositories/index.js'
import { formatNumber }         from '../../utils/format.js'

const CRIMES = [
  { name: 'Copet di pasar',       reward: [3000,  8000],  fine: [1000, 3000], rate: 0.55, emoji: '🖐️' },
  { name: 'Hack ATM',             reward: [8000,  20000], fine: [2000, 6000], rate: 0.40, emoji: '💻' },
  { name: 'Jual barang selundupan', reward: [5000, 15000], fine: [1500, 5000], rate: 0.50, emoji: '📦' },
  { name: 'Manipulasi saham',     reward: [10000, 30000], fine: [3000, 9000], rate: 0.35, emoji: '📈' },
  { name: 'Palsukan dokumen',     reward: [4000,  12000], fine: [1200, 4000], rate: 0.45, emoji: '📄' },
]

const SUCCESS_MSG = [
  'Aksi kamu berhasil! Kamu kabur dengan',
  'Tidak ada yang curiga. Kamu berhasil dapat',
  'Misi sukses! Hasilnya',
  'Kamu berhasil menghindari polisi dan dapat',
]

const FAIL_MSG = [
  'Kamu tertangkap! Denda',
  'Polisi memergokimu! Kamu harus bayar',
  'Rencana gagal total, kamu kena tilang',
  'Kamu kepergok, dan harus membayar denda',
]

export default {
  name:        'crime',
  aliases:     ['kriminal', 'criminal'],
  category:    'economy',
  description: 'Lakukan aksi kriminal — high risk high reward — cooldown 8 jam',
  cooldown:    8 * 60 * 60 * 1000,   // 8 jam

  async execute(ctx) {
    userRepo.ensure(ctx.sender, { pushName: ctx.pushName })

    const crime   = CRIMES[Math.floor(Math.random() * CRIMES.length)]
    const success = Math.random() < crime.rate

    if (success) {
      const [min, max] = crime.reward
      const earned     = Math.floor(min + Math.random() * (max - min))
      const msg        = SUCCESS_MSG[Math.floor(Math.random() * SUCCESS_MSG.length)]

      walletRepo.reward(ctx.sender, earned, 'crime')
      userRepo.addExp(ctx.sender, 40)

      await ctx.reply([
        `${crime.emoji} *${crime.name}*`,
        ``,
        `✅ ${msg} *🪙${formatNumber(earned)}*`,
        `⭐ +40 EXP`,
        ``,
        `_Peluang sukses: ${Math.round(crime.rate * 100)}%_`,
      ].join('\n'))

    } else {
      const [min, max] = crime.fine
      const fine       = Math.floor(min + Math.random() * (max - min))
      const msg        = FAIL_MSG[Math.floor(Math.random() * FAIL_MSG.length)]

      const wallet = walletRepo.find(ctx.sender)
      const actual = Math.min(fine, wallet?.cash ?? 0)
      if (actual > 0) walletRepo.addCash(ctx.sender, -actual)

      await ctx.reply([
        `${crime.emoji} *${crime.name}*`,
        ``,
        `❌ ${msg} *🪙${formatNumber(actual)}*`,
        ``,
        `_Peluang sukses: ${Math.round(crime.rate * 100)}%_`,
      ].join('\n'))
    }
  },
}
