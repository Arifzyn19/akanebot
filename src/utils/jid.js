import {
  jidNormalizedUser,
  isJidGroup,
  isJidBroadcast,
  isJidStatusBroadcast,
} from "baileys";

/**
 * JID & LID Utilities (v7 compatible)
 *
 * v7 Breaking change:
 *  - `isJidUser()` REMOVED → replaced with `isPnUser()`
 *  - Both LIDs and PNs are JIDs, so "isJidUser" was semantically wrong
 *  - LID format: 12345678@lid
 *  - PN  format: 6281234567890@s.whatsapp.net
 *
 * Key rule from v7 docs:
 *  "Don't try to restore PN from LID — migrate to LIDs.
 *   PNs are way less reliable going forward."
 */

// ─── Type Checks ──────────────────────────────────────────────────────────────

export const normalizeJid = (jid) => (jid ? jidNormalizedUser(jid) : null);
export const isGroup = (jid) => !!jid && isJidGroup(jid);
export const isBroadcast = (jid) => !!jid && isJidBroadcast(jid);
export const isStatus = (jid) => !!jid && isJidStatusBroadcast(jid);

/** Phone Number JID: 6281234567890@s.whatsapp.net */
export const isPnUser = (jid) => !!jid && jid.endsWith("@s.whatsapp.net");

/** LID (Local Identifier): 12345678@lid */
export const isLidUser = (jid) => !!jid && jid.endsWith("@lid");

/**
 * Returns the "preferred" identifier as WhatsApp intends.
 * If it's a LID, use it. If it's a PN, use it. Don't mix.
 */
export const isValidSender = (jid) =>
  isPnUser(jid) || isLidUser(jid) || isGroup(jid);

// ─── Conversion Helpers ───────────────────────────────────────────────────────

/** '6281234567890' → '6281234567890@s.whatsapp.net' */
export const phoneToJid = (phone) =>
  `${phone.replace(/\D/g, "")}@s.whatsapp.net`;

/** '6281234567890@s.whatsapp.net' → '6281234567890' */
export const jidToPhone = (jid) => jid?.split("@")[0] ?? "";

/** '@mention' display string */
export const mentionText = (jid) => `@${jidToPhone(jid)}`;

// ─── LID ↔ PN Mapping Helpers ─────────────────────────────────────────────────

/**
 * Get LID for a phone number JID.
 * Uses Baileys' internal signalRepository.
 *
 * @param {import('baileys').WASocket} sock
 * @param {string} pnJid  e.g. '6281234567890@s.whatsapp.net'
 * @returns {Promise<string|null>}
 */
export async function getLidForPn(sock, pnJid) {
  try {
    return (await sock.signalRepository.lidMapping.getLIDForPN(pnJid)) ?? null;
  } catch {
    return null;
  }
}

/**
 * Get phone number JID from a LID.
 *
 * @param {import('baileys').WASocket} sock
 * @param {string} lid  e.g. '12345678@lid'
 * @returns {Promise<string|null>}
 */
export async function getPnForLid(sock, lid) {
  try {
    return (await sock.signalRepository.lidMapping.getPNForLID(lid)) ?? null;
  } catch {
    return null;
  }
}

/**
 * Resolve the "display" JID from either a LID or PN.
 * Returns the input unchanged — v7 says use whatever WA gives you.
 *
 * NOTE: Don't obsessively convert. Let WA decide which format to use.
 * Your DB should store BOTH lid and pn, indexed by whichever is available.
 */
export const resolveId = (jid) => jidNormalizedUser(jid);
