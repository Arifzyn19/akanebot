import { userRepo, walletRepo } from '../../database/repositories/index.js'
import { formatNumber }         from '../../utils/format.js'

const TYPE_EMOJI = {
  transfer: '↔️',
  reward:   '🎁',
  work:     '💼',
  crime:    '🕵️',
  battle:   '⚔️',
  dungeon:  '👾',
  shop:     '🛒',
  default:  '📋',
}

export default {
  name:        'history',
  aliases:     ['riwayat', 'tx', 'transaksi'],
  category:    'economy',
  description: 'Riwayat 10 transaksi terakhir',
  cooldown:    10_000,

  async execute(ctx) {
    userRepo.ensure(ctx.sender, { pushName: ctx.pushName })

    const limit = parseInt(ctx.args[0]) || 10
    const capped = Math.min(limit, 20)
    const txs    = walletRepo.history(ctx.sender, capped)

    if (!txs.length) return ctx.reply('📋 Belum ada riwayat transaksi.')

    let text = `📋 *Riwayat Transaksi* (${txs.length})\n\n`

    for (const tx of txs) {
      const emoji    = TYPE_EMOJI[tx.type] ?? TYPE_EMOJI.default
      const isIncome = tx.to_jid === ctx.sender
      const sign     = isIncome ? '+' : '-'
      const color    = isIncome ? '🟢' : '🔴'
      const other    = isIncome
        ? (tx.from_jid === 'system' ? 'System' : `@${tx.from_jid?.split('@')[0]}`)
        : `@${tx.to_jid?.split('@')[0] ?? '?'}`

      const date = new Date(tx.created_at * 1000)
        .toLocaleString('id-ID', { timeZone: 'Asia/Jakarta', dateStyle: 'short', timeStyle: 'short' })

      text += `${color} ${emoji} *${sign}🪙${formatNumber(tx.amount)}*\n`
      text += `  ${tx.type} · ${other}\n`
      if (tx.note) text += `  _${tx.note}_\n`
      text += `  ${date}\n\n`
    }

    await ctx.reply(text.trimEnd())
  },
}
