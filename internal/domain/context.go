package domain

type ContextKey string

const (
	UserContextKey         ContextKey = "user"
	APIKeyScopesContextKey ContextKey = "api_key_scopes"
)
