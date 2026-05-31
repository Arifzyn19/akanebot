export default {
  name:        'tagall',
  aliases:     ['tagmembers', 'alltag', 'panggil'],
  category:    'group',
  description: 'Tag semua member grup',
  cooldown:    30_000,
  groupOnly:   true,
  adminOnly:   true,

  async execute(ctx) {
    const meta    = await ctx.sock.groupMetadata(ctx.jid)
    const members = meta.participants.map(p => p.id)
    const msg     = ctx.rawArgs || '📢 Perhatian semua member!'

    const mentions = members
    const text     = `${msg}\n\n` + members.map(m => `@${m.split('@')[0]}`).join(' ')

    // Split kalau member > 50 (batas aman WA per pesan)
    const chunks = []
    for (let i = 0; i < members.length; i += 50) {
      chunks.push(members.slice(i, i + 50))
    }

    for (const chunk of chunks) {
      const chunkText = chunks.length > 1 || chunks[0] !== chunk
        ? chunk.map(m => `@${m.split('@')[0]}`).join(' ')
        : text

      await ctx.sock.sendMessage(ctx.jid, {
        text:     chunks.indexOf(chunk) === 0 ? text : chunkText,
        mentions: chunk,
      })
    }
  },
}
