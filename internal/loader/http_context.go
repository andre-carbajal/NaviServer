package loader

import (
	"context"
	"net/http"
	"time"
)

const loaderUserAgent = "NaviServer/1.0 (https://github.com/andre-carbajal/NaviServer)"

func requestGet(ctx context.Context, url string) (*http.Response, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", loaderUserAgent)
	return (&http.Client{Timeout: 5 * time.Minute}).Do(req)
}
