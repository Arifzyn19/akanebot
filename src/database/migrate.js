/**
 * Migration runner
 * Jalankan: npm run db:migrate
 *
 * Cukup panggil setupDatabase() — dia akan:
 *  1. Buka koneksi + apply WAL pragmas
 *  2. CREATE TABLE IF NOT EXISTS semua tabel
 *  3. Create indexes
 *
 * Idempotent — aman dijalankan berkali-kali.
 */
import { setupDatabase } from "./setup.js";
import { logger } from "../utils/logger.js";

await setupDatabase();
logger.info("✅ Migration selesai");
