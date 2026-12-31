package itagent

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
)

const (
	maxPayload  = 64 * 1024
	maxEnvelope = 128 * 1024
	outerHeader = `{"alg":"RSA-OAEP-256","enc":"A256GCM","cty":"JOSE"}`
)

var b64 = base64.RawURLEncoding

func parseRecipient(spki []byte) (*rsa.PublicKey, error) {
	key, err := x509.ParsePKIXPublicKey(spki)
	public, ok := key.(*rsa.PublicKey)
	if err != nil || !ok || (public.N.BitLen() != 3072 && public.N.BitLen() != 4096) {
		return nil, errors.New("UteamUP sent an encryption key this agent does not accept")
	}
	return public, nil
}

// seal signs the payload for this exact enrollment and nonce, then encrypts it for the
// environment (compact JWS inside compact JWE). The header bytes are fixed by the v1 profile.
func seal(scope, kind, nonce string, payload []byte, signer *ecdsa.PrivateKey, recipientSPKI []byte) (string, error) {
	if len(payload) == 0 || len(payload) > maxPayload {
		return "", errors.New("the reading is too large to send")
	}
	recipient, err := parseRecipient(recipientSPKI)
	if err != nil {
		return "", err
	}
	audience := sha256.Sum256(recipientSPKI)
	header := fmt.Sprintf(`{"alg":"ES256","typ":"uteamup-it-v1","scope":"%s","kind":"%s","nonce":"%s","recipient":"%s"}`,
		scope, kind, nonce, b64.EncodeToString(audience[:]))
	inner := []byte(b64.EncodeToString([]byte(header)) + "." + b64.EncodeToString(payload))
	defer func() { clear(inner) }()

	digest := sha256.Sum256(inner)
	r, s, err := ecdsa.Sign(rand.Reader, signer, digest[:])
	if err != nil {
		return "", err
	}
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])
	inner = append(append(inner, '.'), b64.EncodeToString(signature)...)

	key, iv := make([]byte, 32), make([]byte, 12)
	defer clear(key)
	_, _ = rand.Read(key)
	_, _ = rand.Read(iv)
	wrapped, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, recipient, key, nil)
	if err != nil {
		return "", err
	}
	aead, err := newGCM(key)
	if err != nil {
		return "", err
	}
	outer := b64.EncodeToString([]byte(outerHeader))
	sealed := aead.Seal(nil, iv, inner, []byte(outer))
	split := len(sealed) - aead.Overhead()
	envelope := outer + "." + b64.EncodeToString(wrapped) + "." + b64.EncodeToString(iv) + "." +
		b64.EncodeToString(sealed[:split]) + "." + b64.EncodeToString(sealed[split:])
	if len(envelope) > maxEnvelope {
		return "", errors.New("the reading is too large to send")
	}
	return envelope, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
