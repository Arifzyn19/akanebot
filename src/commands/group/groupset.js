import { groupRepo } from '../../database/repositories/index.js'

export default {
  name:        'groupset',
  aliases:     ['gset', 'setgrup'],
  category:    'group',
  description: 'Atur setting grup',
  cooldown:    5_000,
  groupOnly:   true,
  adminOnly:   true,

  async execute(ctx) {
    const sub = ctx.args[0]?.toLowerCase()
    const val = ctx.args[1]?.toLowerCase()

    const group = groupRepo.ensure(ctx.jid, ctx.msg.raw?.pushName ?? '')

    const TOGGLES = {
      welcome:  'welcome',
      antilink: 'antilink',
      nsfw:     'nsfw',
      mute:     'mute',
    }

    if (!sub) {
      return ctx.reply([
        `⚙️ *Setting Grup*`,
        ``,
        `👋 Welcome  : ${group.welcome  ? '✅' : '❌'}`,
        `🔗 Antilink : ${group.antilink ? '✅' : '❌'}`,
        `🔞 NSFW     : ${group.nsfw     ? '✅' : '❌'}`,
        `🔇 Mute     : ${group.mute     ? '✅' : '❌'}`,
        ``,
        `Usage: \`!gset <setting> on/off\``,
        `Settings: welcome | antilink | nsfw | mute`,
      ].join('\n'))
    }

    if (!TOGGLES[sub])
      return ctx.reply(`❌ Setting tidak dikenal. Pilihan: ${Object.keys(TOGGLES).join(', ')}`)

    if (!['on', 'off'].includes(val))
      return ctx.reply('Usage: `!gset <setting> on/off`')

    groupRepo.update(ctx.jid, { [sub]: val === 'on' ? 1 : 0 })
    await ctx.reply(`✅ *${sub}* sekarang *${val.toUpperCase()}*`)
  },
}
