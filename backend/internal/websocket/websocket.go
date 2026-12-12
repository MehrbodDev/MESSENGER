package websocket

import (
    "context"
    "errors"
    "net/http"
    "strings"
    "time"
    "sync"

    ws "github.com/gorilla/websocket"
)

type SessionValidator interface {
    ValidateAccessToken(ctx context.Context, accessToken string) error
}

type Config struct {
    AllowedOrigins    []string
    MaxMessageSize    int
    WriteDeadline     time.Duration
    ReadDeadline      time.Duration
    PingInterval      time.Duration
    SessionValidator  SessionValidator
}

type Gateway struct {
    config           *Config
    upgrader         *ws.Upgrader
    sessionValidator SessionValidator
    running          bool
    mutex           sync.RWMutex
    stopChan        chan struct{}
}

func NewGateway(config *Config) (*Gateway, error) {
    if config == nil {
        return nil, errors.New("config cannot be nil")
    }
    if config.SessionValidator == nil {
        return nil, errors.New("session validator cannot be nil")
    }

    return &Gateway{
        config: config,
        upgrader: &ws.Upgrader{
            CheckOrigin: func(r *http.Request) bool {
                return checkOrigin(r, config.AllowedOrigins)
            },
            HandshakeTimeout: 5 * time.Second,
        },
        sessionValidator: config.SessionValidator,
        stopChan: make(chan struct{}),
    }, nil
}

func (g *Gateway) Handler(w http.ResponseWriter, r *http.Request) {
    if err := g.authenticateRequest(r); err != nil {
        http.Error(w, err.Error(), http.StatusUnauthorized)
        return
    }

    conn, err := g.upgrader.Upgrade(w, r, nil)
    if err != nil {
        http.Error(w, "Failed to upgrade", http.StatusInternalServerError)
        return
    }
    defer conn.Close()

    go g.handleConnection(r.Context(), conn)
}

func (g *Gateway) authenticateRequest(r *http.Request) error {
    authHeader := r.Header.Get("Authorization")
    if authHeader == "" {
        return errors.New("authorization header required")
    }

    if len(authHeader) < 7 || !strings.EqualFold(authHeader[:7], "Bearer ") {
        return errors.New("invalid authorization header format")
    }

    accessToken := strings.TrimSpace(authHeader[7:])
    if accessToken == "" {
        return errors.New("access token required")
    }

    return g.sessionValidator.ValidateAccessToken(r.Context(), accessToken)
}

func checkOrigin(r *http.Request, allowedOrigins []string) bool {
    if len(allowedOrigins) == 0 {
        return true
    }

    origin := r.Header.Get("Origin")
    if origin == "" {
        return false
    }

    for _, allowed := range allowedOrigins {
        if origin == allowed {
            return true
        }
    }

    return false
}

func (g *Gateway) handleConnection(ctx context.Context, conn *ws.Conn) {
    defer conn.Close()

    conn.SetReadLimit(int64(g.config.MaxMessageSize))
    if g.config.WriteDeadline > 0 {
        conn.SetWriteDeadline(time.Now().Add(g.config.WriteDeadline))
    }
    if g.config.ReadDeadline > 0 {
        conn.SetReadDeadline(time.Now().Add(g.config.ReadDeadline))
    }

    conn.SetPongHandler(func(appData string) error {
        if g.config.ReadDeadline > 0 {
            conn.SetReadDeadline(time.Now().Add(g.config.ReadDeadline))
        }
        return nil
    })

    go g.pingHandler(conn)
    go g.readLoop(ctx, conn)
}

func (g *Gateway) pingHandler(conn *ws.Conn) {
    ticker := time.NewTicker(g.config.PingInterval)
    defer ticker.Stop()

    for {
        select {
        case <-g.stopChan:
            return
        case <-ticker.C:
            if err := conn.WriteMessage(ws.PingMessage, []byte{}); err != nil {
                return
            }
        }
    }
}

func (g *Gateway) readLoop(ctx context.Context, conn *ws.Conn) {
    defer conn.Close()

    for {
        select {
        case <-ctx.Done():
            return
        default:
        }

        conn.SetReadDeadline(time.Now().Add(g.config.ReadDeadline))

        messageType, _, err := conn.ReadMessage()
        if err != nil {
            if ws.IsUnexpectedCloseError(err) {
            }
            return
        }

        switch messageType {
        case ws.TextMessage:
            // Phase 4.1: WebSocket protocol foundation established
            // Message handling to be implemented in Phase 4.2
        case ws.BinaryMessage:
            // Binary messages not used in initial implementation
        case ws.PingMessage:
            err := conn.WriteControl(ws.PongMessage, []byte{}, time.Now().Add(g.config.WriteDeadline))
            if err != nil {
                return
            }
        case ws.PongMessage:
            // Received pong
        }
    }
}

func (g *Gateway) Start() error {
    g.mutex.Lock()
    defer g.mutex.Unlock()
    if g.running {
        return errors.New("gateway already running")
    }
    g.running = true
    return nil
}

func (g *Gateway) Stop() {
    g.mutex.Lock()
    defer g.mutex.Unlock()
    if !g.running {
        return
    }
    close(g.stopChan)
    g.running = false
}