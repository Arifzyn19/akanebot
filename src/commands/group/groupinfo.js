import { groupRepo } from '../../database/repositories/index.js'
import { formatNumber } from '../../utils/format.js'

export default {
  name:        'groupinfo',
  aliases:     ['ginfo', 'infogroup', 'infogrup'],
  category:    'group',
  description: 'Info lengkap grup',
  cooldown:    10_000,
  groupOnly:   true,

  async execute(ctx) {
    const meta    = await ctx.sock.groupMetadata(ctx.jid)
    const setting = groupRepo.find(ctx.jid)

    const admins  = meta.participants.filter(p => p.admin).length
    const members = meta.participants.length
    const created = meta.creation
      ? new Date(meta.creation * 1000).toLocaleDateString('id-ID')
      : 'Tidak diketahui'

    await ctx.reply([
      `🏠 *${meta.subject}*`,
      ``,
      `👥 Member    : *${formatNumber(members)}*`,
      `🛡️  Admin     : *${formatNumber(admins)}*`,
      `📅 Dibuat    : ${created}`,
      meta.desc ? `📝 Deskripsi : ${meta.desc.slice(0, 100)}` : '',
      ``,
      `⚙️ *Setting Bot:*`,
      `  👋 Welcome  : ${setting?.welcome  ? '✅' : '❌'}`,
      `  🔗 Antilink : ${setting?.antilink ? '✅' : '❌'}`,
      `  🔞 NSFW     : ${setting?.nsfw     ? '✅' : '❌'}`,
      `  🔇 Mute     : ${setting?.mute     ? '✅' : '❌'}`,
    ].filter(Boolean).join('\n'))
  },
}
