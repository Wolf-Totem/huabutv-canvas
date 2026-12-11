package kernel

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/crypto/hkdf"
)

const encryptedPrefix = "enc:v1:"

type Crypto struct {
	masterKey []byte
}

func LoadOrCreateCrypto(dataDir, envHex string) (*Crypto, error) {
	if trimmed := strings.TrimSpace(envHex); trimmed != "" {
		raw, err := hex.DecodeString(trimmed)
		if err != nil || len(raw) != 32 {
			return nil, fmt.Errorf("APP_MASTER_KEY_HEX 必须是 64 位十六进制（32 字节）")
		}
		return &Crypto{masterKey: raw}, nil
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	keyPath := filepath.Join(dataDir, ".master-key")
	if raw, err := os.ReadFile(keyPath); err == nil {
		trimmed := strings.TrimSpace(string(raw))
		if decoded, decErr := hex.DecodeString(trimmed); decErr == nil && len(decoded) == 32 {
			return &Crypto{masterKey: decoded}, nil
		}
		if len(raw) == 32 {
			return &Crypto{masterKey: raw}, nil
		}
		return nil, fmt.Errorf("损坏的主密钥文件: %s", keyPath)
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	tmp := keyPath + ".tmp"
	if err := os.WriteFile(tmp, []byte(hex.EncodeToString(key)+"\n"), 0o600); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, keyPath); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	return &Crypto{masterKey: key}, nil
}

// DeriveSubkey derives an isolated 32-byte key per domain via HKDF-SHA256.
func (c *Crypto) DeriveSubkey(purpose string) []byte {
	reader := hkdf.New(sha256.New, c.masterKey, []byte("huabutv-canvas-v1"), []byte(purpose))
	out := make([]byte, 32)
	if _, err := io.ReadFull(reader, out); err != nil {
		panic(err)
	}
	return out
}

func (c *Crypto) Encrypt(purpose, plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	block, err := aes.NewCipher(c.DeriveSubkey("aes:" + purpose))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), []byte(purpose))
	return encryptedPrefix + base64.RawStdEncoding.EncodeToString(sealed), nil
}

func (c *Crypto) Decrypt(purpose, encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	if !strings.HasPrefix(encoded, encryptedPrefix) {
		return encoded, nil
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(encoded, encryptedPrefix))
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(c.DeriveSubkey("aes:" + purpose))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", fmt.Errorf("密文长度无效")
	}
	nonce, ciphertext := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, []byte(purpose))
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func (c *Crypto) SignHMAC(purpose, payload string) string {
	mac := hmac.New(sha256.New, c.DeriveSubkey("hmac:"+purpose))
	_, _ = mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

func (c *Crypto) VerifyHMAC(purpose, payload, sigHex string) bool {
	expected := c.SignHMAC(purpose, payload)
	return subtle.ConstantTimeCompare([]byte(expected), []byte(strings.ToLower(strings.TrimSpace(sigHex)))) == 1
}

func NewID(prefix string) string {
	buf := make([]byte, 12)
	_, _ = rand.Read(buf)
	if prefix == "" {
		return hex.EncodeToString(buf)
	}
	return prefix + "_" + hex.EncodeToString(buf)
}

func RandomToken(numBytes int) string {
	buf := make([]byte, numBytes)
	_, _ = rand.Read(buf)
	return base64.RawURLEncoding.EncodeToString(buf)
}

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func MaskSecret(value string) string {
	v := strings.TrimSpace(value)
	if v == "" {
		return ""
	}
	if len(v) <= 8 {
		return "****"
	}
	return v[:4] + "****" + v[len(v)-4:]
}

var secretRedactRe = regexp.MustCompile(`(?i)(bearer\s+[a-z0-9._\-]+|sk-[a-z0-9]{12,}|(api[_-]?key|secret|token|password)\s*[:=]\s*[^\s,&"']+)`)

func RedactSecrets(text string) string {
	return secretRedactRe.ReplaceAllString(text, "[REDACTED]")
}
