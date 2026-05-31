import axios      from 'axios'
import { logger } from '../utils/logger.js'

/**
 * AI Service
 *
 * Multi-provider wrapper. Priority:
 *  1. OpenAI (OPENAI_API_KEY)
 *  2. Anthropic / Claude (ANTHROPIC_API_KEY)
 *  3. Groq (GROQ_API_KEY) — gratis, cepat
 *  4. Fallback: error informatif
 *
 * Tambahkan API key di .env sesuai provider yang dipakai.
 * Bot akan otomatis pilih provider yang tersedia.
 */

const SYSTEM_PROMPT = `Kamu adalah AkaneBot, asisten WhatsApp yang pintar dan ramah. 
Jawab dalam bahasa yang sama dengan pertanyaan user (Indonesia/English).
Jawaban singkat, padat, dan informatif. Maksimal 3 paragraf.`

export class AIService {
  constructor() {
    this._provider = this._detectProvider()
    if (this._provider) {
      logger.info(`[AI] Provider: ${this._provider}`)
    } else {
      logger.warn('[AI] Tidak ada API key AI yang dikonfigurasi.')
    }
  }

  _detectProvider() {
    if (process.env.OPENAI_API_KEY)    return 'openai'
    if (process.env.ANTHROPIC_API_KEY) return 'anthropic'
    if (process.env.GROQ_API_KEY)      return 'groq'
    return null
  }

  isAvailable() { return !!this._provider }

  /**
   * Chat dengan AI.
   * @param {string} prompt  User message
   * @param {Array}  history Conversation history [{ role, content }]
   * @returns {Promise<string>}
   */
  async chat(prompt, history = []) {
    if (!this._provider) throw new Error('Tidak ada API key AI. Tambahkan OPENAI_API_KEY / ANTHROPIC_API_KEY / GROQ_API_KEY di .env')

    switch (this._provider) {
      case 'openai':    return this._openai(prompt, history)
      case 'anthropic': return this._anthropic(prompt, history)
      case 'groq':      return this._groq(prompt, history)
    }
  }

  // ─── Providers ──────────────────────────────────────────────────────────────

  async _openai(prompt, history) {
    const { data } = await axios.post(
      'https://api.openai.com/v1/chat/completions',
      {
        model:    process.env.OPENAI_MODEL ?? 'gpt-4o-mini',
        messages: [
          { role: 'system', content: SYSTEM_PROMPT },
          ...history,
          { role: 'user',   content: prompt },
        ],
        max_tokens:  1000,
        temperature: 0.7,
      },
      {
        headers: {
          Authorization:  `Bearer ${process.env.OPENAI_API_KEY}`,
          'Content-Type': 'application/json',
        },
        timeout: 30_000,
      }
    )
    return data.choices?.[0]?.message?.content?.trim() ?? 'Tidak ada respons.'
  }

  async _anthropic(prompt, history) {
    const { data } = await axios.post(
      'https://api.anthropic.com/v1/messages',
      {
        model:      process.env.ANTHROPIC_MODEL ?? 'claude-haiku-4-5',
        max_tokens: 1000,
        system:     SYSTEM_PROMPT,
        messages:   [
          ...history,
          { role: 'user', content: prompt },
        ],
      },
      {
        headers: {
          'x-api-key':         process.env.ANTHROPIC_API_KEY,
          'anthropic-version': '2023-06-01',
          'Content-Type':      'application/json',
        },
        timeout: 30_000,
      }
    )
    return data.content?.[0]?.text?.trim() ?? 'Tidak ada respons.'
  }

  async _groq(prompt, history) {
    const { data } = await axios.post(
      'https://api.groq.com/openai/v1/chat/completions',
      {
        model:    process.env.GROQ_MODEL ?? 'llama-3.1-8b-instant',
        messages: [
          { role: 'system', content: SYSTEM_PROMPT },
          ...history,
          { role: 'user',   content: prompt },
        ],
        max_tokens:  1000,
        temperature: 0.7,
      },
      {
        headers: {
          Authorization:  `Bearer ${process.env.GROQ_API_KEY}`,
          'Content-Type': 'application/json',
        },
        timeout: 30_000,
      }
    )
    return data.choices?.[0]?.message?.content?.trim() ?? 'Tidak ada respons.'
  }
}

export const aiService = new AIService()
