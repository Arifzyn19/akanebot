import { userRepo, walletRepo } from '../../database/repositories/index.js'
import { formatNumber }         from '../../utils/format.js'

export default {
  name:        'bank',
  aliases:     ['banking', 'tabungan'],
  category:    'economy',
  description: 'Kelola bank — deposit, withdraw, info',
  cooldown:    5_000,

  async execute(ctx) {
    userRepo.ensure(ctx.sender, { pushName: ctx.pushName })
    const sub    = ctx.args[0]?.toLowerCase()
    const amount = parseInt(ctx.args[1])

    // ── !bank (info) ──────────────────────────────────────────────────────────
    if (!sub || sub === 'info') {
      const w = walletRepo.find(ctx.sender)
      return ctx.reply([
        `🏦 *Bank AkaneBot*`,
        ``,
        `💰 Cash    : *🪙${formatNumber(w?.cash      ?? 0)}*`,
        `🏦 Tabungan: *🪙${formatNumber(w?.bank      ?? 0)}*`,
        `📊 Limit   : *🪙${formatNumber(w?.bank_limit ?? 10_000)}*`,
        `📈 Kosong  : *🪙${formatNumber((w?.bank_limit ?? 10_000) - (w?.bank ?? 0))}*`,
        ``,
        `_!bank deposit <jumlah>_`,
        `_!bank withdraw <jumlah>_`,
      ].join('\n'))
    }

    // ── !bank deposit ─────────────────────────────────────────────────────────
    if (sub === 'deposit' || sub === 'dep' || sub === 'simpen') {
      if (!amount || amount <= 0) return ctx.reply('Usage: `!bank deposit <jumlah>`')

      try {
        walletRepo.deposit(ctx.sender, amount)
        const w = walletRepo.find(ctx.sender)
        return ctx.reply([
          `🏦 *Deposit Berhasil!*`,
          `🪙 +${formatNumber(amount)} → bank`,
          `💰 Cash: ${formatNumber(w.cash)}`,
          `🏦 Bank: ${formatNumber(w.bank)} / ${formatNumber(w.bank_limit)}`,
        ].join('\n'))
      } catch (err) {
        return ctx.reply(`❌ ${err.message}`)
      }
    }

    // ── !bank withdraw ────────────────────────────────────────────────────────
    if (sub === 'withdraw' || sub === 'wd' || sub === 'tarik') {
      if (!amount || amount <= 0) return ctx.reply('Usage: `!bank withdraw <jumlah>`')

      try {
        walletRepo.withdraw(ctx.sender, amount)
        const w = walletRepo.find(ctx.sender)
        return ctx.reply([
          `💸 *Withdraw Berhasil!*`,
          `🪙 +${formatNumber(amount)} → cash`,
          `💰 Cash: ${formatNumber(w.cash)}`,
          `🏦 Bank: ${formatNumber(w.bank)} / ${formatNumber(w.bank_limit)}`,
        ].join('\n'))
      } catch (err) {
        return ctx.reply(`❌ ${err.message}`)
      }
    }

    await ctx.reply('Usage: `!bank` | `!bank deposit <jml>` | `!bank withdraw <jml>`')
  },
}
