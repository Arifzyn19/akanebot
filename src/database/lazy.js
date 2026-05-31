import { db } from "./index.js";

/**
 * Lazy Prepared Statement Helper
 *
 * WHY:
 * better-sqlite3 melempar error kalau db.prepare() dipanggil
 * sebelum tabel ada (constructor Repository jalan saat import,
 * sebelum setupDatabase() → createSchema() dijalankan).
 *
 * Dengan lazyPrepare, statement baru di-compile saat method
 * pertama kali dipanggil — dijamin tabel sudah ada saat itu.
 *
 * Usage:
 *   class MyRepo {
 *     _findById = lazyPrepare('SELECT * FROM users WHERE jid = ?')
 *
 *     find(jid) { return this._findById().get(jid) }
 *   }
 */
export function lazyPrepare(sql) {
  let stmt = null;
  return () => {
    if (!stmt) stmt = db.prepare(sql);
    return stmt;
  };
}
