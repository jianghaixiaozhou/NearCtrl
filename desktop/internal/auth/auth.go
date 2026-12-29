package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"sync"
	"time"
)

const (
	DeviceIDLength   = 9
	TempCodeLength   = 6
	MaxFailedAttempt = 5
	LockoutDuration  = 30 * time.Second
)

var (
	ErrInvalidCode     = errors.New("invalid verification code")
	ErrRateLimited     = errors.New("too many failed attempts, please wait")
	ErrCodeTooShort    = errors.New("long-term code must be at least 6 characters")
	ErrDeviceIDMismatch = errors.New("device id mismatch")
)

type AuthMode string

const (
	ModeTemporary AuthMode = "temporary"
	ModePermanent AuthMode = "permanent"
)

type attemptRecord struct {
	failures    int
	lockedUntil time.Time
}

// Manager handles device ID, temporary code, long-term code hash,
// challenge-response verification, and per-IP rate limiting.
type Manager struct {
	mu               sync.RWMutex
	deviceID         string
	tempCode         string
	tempEnabled      bool
	autoRotateTemp   bool
	permanentHashHex string
	permanentEnabled bool
	attempts         map[string]*attemptRecord
	nowFn            func() time.Time
}

// NewManager creates an auth manager with the given device ID and optional permanent code hash.
func NewManager(deviceID string, tempEnabled, autoRotateTemp bool, permanentHashHex string, permanentEnabled bool) (*Manager, error) {
	cleanID := NormalizeDeviceID(deviceID)
	if len(cleanID) != DeviceIDLength {
		var err error
		cleanID, err = GenerateDeviceID()
		if err != nil {
			return nil, err
		}
	}

	tempCode, err := GenerateTempCode()
	if err != nil {
		return nil, err
	}

	return &Manager{
		deviceID:         cleanID,
		tempCode:         tempCode,
		tempEnabled:      tempEnabled,
		autoRotateTemp:   autoRotateTemp,
		permanentHashHex: strings.ToLower(strings.TrimSpace(permanentHashHex)),
		permanentEnabled: permanentEnabled && strings.TrimSpace(permanentHashHex) != "",
		attempts:         make(map[string]*attemptRecord),
		nowFn:            time.Now,
	}, nil
}

// GenerateDeviceID generates a 9-digit numeric device ID (first digit 1-9).
func GenerateDeviceID() (string, error) {
	var b strings.Builder
	b.Grow(DeviceIDLength)
	for i := 0; i < DeviceIDLength; i++ {
		min := int64(0)
		max := int64(10)
		if i == 0 {
			min = 1
			max = 9
		}
		n, err := rand.Int(rand.Reader, big.NewInt(max))
		if err != nil {
			return "", err
		}
		b.WriteByte(byte('0' + min + n.Int64()))
	}
	return b.String(), nil
}

// GenerateTempCode generates a 6-digit numeric temporary verification code.
func GenerateTempCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// GenerateNonce generates a 32-byte random hex challenge nonce.
func GenerateNonce() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// NormalizeDeviceID strips spaces and hyphens from a device ID.
func NormalizeDeviceID(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// FormatDeviceID formats a 9-digit ID as "XXX XXX XXX".
func FormatDeviceID(id string) string {
	clean := NormalizeDeviceID(id)
	if len(clean) != DeviceIDLength {
		return clean
	}
	return clean[0:3] + " " + clean[3:6] + " " + clean[6:9]
}

// DeriveKey computes K = SHA256(normalized_device_id + ":" + code) as lowercase hex.
func DeriveKey(deviceID, code string) string {
	cleanID := NormalizeDeviceID(deviceID)
	sum := sha256.Sum256([]byte(cleanID + ":" + strings.TrimSpace(code)))
	return hex.EncodeToString(sum[:])
}

// ComputeResponse computes HMAC-SHA256(key=derivedKeyHex, msg=nonce) as lowercase hex.
func ComputeResponse(derivedKeyHex, nonce string) string {
	mac := hmac.New(sha256.New, []byte(strings.ToLower(strings.TrimSpace(derivedKeyHex))))
	mac.Write([]byte(nonce))
	return hex.EncodeToString(mac.Sum(nil))
}

func (m *Manager) DeviceID() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.deviceID
}

