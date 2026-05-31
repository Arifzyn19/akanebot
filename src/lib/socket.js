import makeWASocket, {
  fetchLatestBaileysVersion,
  makeCacheableSignalKeyStore,
  Browsers,
  delay,
} from "baileys";

import NodeCache from "node-cache";

import { useAuthState } from "./auth.js";
import { bindEvents } from "../events/index.js";
import { logger } from "../utils/logger.js";
import config from "../config/index.js";
import { GROUP_CACHE_TTL_MS } from "../config/constants.js";

const groupCache = new NodeCache({
  stdTTL: GROUP_CACHE_TTL_MS / 1000,
  checkperiod: 120,
  useClones: false,
});

const msgStore = new Map()

let pairingAsked = false;

export function storeMessage(msg) {
  if (!msg?.key?.id) return
  msgStore.set(msg.key.id, msg.message)

  // Batas cache — jaga memory, simpan max 500 pesan terakhir
  if (msgStore.size > 500) {
    const firstKey = msgStore.keys().next().value
    msgStore.delete(firstKey)
  }
}

export async function createSocket() {
  const { state, saveCreds } = await useAuthState(config.sessionPath);

  const { version } = await fetchLatestBaileysVersion();

  logger.debug({ version: version.join(".") }, "WA version");

  const sock = makeWASocket({
    version,

    printQRInTerminal: !config.pairingNumber,

    auth: {
      creds: state.creds,
      keys: makeCacheableSignalKeyStore(
        state.keys,
        logger.child({
          name: "signal",
          level: "silent",
        }),
      ),
    },

    logger: logger.child({
      name: "baileys",
      level: "silent",
    }),

    browser: Browsers.ubuntu("Chrome"),

    markOnlineOnConnect: false,
    syncFullHistory: false,

    connectTimeoutMs: 60_000,
    defaultQueryTimeoutMs: 60_000,
    keepAliveIntervalMs: 10_000,

    generateHighQualityLinkPreview: true,
 
    getMessage: async (key) => {
      const stored = msgStore.get(key.id)
      if (stored) return stored
      return undefined
    },

    cachedGroupMetadata: async (jid) => groupCache.get(jid) ?? undefined,
  });
  
  sock._saveCreds = saveCreds;

  if (config.pairingNumber && !sock.authState.creds.registered) {
    let phoneNumber = config.pairingNumber.replace(/[^0-9]/g, "");
    setTimeout(async () => {
      const code =
        (await sock.requestPairingCode(config.pairingNumber))
          ?.match(/.{1,4}/g)
          ?.join("-") || "";
      logger.info("\nYour Pairing Code: " + code);
    }, 3000);
  }
  
  
  bindEvents(sock, createSocket);

  sock.ev.on("groups.update", (updates) => {
    for (const update of updates) {
      const cached = groupCache.get(update.id);

      if (cached) {
        groupCache.set(update.id, {
          ...cached,
          ...update,
        });
      }
    }
  });

  const groupMetadata = sock.groupMetadata.bind(sock);

  sock.groupMetadata = async (jid) => {
    const metadata = await groupMetadata(jid);

    groupCache.set(jid, metadata);

    return metadata;
  };
  
  return sock;
}
