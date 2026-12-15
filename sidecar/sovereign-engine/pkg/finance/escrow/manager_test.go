package escrow

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestEscrowManager_SorobanProtocol28BatchAndSecurity(t *testing.T) {
	mgr := NewEscrowManager(nil)

	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}

	solverUID := "pioneer_solver_42"
	mgr.RegisterSolverKey(solverUID, pub)

	expiry := time.Now().Add(2 * time.Hour).UTC().Format(time.RFC3339)
	b1, err := mgr.CreateBounty("pioneer_creator_1", "Run truth-check eval", 2.5, expiry)
	if err != nil {
		t.Fatalf("CreateBounty b1 failed: %v", err)
	}
	if b1.CreatorDID != "did:axiom:pi:pioneer_creator_1" {
		t.Fatalf("expected canonical CreatorDID, got %q", b1.CreatorDID)
	}

	b2, err := mgr.CreateBounty("did:axiom:pi:pioneer_creator_2", "Verify passport batch", 7.5, expiry)
	if err != nil {
		t.Fatalf("CreateBounty b2 failed: %v", err)
	}

	// Reject empty signature
	if _, err := mgr.ResolveBounty(b1.ID, solverUID, "proof-1", ""); err == nil {
		t.Fatal("expected error for missing signature")
	}

	// Reject forged signature
	if _, err := mgr.ResolveBounty(b1.ID, solverUID, "proof-1", hex.EncodeToString(make([]byte, 64))); err == nil {
		t.Fatal("expected error for forged ed25519 signature")
	}

	// Sign valid resolution payloads
	sign := func(bountyID, proof string) string {
		msg := fmt.Sprintf("%s|%s|%s", bountyID, solverUID, proof)
		return hex.EncodeToString(ed25519.Sign(priv, []byte(msg)))
	}

	// Concurrent resolution race check (only 1 goroutine may succeed!)
	var wg sync.WaitGroup
	successes := 0
	var countMu sync.Mutex
	sig1 := sign(b1.ID, "proof-1")
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := mgr.ResolveBounty(b1.ID, solverUID, "proof-1", sig1); err == nil {
				countMu.Lock()
				successes++
				countMu.Unlock()
			}
		}()
	}
	wg.Wait()
	if successes != 1 {
		t.Fatalf("TOCTOU race detected: expected 1 successful resolution, got %d", successes)
	}

	if _, err := mgr.ResolveBounty(b2.ID, solverUID, "proof-2", sign(b2.ID, "proof-2")); err != nil {
		t.Fatalf("ResolveBounty b2 failed: %v", err)
	}

	if mgr.PendingBatchCount() != 2 {
		t.Fatalf("expected 2 queued entries, got %d", mgr.PendingBatchCount())
	}

	contractID := "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	env, err := mgr.FlushSorobanBatch(contractID, "Test SDF Network ; September 2015")
	if err != nil {
		t.Fatalf("FlushSorobanBatch failed: %v", err)
	}
	if env.ProtocolVersion != 28 {
		t.Fatalf("expected ProtocolVersion 28, got %d", env.ProtocolVersion)
	}
	if env.EntryCount != 2 || env.TotalAmountStroops != 100_000_000 {
		t.Fatalf("unexpected batch totals: count=%d stroops=%d", env.EntryCount, env.TotalAmountStroops)
	}
	if env.SavingsVsSingleMemos != 50 {
		t.Fatalf("expected 50%% fee savings for 2-entry batch, got %.2f%%", env.SavingsVsSingleMemos)
	}
	if len(env.BatchMerkleRoot) != 64 {
		t.Fatalf("expected 64-char hex merkle root, got %q", env.BatchMerkleRoot)
	}
	if mgr.PendingBatchCount() != 0 {
		t.Fatalf("expected empty queue after flush, got %d", mgr.PendingBatchCount())
	}

	// Deterministic Merkle root check regardless of input order
	r1 := ComputeBatchMerkleRoot([]BatchEscrowEntry{env.Entries[0], env.Entries[1]})
	r2 := ComputeBatchMerkleRoot([]BatchEscrowEntry{env.Entries[1], env.Entries[0]})
	if r1 != r2 || r1 != env.BatchMerkleRoot {
		t.Fatalf("merkle root must be order-independent: %s vs %s", r1, r2)
	}
}

func TestSubmitSignedBatchXDR_RPC(t *testing.T) {
	client := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["method"] != "sendTransaction" {
				t.Errorf("unexpected method: %v", body["method"])
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"jsonrpc":"2.0","id":1,"result":{"hash":"abc123soroban","status":"PENDING","latestLedger":1024}}`)),
			}, nil
		}),
	}

	res, err := SubmitSignedBatchXDR(context.Background(), "https://soroban-testnet.stellar.org", "AAAAAg==", client)
	if err != nil {
		t.Fatalf("SubmitSignedBatchXDR failed: %v", err)
	}
	if res.Result == nil || res.Result.Hash != "abc123soroban" {
		t.Fatalf("unexpected rpc result: %+v", res)
	}

	if _, err := SubmitSignedBatchXDR(context.Background(), "", "AAAAAg==", client); err == nil {
		t.Fatal("expected fail-closed error when SOROBAN_RPC_URL is missing")
	}
}
