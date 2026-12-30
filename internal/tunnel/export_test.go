package tunnel

import "context"

// EnsureTunnel finds an existing matching Playit tunnel for localPort or creates one via POST /v1/tunnels/create.
func (c *PlayitClient) EnsureTunnel(ctx context.Context, secret string, localPort int, proto string, name string) (*PlayitAgentTunnel, error) {
	return c.EnsureTunnelWithSpec(ctx, secret, "127.0.0.1", localPort, proto, "", name)
}

// EnsureTunnelWithLocalIP finds an existing matching Playit tunnel for localPort or creates one
// configured with the resolved localIP via POST /v1/tunnels/create.
func (c *PlayitClient) EnsureTunnelWithLocalIP(ctx context.Context, secret string, localIP string, localPort int, proto string, name string) (*PlayitAgentTunnel, error) {
	return c.EnsureTunnelWithSpec(ctx, secret, localIP, localPort, proto, "", name)
}
