import Database    from 'better-sqlite3'
import { proto }   from 'baileys'
import { ensureDir } from 'fs-extra'
import { resolve, dirname } from 'path'
import { logger }  from '../../utils/logger.js'
import config      from '../../config/index.js'

/**
 * SQLite-backed Auth State
 *
 * Production replacement untuk useMultiFileAuthState.
 *
 * WHY ini lebih baik:
 *  - useMultiFileAuthState tulis satu file JSON per key → IO-heavy
 *  - Ini: semua key dalam satu DB file, pakai prepared statements
 *  - Atomic writes via transaction → tidak corrupt kalau crash di tengah
 *  - Bisa dipakai multi-session (tiap session punya row sendiri di DB)
 *
 * Key types yang disupport (semua yang dibutuhkan Baileys v7):
 *  pre-key, session, sender-key, app-state-sync-key,
 *  app-state-sync-version, sender-key-memory,
 *  lid-mapping, device-list, tctoken
 */

const AUTH_DB_PATH = resolve(config.dbPath?.replace('.db', '_auth.db') ?? './data/akanebot_auth.db')

export async function useSQLiteAuthState(sessionId = 'default') {
  await ensureDir(dirname(AUTH_DB_PATH))

  const db = new Database(AUTH_DB_PATH)
  db.pragma('journal_mode = WAL')
  db.pragma('foreign_keys = ON')
  db.pragma('synchronous = NORMAL')

  // Buat tabel kalau belum ada
  db.exec(`
    CREATE TABLE IF NOT EXISTS auth_creds (
      session_id TEXT NOT NULL,
      key        TEXT NOT NULL,
      value      TEXT NOT NULL,
      PRIMARY KEY (session_id, key)
    );

    CREATE TABLE IF NOT EXISTS auth_keys (
      session_id TEXT    NOT NULL,
      type       TEXT    NOT NULL,
      id         TEXT    NOT NULL,
      value      TEXT    NOT NULL,
      PRIMARY KEY (session_id, type, id)
    );
  `)

  // ─── Prepared statements ─────────────────────────────────────────────────
  const getCred   = db.prepare(`SELECT value FROM auth_creds WHERE session_id = ? AND key = ?`)
  const setCred   = db.prepare(`INSERT INTO auth_creds (session_id, key, value) VALUES (?, ?, ?) ON CONFLICT DO UPDATE SET value = excluded.value`)
  const delCred   = db.prepare(`DELETE FROM auth_creds WHERE session_id = ? AND key = ?`)

  const getKey    = db.prepare(`SELECT value FROM auth_keys WHERE session_id = ? AND type = ? AND id = ?`)
  const setKey    = db.prepare(`INSERT INTO auth_keys (session_id, type, id, value) VALUES (?, ?, ?, ?) ON CONFLICT DO UPDATE SET value = excluded.value`)
  const delKeys   = db.prepare(`DELETE FROM auth_keys WHERE session_id = ? AND type = ? AND id = ?`)
  const delByType = db.prepare(`DELETE FROM auth_keys WHERE session_id = ? AND type = ?`)

  // ─── Creds helper ────────────────────────────────────────────────────────
  function getCreds() {
    const row = getCred.get(sessionId, 'creds')
    if (!row) return null
    try { return JSON.parse(row.value) } catch { return null }
  }

  // ─── Initiate default creds (sama seperti Baileys default) ───────────────
  const { default: makeWASocket } = await import('baileys')

  // Ambil initAuthCreds dari baileys
  const { initAuthCreds, BufferJSON } = await import('baileys')

  let creds = getCreds()
  if (!creds) {
    creds = initAuthCreds()
    setCred.run(sessionId, 'creds', JSON.stringify(creds, BufferJSON.replacer))
    logger.info({ sessionId }, '[Auth] New session created')
  } else {
    logger.debug({ sessionId }, '[Auth] Session loaded from DB')
  }

  // ─── Keys store ─────────────────────────────────────────────────────────
  const keys = {
    get: async (type, ids) => {
      const data = {}
      for (const id of ids) {
        const row = getKey.get(sessionId, type, id)
        if (row) {
          try {
            let val = JSON.parse(row.value, BufferJSON.reviver)
            // Baileys expects proto objects for session keys
            if (type === 'app-state-sync-key' && val) {
              val = proto.Message.AppStateSyncKeyData.fromObject(val)
            }
            data[id] = val
          } catch { /* ignore */ }
        }
      }
      return data
    },

    set: async (data) => {
      const upsertMany = db.transaction((entries) => {
        for (const { type, id, value } of entries) {
          if (value) {
            setKey.run(sessionId, type, id, JSON.stringify(value, BufferJSON.replacer))
          } else {
            delKeys.run(sessionId, type, id)
          }
        }
      })

      const entries = []
      for (const [type, ids] of Object.entries(data)) {
        for (const [id, value] of Object.entries(ids ?? {})) {
          entries.push({ type, id, value })
        }
      }
      upsertMany(entries)
    },
  }

  // ─── saveCreds ──────────────────────────────────────────────────────────
  const saveCreds = () => {
    setCred.run(sessionId, 'creds', JSON.stringify(creds, BufferJSON.replacer))
  }

  // ─── clearSession helper ─────────────────────────────────────────────────
  const clearSession = db.transaction(() => {
    db.prepare(`DELETE FROM auth_creds WHERE session_id = ?`).run(sessionId)
    db.prepare(`DELETE FROM auth_keys  WHERE session_id = ?`).run(sessionId)
    logger.warn({ sessionId }, '[Auth] Session cleared')
  })

  logger.info({ sessionId, path: AUTH_DB_PATH }, '[Auth] SQLite auth state ready')

  return {
    state: { creds, keys },
    saveCreds,
    clearSession,
  }
}
