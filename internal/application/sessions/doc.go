// Package sessions owns the lifecycle of multiple WhatsApp device sessions.
//
// Identity model: a session ID is its device JID once paired. Before pairing
// the ID is "pending:<random>" and nothing is persisted: an unpaired device has
// no durable identity. Pairing success re-keys the session to the JID, which is
// the same key whatsmeow uses in its device store, so the mapping is deterministic
// across restarts.
//
// Concurrency model: one pump goroutine per session consumes adapter events and
// pairing updates; at most one connect attempt runs at a time (guarded by the
// session mutex). Manager methods never hold the manager lock during network I/O.
package sessions
