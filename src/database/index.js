import Database from "better-sqlite3";
import { existsSync, mkdirSync } from "fs";
import { resolve, dirname } from "path";
import { logger } from "../utils/logger.js";
import config from "../config/index.js";

/**
 * Database Connection (better-sqlite3)
 *
 * WHY better-sqlite3?
 *  - Synchronous API = zero async overhead untuk RPG ops (balance, inventory, dll)
 *  - Paling cepat di antara semua SQLite bindings untuk Node.js
 *  - Single file .db → backup semudah copy file
 *  - WAL mode = read concurrency tanpa lock
 *
 * Pattern yang dipakai: Repository
 *  - Setiap entity punya repo sendiri (UserRepository, WalletRepository, dst)
 *  - Command tidak pernah nulis SQL langsung
 *  - Gampang swap ke PostgreSQL nanti — cukup ganti repo implementasinya
 */

const DB_PATH = resolve(config.dbPath || "./data/akanebot.db");

// Pastikan folder ada
const dbDir = dirname(DB_PATH);
if (!existsSync(dbDir)) mkdirSync(dbDir, { recursive: true });

// Singleton connection
export const db = new Database(DB_PATH, {
  // verbose: logger.trace.bind(logger),  // Uncomment untuk debug query
});

/**
 * Konfigurasi pragmas — dijalankan sekali saat startup.
 *
 * WAL mode   : Write-Ahead Logging — reads tidak blocking writes
 * foreign_keys: Enforce relasi antar tabel
 * journal_mode WAL + synchronous NORMAL = sweet spot antara safety & speed
 */
export function configureDatabase() {
  db.pragma("journal_mode = WAL");
  db.pragma("foreign_keys = ON");
  db.pragma("synchronous = NORMAL");
  db.pragma("cache_size = -32000"); // 32MB cache
  db.pragma("temp_store = MEMORY");

  logger.info({ path: DB_PATH }, "🗄️  Database connected");
}
