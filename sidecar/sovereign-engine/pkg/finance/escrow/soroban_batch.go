package escrow

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	// SorobanProtocolVersion targets Pi / Stellar Protocol 28 grouped/batch smart contract updates.
	SorobanProtocolVersion = 28
	// StroopsPerPi matches Stellar's 7-decimal stroop base unit (1 PI = 10,000,000 stroops).
	StroopsPerPi = 10_000_000
	// BaseFeeStroops is Stellar's canonical 100-stroop per-operation fee floor.
	BaseFeeStroops = 100
	// MaxBatchEscrowEntries bounds single Soroban contract invocation footprint safely.
	MaxBatchEscrowEntries = 50
)

var (
	axiomPiDIDPattern   = regexp.MustCompile(`^did:axiom:pi:[A-Za-z0-9_-]{3,128}$`)
	sorobanContractRe   = regexp.MustCompile(`^C[A-Z2-7]{55}$`)
)

// NormalizeAxiomPiDID ensures a Pi UID or DID is stored in canonical `did:axiom:pi:<uid>` form.
func NormalizeAxiomPiDID(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "did:axiom:pi:") {
		return trimmed
	}
	if strings.HasPrefix(trimmed, "pi:") {
		return "did:axiom:pi:" + strings.TrimPrefix(trimmed, "pi:")
	}
	if strings.HasPrefix(trimmed, "did:") {
		return trimmed
	}
	return "did:axiom:pi:" + trimmed
}

// IsValidAxiomPiDID validates the canonical `did:axiom:pi:<uid>` DID format.
func IsValidAxiomPiDID(did string) bool {
	return axiomPiDIDPattern.MatchString(did)
}

// IsValidSorobanContractID validates a Stellar StrKey C-address contract identifier.
func IsValidSorobanContractID(contractID string) bool {
	return sorobanContractRe.MatchString(contractID)
}

// PiToStroops converts a PI amount to integer stroops safely.
func PiToStroops(amountPi float64) (int64, error) {
	if math.IsNaN(amountPi) || math.IsInf(amountPi, 0) || amountPi <= 0 {
		return 0, fmt.Errorf("invalid escrow amount: %v", amountPi)
	}
	stroops := int64(math.Round(amountPi * StroopsPerPi))
	if stroops <= 0 {
		return 0, fmt.Errorf("escrow amount below 1 stroop minimum: %v", amountPi)
	}
	return stroops, nil
}

// BatchEscrowEntry represents one resolved escrow obligation queued for Soroban Protocol 28 batch settlement.
type BatchEscrowEntry struct {
	BountyID      string `json:"bounty_id"`
	CreatorDID    string `json:"creator_did"`
	SolverDID     string `json:"solver_did"`
	AmountStroops int64  `json:"amount_stroops"`
	ProofHashHex  string `json:"proof_hash_hex"`
	ExpiresAtUnix int64  `json:"expires_at_unix"`
}

// SorobanBatchEnvelope captures a deterministic Protocol 28 `settle_escrow_batch` invocation payload.
type SorobanBatchEnvelope struct {
	ProtocolVersion        int                `json:"protocol_version"`
	ContractID             string             `json:"contract_id"`
	NetworkPassphrase      string             `json:"network_passphrase"`
	Function               string             `json:"function"`
	BatchMerkleRoot        string             `json:"batch_merkle_root"`
	EntryCount             int                `json:"entry_count"`
	TotalAmountStroops     int64              `json:"total_amount_stroops"`
	EstimatedBaseFeeStroop int64              `json:"estimated_base_fee_stroops"`
	SavingsVsSingleMemos   float64            `json:"savings_vs_single_memos_pct"`
	CreatedAtUnix          int64              `json:"created_at_unix"`
	Entries                []BatchEscrowEntry `json:"entries"`
}

// ComputeBatchMerkleRoot computes a deterministic SHA-256 Merkle root over sorted escrow entries.
func ComputeBatchMerkleRoot(entries []BatchEscrowEntry) string {
	if len(entries) == 0 {
		return ""
	}
	sorted := make([]BatchEscrowEntry, len(entries))
	copy(sorted, entries)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].BountyID < sorted[j].BountyID
	})

	leaves := make([][32]byte, len(sorted))
	for i, e := range sorted {
		canonical := fmt.Sprintf(
			"v28|%s|%s|%s|%d|%s|%d",
			e.BountyID,
			e.CreatorDID,
			e.SolverDID,
			e.AmountStroops,
			e.ProofHashHex,
			e.ExpiresAtUnix,
		)
		leaves[i] = sha256.Sum256([]byte(canonical))
	}

	level := leaves
	for len(level) > 1 {
		nextLen := (len(level) + 1) / 2
		next := make([][32]byte, nextLen)
		for i := 0; i < len(level); i += 2 {
			left := level[i]
			right := left
			if i+1 < len(level) {
				right = level[i+1]
			}
			var combined [64]byte
			copy(combined[:32], left[:])
			copy(combined[32:], right[:])
			next[i/2] = sha256.Sum256(combined[:])
		}
		level = next
	}
	return hex.EncodeToString(level[0][:])
}

