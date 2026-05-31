import { configureDatabase } from "./index.js";
import { createSchema } from "./schema.js";
import { logger } from "../utils/logger.js";

/**
 * Database Setup — dipanggil sekali di bootstrap (app.js)
 *
 * Flow:
 *  1. configureDatabase() → apply pragmas, buka koneksi
 *  2. createSchema()      → CREATE TABLE IF NOT EXISTS semua tabel
 *
 * Tidak perlu migration runner yang kompleks untuk SQLite —
 * cukup tambahkan tabel/kolom baru di schema.js dan jalankan ulang.
 * Kalau perlu migration yang lebih serius, gunakan package `db-migrate` atau `knex`.
 */
export async function setupDatabase() {
  try {
    configureDatabase();
    createSchema();
    logger.info("🗄️  Database ready");
  } catch (err) {
    logger.fatal({ err }, "Failed to initialize database");
    throw err;
  }
}
