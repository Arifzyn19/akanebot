import { userRepo, walletRepo } from '../../database/repositories/index.js'
import { formatNumber }         from '../../utils/format.js'

const JOBS = [
  { name: 'Driver Ojol',      min: 800,  max: 2000,  exp: 15, emoji: '🛵' },
  { name: 'Kasir Minimarket', min: 600,  max: 1500,  exp: 12, emoji: '🏪' },
  { name: 'Barista',          min: 1000, max: 2500,  exp: 18, emoji: '☕' },
  { name: 'Kurir Paket',      min: 700,  max: 1800,  exp: 14, emoji: '📦' },
  { name: 'Content Creator',  min: 500,  max: 5000,  exp: 20, emoji: '📱' },
  { name: 'Freelancer IT',    min: 2000, max: 8000,  exp: 30, emoji: '💻' },
  { name: 'Guru Les',         min: 1500, max: 4000,  exp: 25, emoji: '📚' },
  { name: 'Tukang Bangunan',  min: 1200, max: 3000,  exp: 20, emoji: '🔨' },
]

const WORK_SCENARIOS = [
  'Kamu bekerja keras hari ini dan berhasil',
  'Shift kamu lumayan lancar, kamu mendapat',
  'Pelanggan puas dengan pekerjaanmu, bonus',
  'Kamu lembur malam ini dan dapat bayaran',
  'Proyek kamu selesai tepat waktu, kamu dibayar',
]

export default {
  name:        'work',
  aliases:     ['kerja', 'cariuang'],
  category:    'economy',
  description: 'Kerja untuk dapat cash — cooldown 4 jam',
  cooldown:    4 * 60 * 60 * 1000,   // 4 jam

  async execute(ctx) {
    userRepo.ensure(ctx.sender, { pushName: ctx.pushName })

    const job      = JOBS[Math.floor(Math.random() * JOBS.length)]
    const earned   = Math.floor(job.min + Math.random() * (job.max - job.min))
    const scenario = WORK_SCENARIOS[Math.floor(Math.random() * WORK_SCENARIOS.length)]

    walletRepo.reward(ctx.sender, earned, 'work')
    const { leveledUp, newLevel } = userRepo.addExp(ctx.sender, job.exp)

    let text = [
      `${job.emoji} *${job.name}*`,
      ``,
      `${scenario} *🪙${formatNumber(earned)}*`,
      `⭐ +${job.exp} EXP`,
    ].join('\n')

    if (leveledUp) text += `\n\n🎉 *LEVEL UP! Level ${newLevel}!*`

    await ctx.reply(text)
  },
}
