import { bannedCheck }     from './bannedCheck.js'
import { globalRateLimit } from './globalRateLimit.js'
import { cooldown }        from './cooldown.js'
import { ownerOnly }       from './ownerOnly.js'
import { premiumOnly }     from './premiumOnly.js'
import { groupOnly }       from './groupOnly.js'
import { privateOnly }     from './privateOnly.js'
import { adminOnly }       from './adminOnly.js'

/**
 * Middleware Pipeline
 *
 * Urutan (dari paling cepat ke paling lambat):
 *  1. bannedCheck     — silent drop, O(1) DB read
 *  2. globalRateLimit — in-memory counter, O(1)
 *  3. cooldown        — DB read per command
 *  4. ownerOnly       — array.includes(), O(n) kecil
 *  5. premiumOnly     — DB read
 *  6. groupOnly       — flag check
 *  7. privateOnly     — flag check
 *  8. adminOnly       — fetch group metadata (paling mahal, terakhir)
 */
const PIPELINE = [
  bannedCheck,
  globalRateLimit,
  cooldown,
  ownerOnly,
  premiumOnly,
  groupOnly,
  privateOnly,
  adminOnly,
]

export async function runMiddleware(ctx, command) {
  for (const mw of PIPELINE) {
    if (await mw(ctx, command) === false) return false
  }
  return true
}
