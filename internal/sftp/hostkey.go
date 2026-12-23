package sftp

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/crypto/ssh"
)

const HostKeyFileName = ".naviserver_sftp_host_key"

// LoadOrGenerateHostKey loads an Ed25519 SSH host key from <configDir>/.naviserver_sftp_host_key,
// or generates and persists a new one with 0600 permissions if it does not exist.
// If configDir is empty, an ephemeral in-memory Ed25519 key is generated.
func LoadOrGenerateHostKey(configDir string) (ssh.Signer, string, error) {
	if configDir == "" {
		_, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, "", fmt.Errorf("generate ephemeral sftp host key: %w", err)
		}
		signer, err := ssh.NewSignerFromKey(priv)
		if err != nil {
			return nil, "", fmt.Errorf("create signer from ephemeral host key: %w", err)
		}
		return signer, ssh.FingerprintSHA256(signer.PublicKey()), nil
	}

	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return nil, "", fmt.Errorf("create config directory for sftp host key: %w", err)
	}

	keyPath := filepath.Join(configDir, HostKeyFileName)
	if data, err := os.ReadFile(keyPath); err == nil {
		signer, parseErr := ssh.ParsePrivateKey(data)
		if parseErr != nil {
			return nil, "", fmt.Errorf("parse sftp host key %s: %w", keyPath, parseErr)
		}
		return signer, ssh.FingerprintSHA256(signer.PublicKey()), nil
	} else if !os.IsNotExist(err) {
		return nil, "", fmt.Errorf("read sftp host key %s: %w", keyPath, err)
	}

	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, "", fmt.Errorf("generate ed25519 sftp host key: %w", err)
	}

	pemBlock, err := ssh.MarshalPrivateKey(priv, "naviserver-sftp-host-key")
	if err != nil {
		return nil, "", fmt.Errorf("marshal sftp host key: %w", err)
	}
	pemBytes := pem.EncodeToMemory(pemBlock)

	if err := os.WriteFile(keyPath, pemBytes, 0o600); err != nil {
		return nil, "", fmt.Errorf("write sftp host key %s: %w", keyPath, err)
	}
	_ = os.Chmod(keyPath, 0o600)

	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		return nil, "", fmt.Errorf("create signer from generated host key: %w", err)
	}
	return signer, ssh.FingerprintSHA256(signer.PublicKey()), nil
}
