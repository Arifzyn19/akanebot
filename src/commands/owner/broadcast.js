import { broadcastService } from '../../services/broadcast.service.js'

export default {
  name:        'broadcast',
  aliases:     ['bc', 'announce'],
  category:    'owner',
  description: 'Kirim pesan ke semua grup aktif',
  cooldown:    0,
  ownerOnly:   true,

  async execute(ctx) {
    const sub = ctx.args[0]?.toLowerCase()
    const msg = sub === 'dm'
      ? ctx.rawArgs.slice(3).trim()
      : ctx.rawArgs.trim()

    if (!msg) return ctx.reply([
      '📣 *Broadcast*',
      '',
      'Usage:',
      '  `!bc <pesan>`      → kirim ke semua grup',
      '  `!bc dm <pesan>`   → kirim ke semua user (⚠️ hati-hati)',
    ].join('\n'))

    const isDM      = sub === 'dm'
    const content   = { text: `📢 *Broadcast*\n\n${msg}` }

    // Status message
    const statusMsg = await ctx.reply(`⏳ Memulai broadcast${isDM ? ' (DM)' : ''}...`)

    let lastUpdate = Date.now()

    const result = await (isDM
      ? broadcastService.toAllUsers(ctx.sock, content, {
          onProgress: async (sent, failed, total) => {
            // Update status setiap 10 pesan atau 5 detik
            if (sent + failed === total || (sent + failed) % 10 === 0 || Date.now() - lastUpdate > 5000) {
              lastUpdate = Date.now()
              await ctx.sock.sendMessage(ctx.jid, {
                text: `📣 Progress: ${sent + failed}/${total}\n✅ ${sent} | ❌ ${failed}`,
              }, { quoted: statusMsg }).catch(() => {})
            }
          },
        })
      : broadcastService.toAllGroups(ctx.sock, content, {
          onProgress: async (sent, failed, total) => {
            if (sent + failed === total || (sent + failed) % 5 === 0) {
              await ctx.sock.sendMessage(ctx.jid, {
                text: `📣 Progress: ${sent + failed}/${total}\n✅ ${sent} | ❌ ${failed}`,
              }, { quoted: statusMsg }).catch(() => {})
            }
          },
        })
    )

    await ctx.reply([
      `📣 *Broadcast Selesai!*`,
      `✅ Berhasil: *${result.sent}*`,
      result.failed > 0 ? `❌ Gagal   : *${result.failed}*` : '',
    ].filter(Boolean).join('\n'))
  },
}
