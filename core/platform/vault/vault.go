package vault

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
)

const (
	vaultFileName       = "vault.json"
	vaultFormatVersion  = 1
	envelopeVersion     = 1
	dekLength           = 32
	saltLength          = 16
	minPasswordLength   = 6
	dekAAD              = "skillflow-vault-dek-v1"
	argon2Time          = 3
	argon2MemoryKiB     = 64 * 1024
	argon2Threads       = 4
	EncryptedFileSuffix = ".sfenc"
)

var (
	ErrVaultNotInitialized = errors.New("master password vault is not initialized")
	ErrVaultAlreadyExists  = errors.New("master password vault is already initialized")
	ErrVaultLocked         = errors.New("master password vault is locked")
	ErrInvalidPassword     = errors.New("invalid master password")
	ErrPasswordTooShort    = fmt.Errorf("master password must be at least %d characters", minPasswordLength)
	ErrInvalidEnvelope     = errors.New("invalid encrypted payload")
)

type Status struct {
	Initialized bool `json:"initialized"`
	Unlocked    bool `json:"unlocked"`
}

type kdfParams struct {
	Name    string `json:"name"`
	Time    uint32 `json:"time"`
	Memory  uint32 `json:"memory"`
	Threads uint8  `json:"threads"`
	KeyLen  uint32 `json:"keyLen"`
	Salt    string `json:"salt"`
}