func (m *Manager) TempCode() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.tempCode
}

func (m *Manager) TempEnabled() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.tempEnabled
}

func (m *Manager) AutoRotateTemp() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.autoRotateTemp
}

func (m *Manager) PermanentEnabled() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.permanentEnabled
}

func (m *Manager) HasPermanentCode() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.permanentHashHex != ""
}

func (m *Manager) PermanentHashHex() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.permanentHashHex
}

func (m *Manager) RefreshTempCode() (string, error) {
	code, err := GenerateTempCode()
	if err != nil {
		return "", err
	}
	m.mu.Lock()
	m.tempCode = code
	m.mu.Unlock()
	return code, nil
}

func (m *Manager) SetTempPolicy(enabled, autoRotate bool) {
	m.mu.Lock()
	m.tempEnabled = enabled
	m.autoRotateTemp = autoRotate
	m.mu.Unlock()
}

func (m *Manager) SetPermanentCode(code string, enabled bool) (string, error) {
	trimmed := strings.TrimSpace(code)
	if len(trimmed) < 6 {
		return "", ErrCodeTooShort
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.permanentHashHex = DeriveKey(m.deviceID, trimmed)
	m.permanentEnabled = enabled
	return m.permanentHashHex, nil
}

func (m *Manager) SetPermanentEnabled(enabled bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if enabled && m.permanentHashHex == "" {
		return ErrCodeTooShort
	}
	m.permanentEnabled = enabled
	return nil
}

func (m *Manager) ClearPermanentCode() {
	m.mu.Lock()
	m.permanentHashHex = ""
	m.permanentEnabled = false
	m.mu.Unlock()
}

// VerifyChallenge validates the client's HMAC-SHA256 response against active codes.
func (m *Manager) VerifyChallenge(remoteAddr, targetDeviceID, nonce, responseHex string) (AuthMode, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.nowFn()
	rec, exists := m.attempts[remoteAddr]
	if exists && now.Before(rec.lockedUntil) {
		return "", ErrRateLimited
	}

	if NormalizeDeviceID(targetDeviceID) != m.deviceID {
		m.recordFailureLocked(remoteAddr, now)
		return "", ErrDeviceIDMismatch
	}

	resp := strings.ToLower(strings.TrimSpace(responseHex))

	if m.tempEnabled && m.tempCode != "" {
		expected := ComputeResponse(DeriveKey(m.deviceID, m.tempCode), nonce)
		if subtle.ConstantTimeCompare([]byte(expected), []byte(resp)) == 1 {
			delete(m.attempts, remoteAddr)
			return ModeTemporary, nil
		}
	}

	if m.permanentEnabled && m.permanentHashHex != "" {
		expected := ComputeResponse(m.permanentHashHex, nonce)
		if subtle.ConstantTimeCompare([]byte(expected), []byte(resp)) == 1 {
			delete(m.attempts, remoteAddr)
			return ModePermanent, nil
		}
	}

	m.recordFailureLocked(remoteAddr, now)
	return "", ErrInvalidCode
}

// OnSessionClosed rotates the temporary code if the session used temporary auth and auto-rotate is on.
func (m *Manager) OnSessionClosed(mode AuthMode) (string, bool) {
	m.mu.Lock()
	shouldRotate := mode == ModeTemporary && m.autoRotateTemp
	m.mu.Unlock()
	if !shouldRotate {
		return m.TempCode(), false
	}
	code, err := m.RefreshTempCode()
	if err != nil {
		return m.TempCode(), false
	}
	return code, true
}

func (m *Manager) recordFailureLocked(remoteAddr string, now time.Time) {
	rec, exists := m.attempts[remoteAddr]
	if !exists {
		rec = &attemptRecord{}
		m.attempts[remoteAddr] = rec
	}
	if now.After(rec.lockedUntil) && rec.failures >= MaxFailedAttempt {
		rec.failures = 0
	}
	rec.failures++
	if rec.failures >= MaxFailedAttempt {
		rec.lockedUntil = now.Add(LockoutDuration)
	}
}
