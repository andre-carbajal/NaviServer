package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	unsignedPayloadHash = "UNSIGNED-PAYLOAD"
	emptyPayloadHash    = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
)

// S3Adapter is a pure-Go AWS Signature V4 S3-compatible storage adapter
// supporting AWS S3, Cloudflare R2, MinIO, Backblaze B2, and similar providers.
type S3Adapter struct {
	cfg        Config
	httpClient *http.Client
	nowFunc    func() time.Time
}

func NewS3Adapter(cfg Config) (*S3Adapter, error) {
	cfg.Provider = ProviderS3
	cfg.Endpoint = strings.TrimSpace(cfg.Endpoint)
	cfg.Region = strings.TrimSpace(cfg.Region)
	cfg.Bucket = strings.TrimSpace(cfg.Bucket)
	cfg.Prefix = strings.Trim(strings.TrimSpace(cfg.Prefix), "/")
	cfg.AccessKeyID = strings.TrimSpace(cfg.AccessKeyID)
	cfg.SecretAccessKey = strings.TrimSpace(cfg.SecretAccessKey)

	if cfg.Bucket == "" {
		return nil, fmt.Errorf("s3 bucket is required")
	}
	if cfg.AccessKeyID == "" || cfg.SecretAccessKey == "" {
		return nil, fmt.Errorf("s3 access_key_id and secret_access_key are required")
	}
	if cfg.Region == "" {
		cfg.Region = "us-east-1"
	}
	if cfg.Endpoint == "" {
		cfg.Endpoint = fmt.Sprintf("https://s3.%s.amazonaws.com", cfg.Region)
	}
	if !strings.HasPrefix(cfg.Endpoint, "http://") && !strings.HasPrefix(cfg.Endpoint, "https://") {
		cfg.Endpoint = "https://" + cfg.Endpoint
	}
	if _, err := url.Parse(cfg.Endpoint); err != nil {
		return nil, fmt.Errorf("invalid s3 endpoint: %w", err)
	}

	return &S3Adapter{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 10 * time.Minute,
		},
		nowFunc: func() time.Time { return time.Now().UTC() },
	}, nil
}

func (a *S3Adapter) SetHTTPClient(client *http.Client) {
	if client != nil {
		a.httpClient = client
	}
}

func (a *S3Adapter) Provider() string {
	return ProviderS3
}

func (a *S3Adapter) objectKey(key string) string {
	k := strings.TrimPrefix(key, "/")
	if a.cfg.Prefix == "" {
		return k
	}
	if k == "" {
		return a.cfg.Prefix + "/"
	}
	return a.cfg.Prefix + "/" + k
}

func (a *S3Adapter) buildURL(key string, query url.Values) (*url.URL, error) {
	base, err := url.Parse(strings.TrimRight(a.cfg.Endpoint, "/"))
	if err != nil {
		return nil, err
	}

	var rawPath string
	if a.cfg.UsePathStyle {
		if key != "" {
			rawPath = "/" + encodeS3Path(a.cfg.Bucket) + "/" + encodeS3Path(key)
		} else {
			rawPath = "/" + encodeS3Path(a.cfg.Bucket)
		}
	} else {
		base.Host = a.cfg.Bucket + "." + base.Host
		if key != "" {
			rawPath = "/" + encodeS3Path(key)
		} else {
			rawPath = "/"
		}
	}

	base.Path = rawPath
	if len(query) > 0 {
		base.RawQuery = query.Encode()
	}
	return base, nil
}

func (a *S3Adapter) signRequest(req *http.Request, payloadHash string) {
	now := a.nowFunc().UTC()
	amzDate := now.Format("20060102T150405Z")
	dateStamp := now.Format("20060102")

	if payloadHash == "" {
		payloadHash = emptyPayloadHash
	}

	req.Header.Set("Host", req.URL.Host)
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)

	canonicalURI := canonicalS3URI(req.URL.Path)
	canonicalQuery := canonicalQueryString(req.URL.Query())

	signedHeadersMap := map[string]string{
		"host":                 req.URL.Host,
		"x-amz-content-sha256": payloadHash,
		"x-amz-date":           amzDate,
	}
	if ct := req.Header.Get("Content-Type"); ct != "" {
		signedHeadersMap["content-type"] = ct
	}

	headerKeys := make([]string, 0, len(signedHeadersMap))
	for k := range signedHeadersMap {
		headerKeys = append(headerKeys, k)
	}
	sort.Strings(headerKeys)

	var canonicalHeaders strings.Builder
	for _, k := range headerKeys {
		canonicalHeaders.WriteString(k)
		canonicalHeaders.WriteByte(':')
		canonicalHeaders.WriteString(strings.TrimSpace(signedHeadersMap[k]))
		canonicalHeaders.WriteByte('\n')
	}
	signedHeaders := strings.Join(headerKeys, ";")

	canonicalRequest := strings.Join([]string{
		req.Method,
		canonicalURI,
		canonicalQuery,
		canonicalHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	credentialScope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, a.cfg.Region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		credentialScope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	signingKey := deriveSigningKey(a.cfg.SecretAccessKey, dateStamp, a.cfg.Region, "s3")
	signature := hex.EncodeToString(hmacSHA256(signingKey, []byte(stringToSign)))

	authHeader := fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		a.cfg.AccessKeyID,
		credentialScope,
		signedHeaders,
		signature,
	)
	req.Header.Set("Authorization", authHeader)
}

