import { aiService } from '../../services/ai.service.js'
import NodeCache      from 'node-cache'

// Per-user conversation history (in-memory, reset kalau bot restart)
// Key: sender JID, Value: [{ role, content }]
const historyCache = new NodeCache({ stdTTL: 30 * 60, useClones: false }) // 30 menit

const MAX_HISTORY = 10  // Simpan max 10 pesan terakhir per user

export default {
  name:        'ai',
  aliases:     ['chat', 'gpt', 'claude', 'tanya'],
  category:    'utility',
  description: 'Chat dengan AI — context-aware',
  cooldown:    5_000,

  async execute(ctx) {
    if (!aiService.isAvailable()) {
      return ctx.reply([
        '🤖 *AI Chat tidak aktif*',
        '',
        'Tambahkan salah satu API key di `.env`:',
        '  `OPENAI_API_KEY=sk-...`',
        '  `ANTHROPIC_API_KEY=sk-ant-...`',
        '  `GROQ_API_KEY=gsk_...` _(gratis)_',
      ].join('\n'))
    }

    const sub = ctx.args[0]?.toLowerCase()

    // !ai reset — hapus history conversation
    if (sub === 'reset' || sub === 'clear' || sub === 'baru') {
      historyCache.del(ctx.sender)
      return ctx.reply('🔄 Conversation history direset.')
    }

    const prompt = ctx.rawArgs.trim()
    if (!prompt) {
      return ctx.reply([
        '🤖 *AI Chat*',
        '',
        'Usage: `!ai <pertanyaan>`',
        '       `!ai reset` — hapus history',
        '',
        '_Conversation context diingat selama 30 menit_',
      ].join('\n'))
    }

    await ctx.react('🤔')
    await ctx.typing()

    try {
      // Ambil history conversation user ini
      const history = historyCache.get(ctx.sender) ?? []

      const response = await aiService.chat(prompt, history)

      // Update history
      const newHistory = [
        ...history,
        { role: 'user',      content: prompt   },
        { role: 'assistant', content: response },
      ]

      // Trim history kalau sudah lebih dari MAX_HISTORY pesan
      if (newHistory.length > MAX_HISTORY * 2) {
        newHistory.splice(0, 2)  // Hapus pesan paling lama (1 turn = 2 messages)
      }

      historyCache.set(ctx.sender, newHistory)

      await ctx.reply(`🤖 ${response}`)

    } catch (err) {
      await ctx.react('❌')
      await ctx.reply(`❌ AI error: ${err.message}`)
    }
  },
}
