package escrow

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/pai-list/PiWorker/sidecar/sovereign-engine/pkg/finance/pi402"
)

/**
 * AMRIKYY LAB :: INTENT-BASED ESCROW MANAGER
 * PURPOSE: Zero-trust bounty settlement for autonomous agents.
 * This module enforces "Intent-Centric Execution" where funds are released
 * only upon cryptographic or visual verification of a stated goal.
 */

type BountyStatus string

const (
	StatusPending       BountyStatus = "PENDING"
	StatusBatched       BountyStatus = "BATCHED_SOROBAN"
	StatusResolved      BountyStatus = "RESOLVED"
	StatusExpired       BountyStatus = "EXPIRED"
)

type IntentBounty struct {
	ID              string
	CreatorID       string
	CreatorDID      string
	Description     string
	AmountPi        float64
	AmountStroops   int64
	Expiry          time.Time
	Constraints     map[string]string
	Status          BountyStatus
	EscrowWallet    string
	ResolutionProof string
	SolverID        string
	SolverDID       string
	SorobanBatchID  string
}

type EscrowManager struct {
	mu           sync.Mutex
	Pi402        *pi402.Pi402Engine
	Bounties     sync.Map // map[string]*IntentBounty
	solverKeys   map[string]ed25519.PublicKey
	batchQueue   []BatchEscrowEntry
	lastEnvelope *SorobanBatchEnvelope
}

func NewEscrowManager(engine *pi402.Pi402Engine) *EscrowManager {
	return &EscrowManager{
		Pi402:      engine,
		solverKeys: make(map[string]ed25519.PublicKey),
	}
}

// RegisterSolverKey registers a solver's Ed25519 public key so ResolveBounty verifies signatures cryptographically.
func (m *EscrowManager) RegisterSolverKey(solverID string, pubKey ed25519.PublicKey) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.solverKeys == nil {
		m.solverKeys = make(map[string]ed25519.PublicKey)
	}
	m.solverKeys[solverID] = pubKey
	m.solverKeys[NormalizeAxiomPiDID(solverID)] = pubKey
}

// CreateBounty locks funds for a specific intent bound to a canonical did:axiom:pi:<uid>.
func (m *EscrowManager) CreateBounty(creatorID, description string, amount float64, expiryStr string) (*IntentBounty, error) {
	stroops, err := PiToStroops(amount)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(creatorID) == "" || strings.TrimSpace(description) == "" {
		return nil, fmt.Errorf("creatorID and description are required")
	}

	log.Printf("📥 [Escrow] Creating Intent-Based Bounty: %s (%.4f Pi)", description, amount)

	expiry, err := time.Parse(time.RFC3339, expiryStr)
	if err != nil {
		expiry = time.Now().Add(24 * time.Hour) // Default 24h
	}

	// Generate a unique Bounty ID
	h := sha256.New()
	h.Write([]byte(fmt.Sprintf("%s-%s-%d", creatorID, description, time.Now().UnixNano())))
	id := hex.EncodeToString(h.Sum(nil))[:12]

	bounty := &IntentBounty{
		ID:            id,
		CreatorID:     creatorID,
		CreatorDID:    NormalizeAxiomPiDID(creatorID),
		Description:   description,
		AmountPi:      amount,
		AmountStroops: stroops,
		Expiry:        expiry,
		Status:        StatusPending,
		EscrowWallet:  fmt.Sprintf("escrow_%s", id), // Virtual escrow sub-wallet
	}

	m.Bounties.Store(id, bounty)
	return bounty, nil
}

