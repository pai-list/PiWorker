package identity

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"testing"
)

func TestKYAManager_SignsAllImmutableFieldsAndBatchesDIDs(t *testing.T) {
	_, sovPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	agentPub, agentPriv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	kya := NewKYAManager(sovPriv)
	p, err := kya.IssuePassport("agent-001", "uid_alice_99", "verified-token")
	if err != nil {
		t.Fatalf("IssuePassport failed: %v", err)
	}
	if p.OwnerDID != "did:axiom:pi:uid_alice_99" {
		t.Fatalf("expected canonical OwnerDID, got %q", p.OwnerDID)
	}

	challenge := "nonce-2026"
	agentSig := hex.EncodeToString(ed25519.Sign(agentPriv, []byte(challenge)))
	ok, msg := kya.VerifyPassport(p, challenge, agentSig, agentPub)
	if !ok {
		t.Fatalf("expected valid passport, got: %s", msg)
	}

	// Tampering ExpiryDate or KYCStatus must invalidate sovereign signature
	tamperedExpiry := *p
	tamperedExpiry.ExpiryDate = "2099-01-01T00:00:00Z"
	if ok, _ := kya.VerifyPassport(&tamperedExpiry, challenge, agentSig, agentPub); ok {
		t.Fatal("expected tampered ExpiryDate to fail verification")
	}

	tamperedKYC := *p
	tamperedKYC.KYCStatus = "FORGED_ADMIN"
	if ok, _ := kya.VerifyPassport(&tamperedKYC, challenge, agentSig, agentPub); ok {
		t.Fatal("expected tampered KYCStatus to fail verification")
	}

	p2, err := kya.IssuePassport("agent-002", "did:axiom:pi:uid_bob_77", "")
	if err != nil {
		t.Fatal(err)
	}
	if p2.KYCStatus != "PENDING_PI_KYC" {
		t.Fatalf("expected PENDING_PI_KYC when kycToken empty, got %q", p2.KYCStatus)
	}

	batch, err := BuildIdentityBatchAnchor([]*AIXPassport{p2, p})
	if err != nil {
		t.Fatalf("BuildIdentityBatchAnchor failed: %v", err)
	}
	if batch.ProtocolVersion != 28 || batch.Count != 2 || len(batch.MerkleRoot) != 64 {
		t.Fatalf("unexpected batch anchor: %+v", batch)
	}
	if batch.DIDs[0] != "did:axiom:pi:uid_alice_99" || batch.DIDs[1] != "did:axiom:pi:uid_bob_77" {
		t.Fatalf("expected sorted canonical DIDs, got %v", batch.DIDs)
	}
}
