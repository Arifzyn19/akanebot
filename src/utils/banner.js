import config from "../config/index.js";

export function printBanner() {
  const version = "2.0.0";
  const line = "═".repeat(42);
  console.log(`
╔${line}╗
║         █████╗ ██╗  ██╗ █████╗ ███╗  ██╗███████╗       ║
║        ██╔══██╗██║ ██╔╝██╔══██╗████╗ ██║██╔════╝       ║
║        ███████║█████╔╝ ███████║██╔██╗██║█████╗         ║
║        ██╔══██║██╔═██╗ ██╔══██║██║╚████║██╔══╝         ║
║        ██║  ██║██║  ██╗██║  ██║██║ ╚███║███████╗       ║
║        ╚═╝  ╚═╝╚═╝  ╚═╝╚═╝  ╚═╝╚═╝  ╚══╝╚══════╝       ║
║                                                          ║
║        WhatsApp Bot Framework  v${version.padEnd(8)}              ║
║        Bot: ${config.botName.padEnd(32)}    ║
╚${line}╝
`);
}