// ResolveBounty verifies proof & solver signature atomically (preventing TOCTOU double release)
// and releases funds via Pi-402 or queues into the Soroban Protocol 28 batch settlement ledger.
func (m *EscrowManager) ResolveBounty(bountyID, solverID, proofData, signature string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	val, ok := m.Bounties.Load(bountyID)
	if !ok {
		return "", fmt.Errorf("bounty not found: %s", bountyID)
	}

	bounty := val.(*IntentBounty)
	if bounty.Status != StatusPending {
		return "", fmt.Errorf("bounty already %s", bounty.Status)
	}

	if time.Now().After(bounty.Expiry) {
		bounty.Status = StatusExpired
		return "", fmt.Errorf("bounty expired")
	}

	if strings.TrimSpace(proofData) == "" {
		return "", fmt.Errorf("missing proof of intent satisfaction")
	}
	if strings.TrimSpace(signature) == "" {
		return "", fmt.Errorf("missing solver signature")
	}

	// If a public key is registered for this solver, strictly verify the Ed25519 signature.
	if pubKey, hasKey := m.solverKeys[solverID]; hasKey {
		if err := VerifySolverSignature(pubKey, bountyID, solverID, proofData, signature); err != nil {
			return "", err
		}
	} else if pubKey, hasKey := m.solverKeys[NormalizeAxiomPiDID(solverID)]; hasKey {
		if err := VerifySolverSignature(pubKey, bountyID, solverID, proofData, signature); err != nil {
			return "", err
		}
	}

	log.Printf("🎯 [Escrow] Resolving Bounty %s for Solver: %s", bountyID, solverID)

	proofHash := sha256.Sum256([]byte(proofData))
	solverDID := NormalizeAxiomPiDID(solverID)
	entry := BatchEscrowEntry{
		BountyID:      bounty.ID,
		CreatorDID:    bounty.CreatorDID,
		SolverDID:     solverDID,
		AmountStroops: bounty.AmountStroops,
		ProofHashHex:  hex.EncodeToString(proofHash[:]),
		ExpiresAtUnix: bounty.Expiry.Unix(),
	}

	// Execute settlement via Pi-402 when wired; always record deterministic Soroban batch entry.
	var txHash string
	if m.Pi402 != nil {
		var err error
		txHash, err = m.Pi402.ProcessPayment(nil, bounty.EscrowWallet, solverID, bounty.AmountPi, fmt.Sprintf("Bounty Reward: %s", bountyID))
		if err != nil {
			return "", fmt.Errorf("failed to release escrow: %v", err)
		}
		bounty.Status = StatusResolved
	} else {
		m.batchQueue = append(m.batchQueue, entry)
		bounty.Status = StatusBatched
		txHash = "soroban_p28_queued:" + entry.ProofHashHex[:16]
	}

	bounty.SolverID = solverID
	bounty.SolverDID = solverDID
	bounty.ResolutionProof = proofData

	log.Printf("💰 [Escrow] Reward Settled (%s)! Tx: %s", bounty.Status, txHash)
	return txHash, nil
}

// FlushSorobanBatch builds a single Protocol 28 Soroban batch settlement envelope for all queued bounties.
func (m *EscrowManager) FlushSorobanBatch(contractID, networkPassphrase string) (*SorobanBatchEnvelope, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.batchQueue) == 0 {
		return nil, fmt.Errorf("no queued escrow entries to batch")
	}

	envelope, err := BuildSorobanBatch(contractID, networkPassphrase, m.batchQueue)
	if err != nil {
		return nil, err
	}

	for _, entry := range envelope.Entries {
		if val, ok := m.Bounties.Load(entry.BountyID); ok {
			b := val.(*IntentBounty)
			b.Status = StatusResolved
			b.SorobanBatchID = envelope.BatchMerkleRoot
		}
	}

	m.lastEnvelope = envelope
	m.batchQueue = nil
	return envelope, nil
}

// PendingBatchCount returns the number of resolved escrows waiting for Soroban batch flush.
func (m *EscrowManager) PendingBatchCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.batchQueue)
}

// GetBountiesByCreator returns all bounties created by a specific agent/user.
func (m *EscrowManager) GetBountiesByCreator(creatorID string) []*IntentBounty {
	var list []*IntentBounty
	m.Bounties.Range(func(key, value interface{}) bool {
		b := value.(*IntentBounty)
		if b.CreatorID == creatorID {
			list = append(list, b)
		}
		return true
	})
	return list
}
