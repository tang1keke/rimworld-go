// SPDX-License-Identifier: GPL-3.0-only

package behavior

// CallbackTransaction is an optional lifecycle for a live adapter whose
// proposal has speculative side effects outside the Registry's state bytes.
// BeginCallback precedes one actual provider invocation; FinishCallback runs
// exactly once through the existing proposal gate, including empty proposals
// and errors. On acceptance the adapter must validate its own staging, invoke
// the supplied atomic native submit once, and publish only if it succeeds.
// On rejection it must abort staging and MUST NOT invoke submit. No command
// validation, permission, event delivery or scheduler authority is delegated.
// submit is synchronous and nonreentrant; it may only enqueue a proposal.
type CallbackTransaction interface {
	BeginCallback() error
	FinishCallback(accepted bool, submit func() error) error
}

func beginCallback(p any) error {
	if tx, ok := p.(CallbackTransaction); ok {
		return tx.BeginCallback()
	}
	return nil
}
