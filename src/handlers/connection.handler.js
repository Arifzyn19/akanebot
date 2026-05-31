import fs from 'fs'

import {
  DisconnectReason,
} from 'baileys'

import { Boom } from '@hapi/boom'

import { logger } from '../utils/logger.js'
import config from '../config/index.js'

import {
  MAX_RECONNECT_RETRIES,
  RECONNECT_INTERVAL_MS,
} from '../config/constants.js'

let retries = 0
let reconnectTimeout = null
let everConnected = false

export async function onConnectionUpdate(
  update,
  restart,
  sock
) {
  const {
    connection,
    lastDisconnect,
    receivedPendingNotifications,
    qr,
  } = update

  // flush pending notif
  if (
    receivedPendingNotifications &&
    !sock.authState.creds?.myAppStateKeyId
  ) {
    sock.ev.flush()
  }

  // QR
  if (!config.pairingNumber && qr) {
    logger.info('📱 QR Code ready')
  }

  // status
  if (connection) {
    logger.info(
      `🔄 Connection: ${connection}`
    )
  }

  // open
  if (connection === 'open') {
    retries = 0
    everConnected = true

    if (reconnectTimeout) {
      clearTimeout(reconnectTimeout)
      reconnectTimeout = null
    }

    logger.info(
      '✅ WhatsApp Connected'
    )

    if (!fs.existsSync('./temp')) {
      fs.mkdirSync('./temp')
    }

    return
  }

  // close
  if (connection === 'close') {
    const reason =
      new Boom(
        lastDisconnect?.error
      )?.output?.statusCode

    const statusCode =
      lastDisconnect?.error?.output
        ?.statusCode || reason || 0

    logger.warn(
      {
        statusCode,
        reason:
          resolveReason(statusCode),
      },
      '🔌 Connection closed'
    )

    switch (statusCode) {
      // timeout
      case DisconnectReason.connectionClosed:
      case DisconnectReason.connectionLost:
      case DisconnectReason.timedOut:
      case 408:
      case 503: {
        logger.warn(
          '⚠️ Connection lost, reconnecting...'
        )

        return reconnect(restart)
      }

      // restart
      case DisconnectReason.restartRequired:
      case 428:
      case 515: {
        logger.info(
          '♻️ Restart required'
        )

        return restart()
      }

      // logout
      case DisconnectReason.loggedOut:
      case 401: {
        // pairing expired
        if (!everConnected) {
          logger.warn(
            '⚠️ Pairing expired, retrying...'
          )

          return setTimeout(
            restart,
            2000
          )
        }

        logger.error(
          '🚫 Session logged out'
        )

        try {
          fs.rmSync(
            config.sessionPath,
            {
              recursive: true,
              force: true,
            }
          )

          logger.info(
            '🗑️ Session deleted'
          )
        } catch {}

        process.exit(1)
      }

      // banned
      case DisconnectReason.badSession:
      case DisconnectReason.forbidden:
      case 403: {
        logger.error(
          '🚫 WhatsApp banned / forbidden'
        )

        try {
          fs.rmSync(
            config.sessionPath,
            {
              recursive: true,
              force: true,
            }
          )
        } catch {}

        process.exit(1)
      }

      // multi device mismatch
      case DisconnectReason.multideviceMismatch:
      case 405: {
        logger.error(
          '⚠️ Multi-device mismatch'
        )

        try {
          fs.rmSync(
            config.sessionPath,
            {
              recursive: true,
              force: true,
            }
          )
        } catch {}

        process.exit(1)
      }

      // unknown
      default: {
        logger.warn(
          `Unknown disconnect: ${statusCode}`
        )

        return reconnect(restart)
      }
    }
  }
}

async function reconnect(restart) {
  if (
    retries >=
    MAX_RECONNECT_RETRIES
  ) {
    logger.fatal(
      '❌ Max reconnect reached'
    )

    process.exit(1)
  }

  retries++

  const delayMs =
    RECONNECT_INTERVAL_MS *
    retries

  logger.info(
    `🔄 Reconnecting in ${delayMs}ms (${retries}/${MAX_RECONNECT_RETRIES})`
  )

  if (reconnectTimeout) {
    clearTimeout(reconnectTimeout)
  }

  reconnectTimeout = setTimeout(
    async () => {
      await restart()
    },
    delayMs
  )
}

function resolveReason(code) {
  const entry = Object.entries(
    DisconnectReason
  ).find(([, value]) =>
    value === code
  )

  return entry?.[0] ?? 'Unknown'
}