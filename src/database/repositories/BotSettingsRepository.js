import { db }          from '../index.js'
import { lazyPrepare } from '../lazy.js'

/**
 * BotSettings Repository
 *
 * Key-value store untuk semua setting bot yang bisa diubah owner
 * tanpa restart. Setiap key punya default fallback.
 *
 * Keys yang tersedia:
 *   bot_name        → nama bot (default dari .env)
 *   bot_prefix      → prefix command (default dari .env)
 *   menu_url        → URL untuk link preview menu
 *   menu_title      → judul link preview menu
 *   menu_desc       → deskripsi link preview menu
 *   thumbnail_url   → URL gambar thumbnail menu (direct image URL)
 *   bot_status      → status bot: online | busy | dnd
 *   maintenance     → 0 | 1
 *   footer_text     → teks footer di menu
 */

// Default values kalau key belum di-set
const DEFAULTS = {
  bot_name:      null,   // fallback ke config.botName
  bot_prefix:    null,   // fallback ke config.prefix
  menu_url:      'https://github.com',
  menu_title:    'AkaneBot',
  menu_desc:     'WhatsApp Bot Framework',
  thumbnail_url: '',     // kosong = tidak pakai thumbnail
  bot_status:    'online',
  maintenance:   '0',
  footer_text:   '',
}

class BotSettingsRepository {
  _get    = lazyPrepare(`SELECT value FROM bot_settings WHERE key = ?`)
  _set    = lazyPrepare(`
    INSERT INTO bot_settings (key, value, updated_at)
      VALUES (@key, @value, unixepoch())
    ON CONFLICT(key) DO UPDATE SET
      value      = excluded.value,
      updated_at = unixepoch()
  `)
  _del    = lazyPrepare(`DELETE FROM bot_settings WHERE key = ?`)
  _all    = lazyPrepare(`SELECT key, value FROM bot_settings ORDER BY key`)

  /**
   * Ambil satu setting. Kalau belum ada, return default-nya.
   * @param {string} key
   * @returns {string|null}
   */
  get(key) {
    const row = this._get().get(key)
    return row?.value ?? DEFAULTS[key] ?? null
  }

  /**
   * Set satu setting.
   */
  set(key, value) {
    this._set().run({ key, value: String(value) })
  }

  /**
   * Hapus setting (kembali ke default).
   */
  reset(key) {
    this._del().run(key)
  }

  /**
   * Ambil semua settings yang sudah di-set.
   * @returns {{ key, value }[]}
   */
  getAll() {
    return this._all().all()
  }

  /**
   * Ambil semua settings dengan default ter-merge.
   * @returns {Record<string, string>}
   */
  getAllWithDefaults() {
    const rows   = this._all().all()
    const result = { ...DEFAULTS }
    for (const { key, value } of rows) {
      result[key] = value
    }
    return result
  }

  /**
   * Check apakah maintenance mode aktif.
   */
  isMaintenanceMode() {
    return this.get('maintenance') === '1'
  }

  /**
   * Shortcut: ambil setting yang paling sering dipakai sekaligus.
   */
  getMenuConfig() {
    return {
      url:          this.get('menu_url')      ?? 'https://github.com',
      title:        this.get('menu_title')    ?? 'AkaneBot',
      desc:         this.get('menu_desc')     ?? 'WhatsApp Bot',
      thumbnailUrl: this.get('thumbnail_url') ?? '',
      footerText:   this.get('footer_text')   ?? '',
    }
  }
}

export const botSettingsRepo = new BotSettingsRepository()
