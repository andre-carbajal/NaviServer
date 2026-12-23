package storage

import (
	"context"
	"io"
	"time"
)

const (
	ProviderLocal = "local"
	ProviderS3    = "s3"
)

type Config struct {
	Provider        string `json:"provider"`
	Endpoint        string `json:"endpoint"`
	Region          string `json:"region"`
	Bucket          string `json:"bucket"`
	Prefix          string `json:"prefix"`
	AccessKeyID     string `json:"access_key_id"`
	SecretAccessKey string `json:"secret_access_key,omitempty"`
	UsePathStyle    bool   `json:"use_path_style"`
}

// PublicConfig is the API response representation of backup storage settings.
// Raw SecretAccessKey is NEVER exposed.
type PublicConfig struct {
	Provider     string `json:"provider"`
	Endpoint     string `json:"endpoint"`
	Region       string `json:"region"`
	Bucket       string `json:"bucket"`
	Prefix       string `json:"prefix"`
	AccessKeyID  string `json:"access_key_id"`
	HasSecretKey bool   `json:"has_secret_key"`
	UsePathStyle bool   `json:"use_path_style"`
}

func (c Config) ToPublic() PublicConfig {
	provider := c.Provider
	if provider == "" {
		provider = ProviderLocal
	}
	return PublicConfig{
		Provider:     provider,
		Endpoint:     c.Endpoint,
		Region:       c.Region,
		Bucket:       c.Bucket,
		Prefix:       c.Prefix,
		AccessKeyID:  c.AccessKeyID,
		HasSecretKey: c.SecretAccessKey != "",
		UsePathStyle: c.UsePathStyle,
	}
}

type ObjectInfo struct {
	Key          string
	Size         int64
	LastModified time.Time
}

type BackupStorageAdapter interface {
	Provider() string
	Upload(ctx context.Context, key string, reader io.Reader, size int64) error
	Download(ctx context.Context, key string) (io.ReadCloser, int64, error)
	Delete(ctx context.Context, key string) error
	List(ctx context.Context, prefix string) ([]ObjectInfo, error)
	TestConnectivity(ctx context.Context) error
}
