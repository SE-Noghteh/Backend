package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/binary"
)

func (m *JWTManager) parentInvitationCipher() (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, m.secret, nil, "zedlancer/parent-invitation", 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func (m *JWTManager) SealParentInvitationCode(jobSeekerID uint64, code string) ([]byte, error) {
	aead, err := m.parentInvitationCipher()
	if err != nil {
		return nil, err
	}
	return aead.Seal(nil, nil, []byte(code), binary.BigEndian.AppendUint64(nil, jobSeekerID)), nil
}

func (m *JWTManager) OpenParentInvitationCode(jobSeekerID uint64, sealed []byte) (string, error) {
	aead, err := m.parentInvitationCipher()
	if err != nil {
		return "", err
	}
	code, err := aead.Open(nil, nil, sealed, binary.BigEndian.AppendUint64(nil, jobSeekerID))
	return string(code), err
}
