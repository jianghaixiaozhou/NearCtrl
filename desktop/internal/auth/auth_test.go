package auth

import (
	"testing"
	"time"
)

func TestDeviceIDGenerationAndFormatting(t *testing.T) {
	id, err := GenerateDeviceID()
	if err != nil {
		t.Fatalf("GenerateDeviceID failed: %v", err)
	}
	if len(id) != 9 {
		t.Fatalf("expected 9 digits, got %q", id)
	}
	if id[0] == '0' {
		t.Fatalf("expected non-zero leading digit, got %q", id)
	}
	formatted := FormatDeviceID("123456789")
	if formatted != "123 456 789" {
		t.Fatalf("expected '123 456 789', got %q", formatted)
	}
	if NormalizeDeviceID("123-456 789") != "123456789" {
		t.Fatalf("NormalizeDeviceID failed")
	}
}

func TestTempAndPermanentAuth(t *testing.T) {
	mgr, err := NewManager("482910375", true, true, "", false)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	nonce, err := GenerateNonce()
	if err != nil {
		t.Fatalf("GenerateNonce failed: %v", err)
	}

	// 1. Temporary code should succeed
	tempResp := ComputeResponse(DeriveKey("482910375", mgr.TempCode()), nonce)
	mode, err := mgr.VerifyChallenge("192.168.1.20", "482 910 375", nonce, tempResp)
	if err != nil || mode != ModeTemporary {
		t.Fatalf("expected temporary auth success, got mode=%q err=%v", mode, err)
	}

	// 2. Set permanent code and verify
	if _, err := mgr.SetPermanentCode("my-secret-2026", true); err != nil {
		t.Fatalf("SetPermanentCode failed: %v", err)
	}
	permResp := ComputeResponse(DeriveKey("482910375", "my-secret-2026"), nonce)
	mode, err = mgr.VerifyChallenge("192.168.1.20", "482910375", nonce, permResp)
	if err != nil || mode != ModePermanent {
		t.Fatalf("expected permanent auth success, got mode=%q err=%v", mode, err)
	}

	// 3. Disabling temporary code rejects temporary code while permanent still works
	mgr.SetTempPolicy(false, true)
	if _, err := mgr.VerifyChallenge("192.168.1.20", "482910375", nonce, tempResp); err == nil {
		t.Fatalf("expected temp code to fail when disabled")
	}
	mode, err = mgr.VerifyChallenge("192.168.1.20", "482910375", nonce, permResp)
	if err != nil || mode != ModePermanent {
		t.Fatalf("expected permanent auth still valid, got mode=%q err=%v", mode, err)
	}
}

func TestAutoRotateAndRateLimit(t *testing.T) {
	mgr, err := NewManager("987654321", true, true, "", false)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	now := time.Now()
	mgr.nowFn = func() time.Time { return now }

	// Auto-rotate on temporary session close
	_, rotated := mgr.OnSessionClosed(ModeTemporary)
	if !rotated {
		t.Fatalf("expected temp code rotation on session close")
	}
	_, rotatedPerm := mgr.OnSessionClosed(ModePermanent)
	if rotatedPerm {
		t.Fatalf("permanent session should not rotate temp code")
	}

	// Rate limit after 5 failures
	for i := 0; i < MaxFailedAttempt; i++ {
		if _, err := mgr.VerifyChallenge("10.0.0.5", "987654321", "nonce1", "bad-hmac"); err != ErrInvalidCode {
			t.Fatalf("attempt %d: expected ErrInvalidCode, got %v", i, err)
		}
	}
	if _, err := mgr.VerifyChallenge("10.0.0.5", "987654321", "nonce1", "bad-hmac"); err != ErrRateLimited {
		t.Fatalf("expected ErrRateLimited, got %v", err)
	}

	// After lockout window expires, valid code works again
	now = now.Add(LockoutDuration + time.Second)
	validResp := ComputeResponse(DeriveKey("987654321", mgr.TempCode()), "nonce1")
	if mode, err := mgr.VerifyChallenge("10.0.0.5", "987654321", "nonce1", validResp); err != nil || mode != ModeTemporary {
		t.Fatalf("expected auth after lockout expiry, got mode=%q err=%v", mode, err)
	}
}
