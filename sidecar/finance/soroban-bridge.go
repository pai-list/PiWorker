package finance

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// SorobanProtocolVersion targets Protocol 28 grouped/batch smart-contract updates.
const SorobanProtocolVersion = 28

// SorobanContractDraft represents a race-free Soroban contract invocation draft.
type SorobanContractDraft struct {
	mu              sync.RWMutex
	ProtocolVersion int
	ContractID      string
	Function        string
	Args            []string
	BatchSize       int
	PreflightHash   string
	AgentSignature  string
	Status          string // DRAFT, PREFLIGHT_READY, SUBMITTED
	Timestamp       int64
}

// GetStatus returns the draft status safely under a read lock.
func (d *SorobanContractDraft) GetStatus() string {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.Status
}

// BatchSettlementItem represents one DID-bound payout inside a Protocol 28 batch contract call.
type BatchSettlementItem struct {
	AgentDID string
	AmountPi float64
	ProofHex string
}

// PreflightContract drafts a single Soroban contract invocation deterministically (race-free).
func PreflightContract(agentID string, amount float64, agentSig string) (*SorobanContractDraft, error) {
	if strings.TrimSpace(agentID) == "" || amount <= 0 {
		return nil, fmt.Errorf("agentID and positive amount are required")
	}
	return PreflightBatchContract([]BatchSettlementItem{
		{
			AgentDID: agentID,
			AmountPi: amount,
		},
	}, agentSig)
}

// PreflightBatchContract drafts an atomic Protocol 28 grouped Soroban settlement invocation.
func PreflightBatchContract(items []BatchSettlementItem, batchSig string) (*SorobanContractDraft, error) {
	if len(items) == 0 {
		return nil, fmt.Errorf("batch settlement requires at least one item")
	}
	now := time.Now().UTC().Unix()

	sorted := make([]BatchSettlementItem, len(items))
	copy(sorted, items)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].AgentDID < sorted[j].AgentDID
	})

	var builder strings.Builder
	args := make([]string, 0, len(sorted))
	for _, item := range sorted {
		if strings.TrimSpace(item.AgentDID) == "" || item.AmountPi <= 0 {
			return nil, fmt.Errorf("every batch item requires non-empty AgentDID and positive AmountPi")
		}
		entry := fmt.Sprintf("%s:%.7f:%s", item.AgentDID, item.AmountPi, item.ProofHex)
		args = append(args, entry)
		builder.WriteString(entry)
		builder.WriteByte('|')
	}

	hash := sha256.Sum256([]byte(builder.String()))
	preflightHash := hex.EncodeToString(hash[:])

	contractID := strings.TrimSpace(os.Getenv("SOROBAN_ESCROW_CONTRACT_ID"))
	status := "DRAFT"
	if contractID != "" && strings.TrimSpace(os.Getenv("SOROBAN_RPC_URL")) != "" {
		status = "PREFLIGHT_READY"
	} else if contractID == "" {
		contractID = "UNCONFIGURED_SOROBAN_CONTRACT"
	}

	fn := "settle_escrow_batch"
	if len(sorted) == 1 {
		fn = "disburse_bounty"
	}

	return &SorobanContractDraft{
		ProtocolVersion: SorobanProtocolVersion,
		ContractID:      contractID,
		Function:        fn,
		Args:            args,
		BatchSize:       len(sorted),
		PreflightHash:   preflightHash,
		AgentSignature:  batchSig,
		Status:          status,
		Timestamp:       now,
	}, nil
}

// GetBridgeStatus honestly reflects the configured Soroban RPC & contract readiness.
func GetBridgeStatus() string {
	rpcURL := strings.TrimSpace(os.Getenv("SOROBAN_RPC_URL"))
	contractID := strings.TrimSpace(os.Getenv("SOROBAN_ESCROW_CONTRACT_ID"))
	if rpcURL == "" || contractID == "" {
		return "UNCONFIGURED_DRY_RUN"
	}
	if strings.EqualFold(os.Getenv("STELLAR_NETWORK"), "mainnet") {
		return "CONFIGURED_MAINNET_PROTOCOL_28"
	}
	return "CONFIGURED_TESTNET_PROTOCOL_28"
}
