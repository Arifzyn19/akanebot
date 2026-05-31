/**
 * Command Registry
 *
 * Why a Map instead of a plain object?
 * - O(1) lookups, cleaner API (.get/.set/.has)
 * - No prototype pollution risk
 * - Built-in iteration support
 *
 * The registry stores both primary names AND aliases pointing
 * to the same command object. getAll() deduplicates via Set.
 */
class CommandRegistry {
  constructor() {
    /** @type {Map<string, object>} name/alias → command */
    this._commands = new Map();

    /** @type {Map<string, object[]>} category → command[] */
    this._categories = new Map();
  }

  /**
   * Register a command and all its aliases.
   * Throws if the command object is malformed.
   */
  register(command) {
    if (!command?.name || typeof command.execute !== "function") {
      throw new Error(
        `[Registry] Invalid command: must have "name" and "execute". Got: ${JSON.stringify(command)}`,
      );
    }

    this._commands.set(command.name.toLowerCase(), command);

    for (const alias of command.aliases ?? []) {
      this._commands.set(alias.toLowerCase(), command);
    }

    const cat = command.category ?? "general";
    if (!this._categories.has(cat)) this._categories.set(cat, []);

    const list = this._categories.get(cat);
    if (!list.find((c) => c.name === command.name)) list.push(command);
  }

  /** Lookup by name or alias */
  get(name) {
    return this._commands.get(name.toLowerCase());
  }

  has(name) {
    return this._commands.has(name.toLowerCase());
  }

  getByCategory(category) {
    return this._categories.get(category) ?? [];
  }

  getCategories() {
    return [...this._categories.keys()];
  }

  /** Unique commands (no alias duplicates) */
  getAll() {
    return [...new Set(this._commands.values())];
  }

  count() {
    return this.getAll().length;
  }

  /** Remove a command and all its aliases from the registry */
  unregister(name) {
    const cmd = this.get(name);
    if (!cmd) return;

    this._commands.delete(cmd.name.toLowerCase());
    for (const alias of cmd.aliases ?? [])
      this._commands.delete(alias.toLowerCase());

    const cat = this._categories.get(cmd.category);
    if (cat) {
      this._categories.set(
        cmd.category,
        cat.filter((c) => c.name !== cmd.name),
      );
    }
  }
}

// Singleton — one registry for the entire process
export const registry = new CommandRegistry();
