// Package netdisco provides a context-aware client for Netdisco 2.117002.
// Use [New] to construct a reusable [Client] for each identity and tenant.
// Timestamps retain the server's text. Queue and import acknowledgements
// cannot confirm worker completion. Reconcile [ErrWriteUnconfirmed] with
// remote state before submitting again.
package netdisco
