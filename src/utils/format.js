/**
 * Formatting Utilities
 * Pure functions, no side effects, no external deps.
 */

/**
 * Format milliseconds into human-readable duration
 * e.g. 90000 → "1m 30s"
 */
export function formatDuration(ms) {
  const totalSecs = Math.floor(ms / 1000);
  const h = Math.floor(totalSecs / 3600);
  const m = Math.floor((totalSecs % 3600) / 60);
  const s = totalSecs % 60;

  if (h > 0) return `${h}h ${m}m ${s}s`;
  if (m > 0) return `${m}m ${s}s`;
  return `${s}s`;
}

/**
 * Format bytes to human-readable file size
 * e.g. 1048576 → "1.00 MB"
 */
export function formatBytes(bytes, decimals = 2) {
  if (bytes === 0) return "0 B";
  const k = 1024;
  const sizes = ["B", "KB", "MB", "GB", "TB"];
  const i = Math.floor(Math.log(bytes) / Math.log(k));
  return `${(bytes / Math.pow(k, i)).toFixed(decimals)} ${sizes[i]}`;
}

/**
 * Format a number with thousands separators
 * e.g. 1000000 → "1,000,000"
 */
export function formatNumber(n) {
  return new Intl.NumberFormat().format(n);
}

/**
 * Capitalize first letter of each word
 */
export function titleCase(str) {
  return str.replace(
    /\w\S*/g,
    (txt) => txt.charAt(0).toUpperCase() + txt.slice(1).toLowerCase(),
  );
}

/**
 * Truncate string with ellipsis
 */
export function truncate(str, maxLen = 100) {
  return str.length > maxLen ? str.slice(0, maxLen - 3) + "..." : str;
}

/**
 * Sleep/delay helper
 */
export const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