// VerifySolverSignature checks an Ed25519 hex signature over canonical bounty resolution payload.
func VerifySolverSignature(pubKey ed25519.PublicKey, bountyID, solverID, proofData, sigHex string) error {
	if len(pubKey) != ed25519.PublicKeySize {
		return fmt.Errorf("invalid solver ed25519 public key length")
	}
	sigBytes, err := hex.DecodeString(strings.TrimSpace(sigHex))
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return fmt.Errorf("invalid solver signature encoding")
	}
	payload := fmt.Sprintf("%s|%s|%s", bountyID, solverID, proofData)
	if !ed25519.Verify(pubKey, []byte(payload), sigBytes) {
		return fmt.Errorf("solver ed25519 signature verification failed")
	}
	return nil
}

// BuildSorobanBatch constructs an atomic Protocol 28 batch settlement envelope from entries.
func BuildSorobanBatch(contractID, networkPassphrase string, entries []BatchEscrowEntry) (*SorobanBatchEnvelope, error) {
	if len(entries) == 0 {
		return nil, fmt.Errorf("cannot build soroban batch with zero entries")
	}
	if len(entries) > MaxBatchEscrowEntries {
		return nil, fmt.Errorf("batch size %d exceeds protocol safety limit %d", len(entries), MaxBatchEscrowEntries)
	}
	resolvedContract := strings.TrimSpace(contractID)
	if resolvedContract == "" {
		resolvedContract = strings.TrimSpace(os.Getenv("SOROBAN_ESCROW_CONTRACT_ID"))
	}
	if resolvedContract != "" && !IsValidSorobanContractID(resolvedContract) {
		return nil, fmt.Errorf("invalid soroban contract id: %s", resolvedContract)
	}

	resolvedPassphrase := strings.TrimSpace(networkPassphrase)
	if resolvedPassphrase == "" {
		if strings.EqualFold(os.Getenv("STELLAR_NETWORK"), "mainnet") {
			resolvedPassphrase = "Public Global Stellar Network ; September 2015"
		} else {
			resolvedPassphrase = "Test SDF Network ; September 2015"
		}
	}

	var totalStroops int64
	sorted := make([]BatchEscrowEntry, len(entries))
	copy(sorted, entries)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].BountyID < sorted[j].BountyID
	})
	for _, e := range sorted {
		if e.AmountStroops <= 0 {
			return nil, fmt.Errorf("entry %s has non-positive stroop amount", e.BountyID)
		}
		totalStroops += e.AmountStroops
	}

	// One batched Soroban invocation amortizes N individual base-fee transactions into 1 envelope.
	singleMemoCost := float64(len(sorted) * BaseFeeStroops)
	batchedCost := float64(BaseFeeStroops)
	savingsPct := 0.0
	if len(sorted) > 1 && singleMemoCost > 0 {
		savingsPct = math.Round(((singleMemoCost-batchedCost)/singleMemoCost)*10000) / 100
	}

	return &SorobanBatchEnvelope{
		ProtocolVersion:        SorobanProtocolVersion,
		ContractID:             resolvedContract,
		NetworkPassphrase:      resolvedPassphrase,
		Function:               "settle_escrow_batch",
		BatchMerkleRoot:        ComputeBatchMerkleRoot(sorted),
		EntryCount:             len(sorted),
		TotalAmountStroops:     totalStroops,
		EstimatedBaseFeeStroop: BaseFeeStroops,
		SavingsVsSingleMemos:   savingsPct,
		CreatedAtUnix:          time.Now().Unix(),
		Entries:                sorted,
	}, nil
}

// SorobanRPCResponse captures the JSON-RPC 2.0 response from Soroban RPC `sendTransaction`.
type SorobanRPCResponse struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Result  *struct {
		Hash   string `json:"hash"`
		Status string `json:"status"`
		Ledger int64  `json:"latestLedger"`
	} `json:"result,omitempty"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// SubmitSignedBatchXDR sends a signed Soroban batch transaction XDR to a Soroban RPC node.
// Fails closed if rpcURL or signedXDR is empty or if the RPC returns an error.
func SubmitSignedBatchXDR(ctx context.Context, rpcURL, signedXDR string, client *http.Client) (*SorobanRPCResponse, error) {
	resolvedURL := strings.TrimSpace(rpcURL)
	if resolvedURL == "" {
		resolvedURL = strings.TrimSpace(os.Getenv("SOROBAN_RPC_URL"))
	}
	if resolvedURL == "" || (!strings.HasPrefix(resolvedURL, "https://") && !strings.HasPrefix(resolvedURL, "http://127.0.0.1") && !strings.HasPrefix(resolvedURL, "http://localhost")) {
		return nil, fmt.Errorf("SOROBAN_RPC_URL is missing or not a valid HTTPS endpoint")
	}
	if strings.TrimSpace(signedXDR) == "" {
		return nil, fmt.Errorf("signedXDR is required for Soroban RPC submission")
	}

	reqBody := map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "sendTransaction",
		"params": map[string]string{
			"transaction": signedXDR,
		},
	}
	raw, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	httpClient := client
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, resolvedURL, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("soroban rpc request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("soroban rpc returned HTTP %d", resp.StatusCode)
	}

	var rpcResp SorobanRPCResponse
	if err := json.NewDecoder(resp.Body).Decode(&rpcResp); err != nil {
		return nil, fmt.Errorf("failed to decode soroban rpc response: %w", err)
	}
	if rpcResp.Error != nil {
		return nil, fmt.Errorf("soroban rpc error %d: %s", rpcResp.Error.Code, rpcResp.Error.Message)
	}
	return &rpcResp, nil
}
