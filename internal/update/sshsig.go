package update

import (
	"bytes"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/ssh"
)

const (
	Namespace  = "vpswatch-release"
	sigMagic   = "SSHSIG"
	armorBegin = "-----BEGIN SSH SIGNATURE-----"
	armorEnd   = "-----END SSH SIGNATURE-----"
)

var ErrBadSignature = errors.New("update: signature does not verify")

type sshsig struct {
	Magic     [6]byte
	Version   uint32
	PublicKey []byte
	Namespace string
	Reserved  string
	HashAlg   string
	Signature []byte
}

func ParseTrustedKeys(lines []string) ([]ssh.PublicKey, error) {
	var out []ssh.PublicKey
	for _, l := range lines {
		k, _, _, _, err := ssh.ParseAuthorizedKey([]byte(l))
		if err != nil {
			return nil, fmt.Errorf("update: trusted key: %w", err)
		}
		out = append(out, k)
	}
	return out, nil
}

func decodeArmor(armored []byte) ([]byte, error) {
	s := strings.TrimSpace(string(armored))
	body, ok := strings.CutPrefix(s, armorBegin)
	if !ok {
		return nil, errors.New("update: not an SSH signature")
	}
	body, ok = strings.CutSuffix(body, armorEnd)
	if !ok {
		return nil, errors.New("update: truncated SSH signature")
	}
	return base64.StdEncoding.DecodeString(strings.Join(strings.Fields(body), ""))
}

func sshString(b []byte) []byte {
	out := make([]byte, 4+len(b))
	binary.BigEndian.PutUint32(out, uint32(len(b)))
	copy(out[4:], b)
	return out
}

func VerifySSHSig(armored, message []byte, trusted []ssh.PublicKey) error {
	if len(trusted) == 0 {
		return errors.New("update: no trusted release key is compiled into this build")
	}
	raw, err := decodeArmor(armored)
	if err != nil {
		return err
	}
	var sig sshsig
	if err := ssh.Unmarshal(raw, &sig); err != nil {
		return fmt.Errorf("update: parse signature: %w", err)
	}
	if string(sig.Magic[:]) != sigMagic || sig.Version != 1 {
		return errors.New("update: unsupported signature format")
	}
	if sig.Namespace != Namespace {
		return fmt.Errorf("update: signature namespace %q, want %q", sig.Namespace, Namespace)
	}
	signer, err := ssh.ParsePublicKey(sig.PublicKey)
	if err != nil {
		return fmt.Errorf("update: signer key: %w", err)
	}
	match := false
	for _, k := range trusted {
		if bytes.Equal(k.Marshal(), signer.Marshal()) {
			match = true
		}
	}
	if !match {
		return errors.New("update: signed by an untrusted key")
	}
	var digest []byte
	switch sig.HashAlg {
	case "sha512":
		h := sha512.Sum512(message)
		digest = h[:]
	case "sha256":
		h := sha256.Sum256(message)
		digest = h[:]
	default:
		return fmt.Errorf("update: unsupported hash %q", sig.HashAlg)
	}
	var signed bytes.Buffer
	signed.WriteString(sigMagic)
	signed.Write(sshString([]byte(sig.Namespace)))
	signed.Write(sshString([]byte(sig.Reserved)))
	signed.Write(sshString([]byte(sig.HashAlg)))
	signed.Write(sshString(digest))
	var s ssh.Signature
	if err := ssh.Unmarshal(sig.Signature, &s); err != nil {
		return fmt.Errorf("update: parse signature blob: %w", err)
	}
	if err := signer.Verify(signed.Bytes(), &s); err != nil {
		return ErrBadSignature
	}
	return nil
}
