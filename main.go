package main

import (
	"log"
	"os"
)

var (
	logger = log.New(os.Stdout, "logger", log.Lshortfile)
)

type Participant interface {
	Prepare(txID string) error
	Commit(txID string)
	Rollback(txID string)
}

type Coordinator struct {
	participants []Participant
}

func (c *Coordinator) Execute(txID string) error {
	// Phase 1 prepare
	for _, p := range c.participants {
		if err := p.Prepare(txID); err != nil {
			// Someone voted No
			for _, p := range c.participants {
				p.Rollback(txID)
			}
		}
	}

	for _, p := range c.participants {
		p.Commit(txID)
	}

	return nil
}

type Client struct {
	name     string
	prepared map[string]bool
}

func (c *Client) log(txID string, action string) {
	logger.Printf("Client name = %s is %s for transaction = %s", c.name, action, txID)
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

func main() {
	bankA := &Client{
		prepared: make(map[string]bool),
		name:     "BankA",
	}

	bankB := &Client{
		prepared: make(map[string]bool),
		name:     "BankB",
	}

	coordinator := Coordinator{
		participants: []Participant{
			bankA,
			bankB,
		},
	}

	coordinator.Execute("tx123")
}