func (a *S3Adapter) Upload(ctx context.Context, key string, reader io.Reader, size int64) error {
	fullKey := a.objectKey(key)
	targetURL, err := a.buildURL(fullKey, nil)
	if err != nil {
		return err
	}

	var payloadHash string
	var body io.Reader = reader
	if seeker, ok := reader.(io.ReadSeeker); ok {
		h := sha256.New()
		n, err := io.Copy(h, seeker)
		if err != nil {
			return fmt.Errorf("hash backup payload: %w", err)
		}
		if _, err := seeker.Seek(0, io.SeekStart); err != nil {
			return fmt.Errorf("rewind backup payload: %w", err)
		}
		payloadHash = hex.EncodeToString(h.Sum(nil))
		if size <= 0 {
			size = n
		}
	} else if size >= 0 && size <= 16<<20 {
		// Small non-seekable reader: buffer to compute exact SHA256.
		data, err := io.ReadAll(reader)
		if err != nil {
			return err
		}
		payloadHash = sha256Hex(data)
		size = int64(len(data))
		body = bytes.NewReader(data)
	} else {
		payloadHash = unsignedPayloadHash
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, targetURL.String(), body)
	if err != nil {
		return err
	}
	if size >= 0 {
		req.ContentLength = size
	}
	req.Header.Set("Content-Type", "application/zip")
	a.signRequest(req, payloadHash)

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("s3 upload request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("s3 upload failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}
	return nil
}

func (a *S3Adapter) Download(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	fullKey := a.objectKey(key)
	targetURL, err := a.buildURL(fullKey, nil)
	if err != nil {
		return nil, 0, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL.String(), nil)
	if err != nil {
		return nil, 0, err
	}
	a.signRequest(req, emptyPayloadHash)

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("s3 download request failed: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		_ = resp.Body.Close()
		return nil, 0, fmt.Errorf("s3 download failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}
	return resp.Body, resp.ContentLength, nil
}

func (a *S3Adapter) Delete(ctx context.Context, key string) error {
	fullKey := a.objectKey(key)
	targetURL, err := a.buildURL(fullKey, nil)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, targetURL.String(), nil)
	if err != nil {
		return err
	}
	a.signRequest(req, emptyPayloadHash)

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("s3 delete request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("s3 delete failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}
	return nil
}

type listBucketResult struct {
	Contents []struct {
		Key          string `xml:"Key"`
		Size         int64  `xml:"Size"`
		LastModified string `xml:"LastModified"`
	} `xml:"Contents"`
}

func (a *S3Adapter) List(ctx context.Context, prefix string) ([]ObjectInfo, error) {
	query := url.Values{}
	query.Set("list-type", "2")
	fullPrefix := a.objectKey(prefix)
	if fullPrefix != "" {
		query.Set("prefix", fullPrefix)
	}

	targetURL, err := a.buildURL("", query)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL.String(), nil)
	if err != nil {
		return nil, err
	}
	a.signRequest(req, emptyPayloadHash)

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("s3 list request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, fmt.Errorf("s3 list failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}

	var parsed listBucketResult
	if err := xml.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("parse s3 list response: %w", err)
	}

	stripPrefix := ""
	if a.cfg.Prefix != "" {
		stripPrefix = a.cfg.Prefix + "/"
	}

	out := make([]ObjectInfo, 0, len(parsed.Contents))
	for _, item := range parsed.Contents {
		lm, _ := time.Parse(time.RFC3339, item.LastModified)
		k := strings.TrimPrefix(item.Key, stripPrefix)
		out = append(out, ObjectInfo{
			Key:          k,
			Size:         item.Size,
			LastModified: lm,
		})
	}
	return out, nil
}

func (a *S3Adapter) TestConnectivity(ctx context.Context) error {
	query := url.Values{}
	query.Set("list-type", "2")
	query.Set("max-keys", "1")
	if a.cfg.Prefix != "" {
		query.Set("prefix", a.cfg.Prefix+"/")
	}

	targetURL, err := a.buildURL("", query)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL.String(), nil)
	if err != nil {
		return err
	}
	a.signRequest(req, emptyPayloadHash)

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("s3 connectivity test failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("s3 connectivity test failed (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(errBody)))
	}
	return nil
}

func hmacSHA256(key, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(data)
	return mac.Sum(nil)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func deriveSigningKey(secret, dateStamp, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secret), []byte(dateStamp))
	kRegion := hmacSHA256(kDate, []byte(region))
	kService := hmacSHA256(kRegion, []byte(service))
	return hmacSHA256(kService, []byte("aws4_request"))
}

func encodeS3Path(p string) string {
	segments := strings.Split(p, "/")
	for i, seg := range segments {
		segments[i] = awsURIEncode(seg)
	}
	return strings.Join(segments, "/")
}

func canonicalS3URI(path string) string {
	if path == "" {
		return "/"
	}
	return encodeS3Path(path)
}

func canonicalQueryString(values url.Values) string {
	if len(values) == 0 {
		return ""
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var parts []string
	for _, k := range keys {
		vals := append([]string(nil), values[k]...)
		sort.Strings(vals)
		ek := awsURIEncode(k)
		for _, v := range vals {
			parts = append(parts, ek+"="+awsURIEncode(v))
		}
	}
	return strings.Join(parts, "&")
}

// awsURIEncode implements RFC 3986 percent-encoding as required by AWS SigV4.
func awsURIEncode(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
