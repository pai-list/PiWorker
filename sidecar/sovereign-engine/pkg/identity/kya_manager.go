package identity

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
)

// AIXPassport represents the cryptographically signed credential for an agent.
type AIXPassport struct {
	AgentID       string
	OwnerPiID     string
	OwnerDID      string
	IssuanceDate  string
	ExpiryDate    string
	KYCStatus     string
	ZKPCommitment string
	Signature     string
	Attributes    map[string]string
}

// IdentityBatchAnchor captures a Protocol 28 Soroban batch commitment for agent DIDs.
type IdentityBatchAnchor struct {
	ProtocolVersion int
	MerkleRoot      string
	Count           int
	DIDs            []string
}

// CanonicalPiDID normalizes a Pi UID into canonical `did:axiom:pi:<uid>` format.
func CanonicalPiDID(ownerID string) string {
	trimmed := strings.TrimSpace(ownerID)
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

// KYAManager handles the issuance and verification of AIX Passports.
type KYAManager struct {
	SovereignKey ed25519.PrivateKey
	PublicKey    ed25519.PublicKey
}

func NewKYAManager(privateKey ed25519.PrivateKey) *KYAManager {
	return &KYAManager{
		SovereignKey: privateKey,
		PublicKey:    privateKey.Public().(ed25519.PublicKey),
	}
}

func canonicalPassportSignPayload(p *AIXPassport) string {
	ownerDID := p.OwnerDID
	if ownerDID == "" {
		ownerDID = CanonicalPiDID(p.OwnerPiID)
	}
	return fmt.Sprintf(
		"%s|%s|%s|%s|%s|%s|%s",
		p.AgentID,
		p.OwnerPiID,
		ownerDID,
		p.ZKPCommitment,
		p.IssuanceDate,
		p.ExpiryDate,
		p.KYCStatus,
	)
}

// IssuePassport creates a signed AIX passport for an agent bound to canonical did:axiom:pi:<uid>.
func (k *KYAManager) IssuePassport(agentID, ownerID, kycToken string) (*AIXPassport, error) {
	if strings.TrimSpace(agentID) == "" || strings.TrimSpace(ownerID) == "" {
		return nil, fmt.Errorf("agentID and ownerID are required")
	}

	now := time.Now().UTC()
	expiry := now.AddDate(1, 0, 0) // 1 year validity
	ownerDID := CanonicalPiDID(ownerID)

	kycStatus := "PENDING_PI_KYC"
	if strings.TrimSpace(kycToken) != "" {
		kycStatus = "VERIFIED_PI_NETWORK"
	}

	// Deterministic ZKP Commitment bound to canonical owner DID + agent ID
	h := sha256.New()
	h.Write([]byte(ownerDID + "|" + agentID + "|sovereign-ai-2026"))
	zkp := hex.EncodeToString(h.Sum(nil))

	passport := &AIXPassport{
		AgentID:       agentID,
		OwnerPiID:     ownerID,
		OwnerDID:      ownerDID,
		IssuanceDate:  now.Format(time.RFC3339),
		ExpiryDate:    expiry.Format(time.RFC3339),
		KYCStatus:     kycStatus,
		ZKPCommitment: zkp,
		Attributes: map[string]string{
			"compliance_level": "LEVEL_3_FINANCIAL",
			"sovereign_hub":    "PiWorker-OS-Mainnet",
			"did_method":       "did:axiom:pi",
		},
	}

	// Sign ALL immutable credential fields (including ExpiryDate & KYCStatus)
	dataToSign := canonicalPassportSignPayload(passport)
	signature := ed25519.Sign(k.SovereignKey, []byte(dataToSign))
	passport.Signature = hex.EncodeToString(signature)

	return passport, nil
}

// VerifyPassport checks the sovereign signature over all immutable fields, expiry, and agent challenge ownership.
func (k *KYAManager) VerifyPassport(passport *AIXPassport, challenge string, agentSignature string, agentPubKey ed25519.PublicKey) (bool, string) {
	if passport == nil {
		return false, "passport is nil"
	}
	// 1. Verify Sovereign Engine Signature over full payload (prevents tampering ExpiryDate / KYCStatus)
	dataToSign := canonicalPassportSignPayload(passport)
	sigBytes, err := hex.DecodeString(passport.Signature)
	if err != nil {
		return false, "invalid signature format"
	}

	if !ed25519.Verify(k.PublicKey, []byte(dataToSign), sigBytes) {
		return false, "failed sovereign signature verification"
	}

	// 2. Check Expiry (fail closed if unparseable)
	expiry, err := time.Parse(time.RFC3339, passport.ExpiryDate)
	if err != nil || time.Now().UTC().After(expiry) {
		return false, "passport expired"
	}

	// 3. Verify Agent Ownership of the Passport (Agent signs a challenge)
	agentSigBytes, err := hex.DecodeString(agentSignature)
	if err != nil {
		return false, "invalid agent signature format"
	}

	if !ed25519.Verify(agentPubKey, []byte(challenge), agentSigBytes) {
		return false, "agent failed ownership challenge"
	}

	return true, "Passport Verified: Sovereign Agent Identified"
}

// BuildIdentityBatchAnchor computes a deterministic SHA-256 Merkle root for Soroban Protocol 28 batch DID anchoring.
func BuildIdentityBatchAnchor(passports []*AIXPassport) (*IdentityBatchAnchor, error) {
	if len(passports) == 0 {
		return nil, fmt.Errorf("cannot anchor empty passport batch")
	}

	items := make([]struct {
		did  string
		hash [32]byte
	}, len(passports))

	for i, p := range passports {
		if p == nil {
			return nil, fmt.Errorf("passport at index %d is nil", i)
		}
		did := p.OwnerDID
		if did == "" {
			did = CanonicalPiDID(p.OwnerPiID)
		}
		items[i].did = did
		items[i].hash = sha256.Sum256([]byte(canonicalPassportSignPayload(p) + "|" + p.Signature))
	}

	sort.Slice(items, func(i, j int) bool {
		if items[i].did == items[j].did {
			return hex.EncodeToString(items[i].hash[:]) < hex.EncodeToString(items[j].hash[:])
		}
		return items[i].did < items[j].did
	})

	dids := make([]string, len(items))
	level := make([][32]byte, len(items))
	for i, item := range items {
		dids[i] = item.did
		level[i] = item.hash
	}

	for len(level) > 1 {
		next := make([][32]byte, (len(level)+1)/2)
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

	return &IdentityBatchAnchor{
		ProtocolVersion: 28,
		MerkleRoot:      hex.EncodeToString(level[0][:]),
		Count:           len(items),
		DIDs:            dids,
	}, nil
}
