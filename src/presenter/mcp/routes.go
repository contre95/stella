// Package mcp mounts Stella's MCP tool server — implemented per feature,
// alongside that feature's HTTP handlers (see cards.NewMCPServer) — onto the
// Fiber app over the StreamableHTTP transport.
package mcp

import (
	"net/http"
	"sync"

	"github.com/contre95/stella/src/features/auth"
	"github.com/contre95/stella/src/features/cards"
	adaptor "github.com/gofiber/adaptor/v2"
	"github.com/gofiber/fiber/v2"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// HTTPRegistrar implements hosting.RouteRegistrar, mounting the MCP server
// at /mcp on the Fiber app using the StreamableHTTP transport.
type HTTPRegistrar struct {
	handler http.Handler
}

// NewHTTPRegistrar builds an HTTPRegistrar that authenticates each request via
// authSvc and dispatches MCP tool calls as the token-owning user, limited to
// the token's scopes. The transport is stateless so that every request is
// served according to the token it carries, never an earlier session's.
func NewHTTPRegistrar(name, version string, cardsService *cards.Service, authSvc *auth.Service) *HTTPRegistrar {
	var mu sync.Mutex
	servers := make(map[string]*mcpsdk.Server) // keyed by user ID and scopes

	mcpHandler := mcpsdk.NewStreamableHTTPHandler(func(r *http.Request) *mcpsdk.Server {
		userID, scopes := auth.MCPIdentityFromContext(r.Context())
		if userID == "" {
			return nil
		}
		key := userID + " " + scopes.String()
		mu.Lock()
		defer mu.Unlock()
		srv, ok := servers[key]
		if !ok {
			srv = cards.NewMCPServer(name, version, cardsService, userID, scopes)
			servers[key] = srv
		}
		return srv
	}, &mcpsdk.StreamableHTTPOptions{Stateless: true})

	handler := authSvc.MCPBearerMiddleware(http.StripPrefix("/mcp", mcpHandler))
	return &HTTPRegistrar{handler: handler}
}

// RegisterRoutes mounts the MCP handler at /mcp and /mcp/*.
func (h *HTTPRegistrar) RegisterRoutes(app *fiber.App) {
	adapted := adaptor.HTTPHandler(h.handler)
	app.All("/mcp", adapted)
	app.All("/mcp/*", adapted)
}
