package control

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/smyllet/matrixled-ssr/renderer/internal/registry"
)

// Path is where the platform accepts renderers, below its base URL.
const Path = "/api/v1/renderer/control"

const (
	// maxMessageSize bounds a sync.full, which grows with the devices. The
	// default of the library, 32 KiB, is reached with about a hundred of them.
	maxMessageSize = 16 << 20

	handshakeTimeout = 10 * time.Second
	writeTimeout     = 10 * time.Second
	closeTimeout     = 2 * time.Second

	// A silently dead link is noticed in 50 seconds at most. TCP alone would
	// take much longer, and the pings of the platform only tell the platform.
	pingInterval = 30 * time.Second
	pingTimeout  = 20 * time.Second

	// The random part comes on top: the longest delay is 30 seconds.
	firstDelay   = time.Second
	longestDelay = 24 * time.Second
)

// Close codes after which connecting again is useless.
const (
	closeHelloRefused websocket.StatusCode = 4000
	closeSuperseded   websocket.StatusCode = 4001
	closeRevoked      websocket.StatusCode = 4003
)

// Refused is a final answer of the platform.
type Refused struct {
	Cause string
	// Superseded tells that another instance of the same renderer took over.
	Superseded bool
}

func (r *Refused) Error() string { return "refused by the platform: " + r.Cause }

var (
	errDeadLink = errors.New("the platform no longer answers the pings")
	errStopping = errors.New("renderer stopping")
)

// Client keeps a connection to the platform open.
type Client struct {
	// URL is the whole address, Path included. It holds no credential.
	URL   string
	Token string
	Hello Hello
	// Apply receives each valid registry, in order. It must not block: nothing is
	// read meanwhile, the pings of the platform included.
	Apply func(*registry.Registry)
	// Contact is called when the platform answers a ping, provided that the last
	// registry it sent on this connection was applied. Otherwise the answer says
	// nothing of the registry in use, which may hold a revoked device.
	Contact func()
	Log     *slog.Logger
	// Transport is optional.
	Transport http.RoundTripper
}

// Run connects, and connects again, until ctx is done or the platform refuses for
// good. It returns nil in the first case, a *Refused in the second, even when ctx is
// done at the same time.
func (c *Client) Run(ctx context.Context) error {
	attempt := 0
	for {
		err := c.connect(ctx, func() { attempt = 0 })
		if refused, ok := errors.AsType[*Refused](err); ok {
			return refused
		}
		if ctx.Err() != nil {
			return nil
		}
		delay := retryDelay(attempt, rand.Float64())
		attempt++
		c.Log.Warn("no connection to the platform", "reason", err, "retry_in", delay.Round(time.Millisecond))
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
	}
}

// retryDelay doubles from one attempt to the next, plus up to a quarter so that
// renderers do not all come back at once. random is in [0, 1).
func retryDelay(attempt int, random float64) time.Duration {
	delay := firstDelay
	for range attempt {
		delay = min(2*delay, longestDelay)
		if delay == longestDelay {
			break
		}
	}
	return delay + time.Duration(random*float64(delay)/4)
}

// connect runs one connection, and returns why it ended.
func (c *Client) connect(ctx context.Context, synced func()) error {
	conn, err := c.dial(ctx)
	if err != nil {
		return err
	}
	defer conn.CloseNow()
	conn.SetReadLimit(maxMessageSize)

	// Cancelling a read cuts the connection. This context does not follow ctx, so
	// that the platform is told when the renderer stops.
	connCtx, cut := context.WithCancelCause(context.WithoutCancel(ctx))
	var upToDate atomic.Bool // the last registry received was applied
	helpers := make(chan struct{}, 2)
	defer func() {
		cut(nil)
		<-helpers
		<-helpers
	}()
	go func() {
		defer func() { helpers <- struct{}{} }()
		watchLink(connCtx, conn, cut, func() {
			if upToDate.Load() {
				c.Contact()
			}
		})
	}()
	go func() {
		defer func() { helpers <- struct{}{} }()
		select {
		case <-connCtx.Done():
		case <-ctx.Done():
			timeout := time.AfterFunc(closeTimeout, func() { cut(errStopping) })
			defer timeout.Stop()
			conn.Close(websocket.StatusGoingAway, errStopping.Error())
		}
	}()

	hello, err := encodeHello(c.Hello)
	if err != nil {
		return err
	}
	writeCtx, cancelWrite := context.WithTimeout(connCtx, writeTimeout)
	defer cancelWrite()
	if err := conn.Write(writeCtx, websocket.MessageText, hello); err != nil {
		return fmt.Errorf("sending %s: %w", typeHello, err)
	}
	c.Log.Info("connected to the platform")

	for {
		kind, data, err := conn.Read(connCtx)
		if err != nil {
			return readError(connCtx, err)
		}
		if kind != websocket.MessageText {
			c.Log.Warn("message from the platform ignored", "reason", "not a text message")
			continue
		}
		if c.receive(data, &upToDate) {
			synced()
		}
	}
}

func (c *Client) dial(ctx context.Context) (*websocket.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()
	conn, response, err := websocket.Dial(ctx, c.URL, &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": {"Bearer " + c.Token}},
		HTTPClient: &http.Client{
			Transport: c.Transport,
			// The token only goes to the configured address.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	})
	if err != nil && response != nil && response.StatusCode == http.StatusUnauthorized {
		return nil, &Refused{Cause: "the token is unknown (HTTP 401)"}
	}
	return conn, err
}

// receive applies a message, and tells whether it was a valid registry. Whatever
// is wrong with a message leaves both the registry and the connection in place.
func (c *Client) receive(data []byte, upToDate *atomic.Bool) bool {
	message, err := decodeEnvelope(data)
	if err != nil {
		c.Log.Warn("message from the platform ignored", "reason", err)
		return false
	}
	log := c.Log.With("type", message.Type, "id", message.ID)
	if message.Type != typeSyncFull {
		log.Warn("message from the platform ignored", "reason", "unknown type")
		return false
	}
	received, err := registry.Decode(message.Payload)
	if err != nil {
		upToDate.Store(false)
		log.Error("registry rejected, the current one is kept", "reason", err)
		return false
	}
	c.Apply(received)
	upToDate.Store(true)
	log.Info("registry applied", "devices", len(received.Devices()), "scenes", received.SceneCount())
	return true
}

// watchLink cuts the connection when a ping gets no answer, and reports the others.
func watchLink(ctx context.Context, conn *websocket.Conn, cut context.CancelCauseFunc, answered func()) {
	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
		err := conn.Ping(pingCtx)
		cancel()
		if errors.Is(err, context.DeadlineExceeded) {
			cut(errDeadLink)
		}
		if err != nil {
			return // Closed otherwise: the read tells why.
		}
		answered()
	}
}

// readError turns the end of a connection into its cause.
func readError(ctx context.Context, err error) error {
	closed, ok := errors.AsType[websocket.CloseError](err)
	if !ok {
		if cause := context.Cause(ctx); cause != nil {
			return cause
		}
		return err
	}
	var cause string
	switch closed.Code {
	case closeHelloRefused:
		cause = typeHello + " is not acceptable"
	case closeSuperseded:
		cause = "replaced by a newer connection of the same renderer"
	case closeRevoked:
		cause = "the token was revoked"
	default:
		return err
	}
	if closed.Reason != "" {
		cause += ": " + closed.Reason
	}
	return &Refused{
		Cause:      fmt.Sprintf("%s (close code %d)", cause, closed.Code),
		Superseded: closed.Code == closeSuperseded,
	}
}
