import { useMultiFileAuthState } from 'baileys'
import { ensureDir }             from 'fs-extra'
import { logger }                from '../utils/logger.js'
import config                    from '../config/index.js'

/**
 * Auth State Manager
 *
 * Development : useMultiFileAuthState (default, mudah di-inspect)
 * Production  : useSQLiteAuthState    (set AUTH_BACKEND=sqlite di .env)
 *
 * SQLite auth lebih baik untuk production karena:
 *  - Single atomic file, tidak ada race condition
 *  - Tidak IO-heavy seperti file-per-key
 *  - Support multi-session dalam satu DB
 */
export async function useAuthState(sessionPath) {
  if (process.env.AUTH_BACKEND === 'sqlite') {
    const { useSQLiteAuthState } = await import('../database/auth/sqliteAuthState.js')
    return useSQLiteAuthState(process.env.SESSION_ID ?? 'default')
  }

  // Default: file-based (development)
  await ensureDir(sessionPath)
  logger.debug({ sessionPath }, 'Auth state: file-based (dev mode)')
  const { state, saveCreds } = await useMultiFileAuthState(sessionPath)
  return { state, saveCreds }
}