type vaultMetadata struct {
	Version    int       `json:"version"`
	KDF        kdfParams `json:"kdf"`
	WrappedDEK string    `json:"wrappedDek"`
	Nonce      string    `json:"nonce"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type EncryptedEnvelope struct {
	Version    int    `json:"version"`
	Algorithm  string `json:"alg"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

// Manager manages an in-memory unlocked data encryption key (DEK) protected by
// a user-provided master password. The master password and plaintext DEK are
// never persisted to disk; only vault.json (KDF salt + KEK-wrapped DEK) is stored
// inside the synced data directory so it can travel safely via Git/cloud backup.
type Manager struct {
	mu           sync.RWMutex
	rootDir      string
	dek          []byte
	vaultDigest  [32]byte
	hasVaultHash bool
}

func NewManager(rootDir string) *Manager {
	return &Manager{rootDir: filepath.Clean(strings.TrimSpace(rootDir))}
}

func (m *Manager) VaultPath() string {
	m.mu.RLock()
	root := m.rootDir
	m.mu.RUnlock()
	return filepath.Join(root, vaultFileName)
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	initialized := m.refreshWithDiskLocked()
	unlocked := initialized && len(m.dek) == dekLength
	return Status{
		Initialized: initialized,
		Unlocked:    unlocked,
	}
}

func (m *Manager) Initialize(password string) error {
	if err := validatePassword(password); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	vaultPath := filepath.Join(m.rootDir, vaultFileName)
	if _, err := os.Stat(vaultPath); err == nil {
		return ErrVaultAlreadyExists
	}

	salt := make([]byte, saltLength)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return fmt.Errorf("generate vault salt: %w", err)
	}
	dek := make([]byte, dekLength)
	if _, err := io.ReadFull(rand.Reader, dek); err != nil {
		return fmt.Errorf("generate vault dek: %w", err)
	}

	params := kdfParams{
		Name:    "argon2id",
		Time:    argon2Time,
		Memory:  argon2MemoryKiB,
		Threads: argon2Threads,
		KeyLen:  dekLength,
		Salt:    base64.StdEncoding.EncodeToString(salt),
	}
	kek := deriveKey(password, salt, params)
	defer zeroBytes(kek)

	nonce, wrapped, err := sealAESGCM(kek, dek, []byte(dekAAD))
	if err != nil {
		zeroBytes(dek)
		return fmt.Errorf("wrap vault dek: %w", err)
	}

	now := time.Now().UTC()
	meta := vaultMetadata{
		Version:    vaultFormatVersion,
		KDF:        params,
		WrappedDEK: base64.StdEncoding.EncodeToString(wrapped),
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := writeMetadataAtomic(vaultPath, meta); err != nil {
		zeroBytes(dek)
		return err
	}

	m.replaceDEKLocked(dek, m.readVaultDigestLocked())
	return nil
}

func (m *Manager) Unlock(password string) error {
	if password == "" {
		return ErrInvalidPassword
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	meta, digest, err := m.readMetadataWithDigestLocked()
	if err != nil {
		return err
	}
	dek, err := unwrapDEK(meta, password)
	if err != nil {
		return err
	}
	m.replaceDEKLocked(dek, digest)
	return nil
}

func (m *Manager) Lock() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.replaceDEKLocked(nil, [32]byte{})
}

func (m *Manager) ChangePassword(oldPassword, newPassword string) error {
	if err := validatePassword(newPassword); err != nil {
		return err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	meta, err := m.readMetadataLocked()
	if err != nil {
		return err
	}
	dek, err := unwrapDEK(meta, oldPassword)
	if err != nil {
		return err
	}

	salt := make([]byte, saltLength)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		zeroBytes(dek)
		return fmt.Errorf("generate vault salt: %w", err)
	}
	params := kdfParams{
		Name:    "argon2id",
		Time:    argon2Time,
		Memory:  argon2MemoryKiB,
		Threads: argon2Threads,
		KeyLen:  dekLength,
		Salt:    base64.StdEncoding.EncodeToString(salt),
	}
	kek := deriveKey(newPassword, salt, params)
	defer zeroBytes(kek)

	nonce, wrapped, err := sealAESGCM(kek, dek, []byte(dekAAD))
	if err != nil {
		zeroBytes(dek)
		return fmt.Errorf("rewrap vault dek: %w", err)
	}

	meta.KDF = params
	meta.WrappedDEK = base64.StdEncoding.EncodeToString(wrapped)
	meta.Nonce = base64.StdEncoding.EncodeToString(nonce)
	meta.UpdatedAt = time.Now().UTC()

	vaultPath := filepath.Join(m.rootDir, vaultFileName)
	if err := writeMetadataAtomic(vaultPath, meta); err != nil {
		zeroBytes(dek)
		return err
	}

	m.replaceDEKLocked(dek, m.readVaultDigestLocked())
	return nil
}

func (m *Manager) Encrypt(plaintext []byte, aad string) ([]byte, error) {
	dekCopy, err := m.copyUnlockedDEK()
	if err != nil {
		return nil, err
	}
	defer zeroBytes(dekCopy)

	nonce, ciphertext, err := sealAESGCM(dekCopy, plaintext, []byte(aad))
	if err != nil {
		return nil, fmt.Errorf("encrypt payload: %w", err)
	}

	env := EncryptedEnvelope{
		Version:    envelopeVersion,
		Algorithm:  "aes-256-gcm",
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(ciphertext),
	}
	out, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

func (m *Manager) Decrypt(blob []byte, aad string) ([]byte, error) {
	dekCopy, err := m.copyUnlockedDEK()
	if err != nil {
		return nil, err
	}
	defer zeroBytes(dekCopy)

	var env EncryptedEnvelope
	if err := json.Unmarshal(blob, &env); err != nil {
		return nil, ErrInvalidEnvelope
	}
	if env.Version != envelopeVersion || env.Algorithm != "aes-256-gcm" || env.Nonce == "" || env.Ciphertext == "" {
		return nil, ErrInvalidEnvelope
	}
	nonce, err := base64.StdEncoding.DecodeString(env.Nonce)
	if err != nil {
		return nil, ErrInvalidEnvelope
	}
	ciphertext, err := base64.StdEncoding.DecodeString(env.Ciphertext)
	if err != nil {
		return nil, ErrInvalidEnvelope
	}
	plaintext, err := openAESGCM(dekCopy, nonce, ciphertext, []byte(aad))
	if err != nil {
		return nil, fmt.Errorf("decrypt payload: %w", err)
	}
	return plaintext, nil
}

func (m *Manager) copyUnlockedDEK() ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.refreshWithDiskLocked() {
		return nil, ErrVaultNotInitialized
	}
	if len(m.dek) != dekLength {
		return nil, ErrVaultLocked
	}
	return append([]byte(nil), m.dek...), nil
}

// refreshWithDiskLocked verifies that vault.json still exists on disk and has
// not been replaced (for example, by a Git pull or cloud restore from another
// device). When vault.json changes on disk, any stale in-memory DEK is
// immediately zeroed and locked so callers never attempt to decrypt remote
// payloads with the wrong key.
func (m *Manager) refreshWithDiskLocked() bool {
	vaultPath := filepath.Join(m.rootDir, vaultFileName)
	data, err := os.ReadFile(vaultPath)
	if err != nil {
		if len(m.dek) > 0 || m.hasVaultHash {
			m.replaceDEKLocked(nil, [32]byte{})
		}
		return false
	}
	digest := sha256.Sum256(data)
	if len(m.dek) == dekLength && (!m.hasVaultHash || digest != m.vaultDigest) {
		m.replaceDEKLocked(nil, [32]byte{})
	}
	return true
}

func (m *Manager) readVaultDigestLocked() [32]byte {
	data, err := os.ReadFile(filepath.Join(m.rootDir, vaultFileName))
	if err != nil {
		return [32]byte{}
	}
	return sha256.Sum256(data)
}

func (m *Manager) readMetadataLocked() (vaultMetadata, error) {
	meta, _, err := m.readMetadataWithDigestLocked()
	return meta, err
}

func (m *Manager) readMetadataWithDigestLocked() (vaultMetadata, [32]byte, error) {
	vaultPath := filepath.Join(m.rootDir, vaultFileName)
	data, err := os.ReadFile(vaultPath)
	if err != nil {
		if os.IsNotExist(err) {
			return vaultMetadata{}, [32]byte{}, ErrVaultNotInitialized
		}
		return vaultMetadata{}, [32]byte{}, err
	}
	var meta vaultMetadata
	if err := json.Unmarshal(data, &meta); err != nil {
		return vaultMetadata{}, [32]byte{}, fmt.Errorf("parse vault metadata: %w", err)
	}
	if meta.Version != vaultFormatVersion || meta.KDF.Name != "argon2id" || meta.KDF.Salt == "" || meta.WrappedDEK == "" || meta.Nonce == "" {
		return vaultMetadata{}, [32]byte{}, fmt.Errorf("unsupported vault metadata format")
	}
	return meta, sha256.Sum256(data), nil
}

func (m *Manager) replaceDEKLocked(next []byte, digest [32]byte) {
	zeroBytes(m.dek)
	m.dek = next
	if len(next) == dekLength {
		m.vaultDigest = digest
		m.hasVaultHash = true
	} else {
		m.vaultDigest = [32]byte{}
		m.hasVaultHash = false
	}
}

func validatePassword(password string) error {
	if len([]rune(password)) < minPasswordLength {
		return ErrPasswordTooShort
	}
	return nil
}

func deriveKey(password string, salt []byte, params kdfParams) []byte {
	return argon2.IDKey([]byte(password), salt, params.Time, params.Memory, params.Threads, params.KeyLen)
}

func unwrapDEK(meta vaultMetadata, password string) ([]byte, error) {
	salt, err := base64.StdEncoding.DecodeString(meta.KDF.Salt)
	if err != nil {
		return nil, fmt.Errorf("decode vault salt: %w", err)
	}
	nonce, err := base64.StdEncoding.DecodeString(meta.Nonce)
	if err != nil {
		return nil, fmt.Errorf("decode vault nonce: %w", err)
	}
	wrapped, err := base64.StdEncoding.DecodeString(meta.WrappedDEK)
	if err != nil {
		return nil, fmt.Errorf("decode wrapped dek: %w", err)
	}
	kek := deriveKey(password, salt, meta.KDF)
	defer zeroBytes(kek)

	dek, err := openAESGCM(kek, nonce, wrapped, []byte(dekAAD))
	if err != nil {
		return nil, ErrInvalidPassword
	}
	if len(dek) != dekLength {
		zeroBytes(dek)
		return nil, ErrInvalidPassword
	}
	return dek, nil
}

func sealAESGCM(key, plaintext, aad []byte) (nonce, ciphertext []byte, err error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, err
	}
	nonce = make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, err
	}
	ciphertext = gcm.Seal(nil, nonce, plaintext, aad)
	return nonce, ciphertext, nil
}

func openAESGCM(key, nonce, ciphertext, aad []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, ErrInvalidEnvelope
	}
	return gcm.Open(nil, nonce, ciphertext, aad)
}

func writeMetadataAtomic(path string, meta vaultMetadata) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func zeroBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
