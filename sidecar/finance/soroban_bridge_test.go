package finance

import "testing"

func TestSorobanBridge_Protocol28BatchAndStatus(t *testing.T) {
	t.Setenv("SOROBAN_RPC_URL", "")
	t.Setenv("SOROBAN_ESCROW_CONTRACT_ID", "")
	if status := GetBridgeStatus(); status != "UNCONFIGURED_DRY_RUN" {
		t.Fatalf("expected UNCONFIGURED_DRY_RUN, got %q", status)
	}

	draft, err := PreflightBatchContract([]BatchSettlementItem{
		{AgentDID: "did:axiom:pi:bob", AmountPi: 1.5, ProofHex: "aa"},
		{AgentDID: "did:axiom:pi:alice", AmountPi: 3.25, ProofHex: "bb"},
	}, "sig-batch")
	if err != nil {
		t.Fatalf("PreflightBatchContract failed: %v", err)
	}
	if draft.ProtocolVersion != 28 || draft.Function != "settle_escrow_batch" || draft.BatchSize != 2 {
		t.Fatalf("unexpected batch draft: %+v", draft)
	}
	if draft.GetStatus() != "DRAFT" {
		t.Fatalf("expected DRAFT when unconfigured, got %q", draft.GetStatus())
	}

	t.Setenv("SOROBAN_RPC_URL", "https://soroban-mainnet.stellar.org")
	t.Setenv("SOROBAN_ESCROW_CONTRACT_ID", "CAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA")
	t.Setenv("STELLAR_NETWORK", "mainnet")
	if status := GetBridgeStatus(); status != "CONFIGURED_MAINNET_PROTOCOL_28" {
		t.Fatalf("expected CONFIGURED_MAINNET_PROTOCOL_28, got %q", status)
	}
}
