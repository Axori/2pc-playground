package main

import (
	"fmt"
	"log"
	"os"
	"testing"
)

type TransactionState string

const (
	StateStarted    TransactionState = "STARTED"
	StatePrepared   TransactionState = "PREPARED"
	StateCommitted  TransactionState = "COMMITTED"
	StateRolledBack TransactionState = "ROLLED_BACK"
)

type Participant interface {
	Prepare(txID string) error
	Commit(txID string)
	Rollback(txID string)
}

type Coordinator struct {
	participants []Participant
	txStatus     map[string]TransactionState
	logger       *log.Logger
}

func NewCoordinator(participants []Participant) *Coordinator {
	return &Coordinator{
		participants: participants,
		txStatus:     make(map[string]TransactionState),
		logger:       log.New(os.Stdout, "Coordinator: ", log.Lshortfile),
	}
}

func (c *Coordinator) changeTxState(txID string, newState TransactionState) {
	c.txStatus[txID] = newState
	c.logger.Printf("Transaction = %s changed state to %s", txID, newState)
}

func (c *Coordinator) Execute(txID string) error {
	// Phase 1 prepare
	c.changeTxState(txID, StateStarted)
	for _, p := range c.participants {
		if err := p.Prepare(txID); err != nil {
			// Someone voted No
			for _, p := range c.participants {
				p.Rollback(txID)
			}

			c.changeTxState(txID, StateRolledBack)
			return err
		}
		c.changeTxState(txID, StatePrepared)
	}

	for _, p := range c.participants {
		p.Commit(txID)
	}
	c.changeTxState(txID, StateCommitted)

	return nil
}

func (c *Coordinator) GetTXState(txID string) TransactionState {
	return c.txStatus[txID]
}

type Client struct {
	prepared map[string]bool
	logger   *log.Logger
}

func NewClient(name string) Participant {
	return &Client{
		prepared: make(map[string]bool),
		logger:   log.New(os.Stdout, fmt.Sprintf("Client name = %s: ", name), log.Lshortfile),
	}
}

func (c *Client) log(txID string, action string) {
	c.logger.Printf("%s for transaction = %s", action, txID)
}

func (c *Client) Prepare(txID string) error {
	c.prepared[txID] = true
	c.log(txID, "PREPARE")
	return nil
}

func (c *Client) Rollback(txID string) {
	delete(c.prepared, txID)
	c.log(txID, "Rollback")
}

func (c *Client) Commit(txID string) {
	delete(c.prepared, txID)

	c.log(txID, "Commit")
}

func Test_transaction_committed(t *testing.T) {
	bankA := NewClient("BankA")
	bankB := NewClient("BankB")
	coordinator := NewCoordinator([]Participant{bankA, bankB})
	txID := "tx1"

	if err := coordinator.Execute(txID); err != nil {
		t.Fatalf("Execute(%q) returned unexpected error: %v", txID, err)
	}

	if got := coordinator.GetTXState(txID); got != StateCommitted {
		t.Errorf("GetTXState(%q) = %q, want %q", txID, got, StateCommitted)
	}
}

// --- 2PC protocol edge cases (TODO when I have more time) ------------------
// The happy path and a single No vote are handled. These are the real-world
// failure modes the current toy implementation ignores. None are coded yet.

// 1.    No vote on Prepare — handled for the in-process
//       case, but a real participant returns No because it genuinely cannot
//       commit (constraint violation, lock conflict). Coordinator must abort
//       and roll back everyone who already voted Yes. (Partly done.)

// 2.    participant doesn't answer Prepare — a node is
//       down or the network is partitioned, so Prepare never returns. Need a
//       timeout: no answer within the deadline counts as a No vote and the
//       coordinator aborts. Today Prepare blocks forever.

// 3.    Commit fails on a participant — once the
//       coordinator has decided COMMIT (all voted Yes), that decision is final.
//       A participant that errors or is unreachable during Commit cannot abort;
//       the coordinator must retry Commit until it succeeds. Commit currently
//       returns nothing and can't fail.

// 4.    Rollback fails on a participant
//       the abort decision is final, so a failed Rollback must be
//       retried until it succeeds, not given up on.

// 5.    coordinator crashes mid-protocol — if it dies
//       after collecting votes but before broadcasting the decision,
//       participants are left "in doubt" and blocked. Needs a durable log of
//       the decision so the coordinator can resume after restart. This is the
//       classic 2PC blocking problem.

// 6.    participant recovery — a participant that
//       crashed while prepared must, on restart, ASK the coordinator for the
//       outcome of any in-doubt transaction (commit or abort?) and apply it.
//       Requires durable state on the participant side too.

// 7.    idempotent Commit / Rollback — because the
//       coordinator retries on failure, the same Commit or Rollback message
//       can arrive more than once. Applying it twice must be a no-op.
