package flex

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// DefaultPort is the SmartSDR TCP command port.
const DefaultPort = 4992

// ErrClosed is returned when the connection is closed.
var ErrClosed = errors.New("flex: connection closed")

// Response is the radio's answer to a command.
type Response struct {
	Code uint32
	Text string
}

// OK reports whether the command succeeded.
func (r Response) OK() bool { return r.Code == 0 }

// Client is a connection to the radio's command API.
type Client struct {
	conn    net.Conn
	version string
	handle  string

	writeMu sync.Mutex
	mu      sync.Mutex
	seq     uint32
	pending map[uint32]chan Response
	closed  bool

	status chan Line
	done   chan struct{}
	err    error

	udp     *net.UDPConn // set by StartUDP, guarded by mu
	udpDest *net.UDPAddr
	udpRx   atomic.Uint64 // VITA packets received

	// SmartLink (WAN): the radio's public UDP address. StartUDP then
	// registers with "client udp_register" instead of "client udpport".
	wanUDP *net.UDPAddr
}

// Dial connects to the radio at addr ("host" or "host:port") and waits for
// the version and handle lines.
func Dial(ctx context.Context, addr string) (*Client, error) {
	if _, _, err := net.SplitHostPort(addr); err != nil {
		addr = net.JoinHostPort(addr, fmt.Sprint(DefaultPort))
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	return handshake(ctx, newClient(conn))
}

func newClient(conn net.Conn) *Client {
	return &Client{
		conn:    conn,
		pending: make(map[uint32]chan Response),
		status:  make(chan Line, 256),
		done:    make(chan struct{}),
	}
}

// handshake waits for the version and handle lines and starts reading.
func handshake(ctx context.Context, c *Client) (*Client, error) {
	conn := c.conn
	sc := bufio.NewScanner(conn)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)

	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetReadDeadline(dl)
	} else {
		_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	}
	for c.version == "" || c.handle == "" {
		if !sc.Scan() {
			conn.Close()
			if err := sc.Err(); err != nil {
				return nil, fmt.Errorf("flex: handshake: %w", err)
			}
			return nil, fmt.Errorf("flex: handshake: %w", ErrClosed)
		}
		l, err := ParseLine(sc.Text())
		if err != nil {
			continue
		}
		switch l.Kind {
		case KindVersion:
			c.version = l.Text
		case KindHandle:
			c.handle = l.Handle
		}
	}
	_ = conn.SetReadDeadline(time.Time{})

	go c.readLoop(sc)
	return c, nil
}

// Version returns the protocol version reported by the radio.
func (c *Client) Version() string { return c.version }

// Handle returns the client handle assigned by the radio.
func (c *Client) Handle() string { return c.handle }

// Status delivers status and message lines. It is closed when the
// connection ends.
func (c *Client) Status() <-chan Line { return c.status }

// Done is closed when the connection ends; Err then returns the cause.
func (c *Client) Done() <-chan struct{} { return c.done }

// Err returns the error that ended the connection, if any.
func (c *Client) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

// Command sends a command and waits for its response.
func (c *Client) Command(ctx context.Context, cmd string) (Response, error) {
	ch := make(chan Response, 1)
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return Response{}, ErrClosed
	}
	c.seq++
	seq := c.seq
	c.pending[seq] = ch
	c.mu.Unlock()

	c.writeMu.Lock()
	_, err := c.conn.Write([]byte(FormatCommand(seq, cmd)))
	c.writeMu.Unlock()
	if err != nil {
		c.forget(seq)
		return Response{}, err
	}

	select {
	case r, ok := <-ch:
		if !ok {
			return Response{}, ErrClosed
		}
		return r, nil
	case <-ctx.Done():
		c.forget(seq)
		return Response{}, ctx.Err()
	}
}

// Close ends the connection.
func (c *Client) Close() error {
	err := c.conn.Close()
	<-c.done
	return err
}

func (c *Client) forget(seq uint32) {
	c.mu.Lock()
	delete(c.pending, seq)
	c.mu.Unlock()
}

func (c *Client) readLoop(sc *bufio.Scanner) {
	for sc.Scan() {
		l, err := ParseLine(sc.Text())
		if err != nil {
			continue
		}
		switch l.Kind {
		case KindResponse:
			c.mu.Lock()
			ch := c.pending[l.Seq]
			delete(c.pending, l.Seq)
			c.mu.Unlock()
			if ch != nil {
				ch <- Response{Code: l.Code, Text: l.Text}
			}
		case KindStatus, KindMessage:
			select {
			case c.status <- l:
			default: // slow consumer: drop rather than block the radio link
			}
		}
	}

	c.mu.Lock()
	c.closed = true
	if err := sc.Err(); err != nil && !errors.Is(err, net.ErrClosed) {
		c.err = err
	}
	for seq, ch := range c.pending {
		close(ch)
		delete(c.pending, seq)
	}
	c.mu.Unlock()
	close(c.status)
	close(c.done)
}

// KeepaliveInterval is how often StartKeepalive pings the radio. With
// keepalive enabled the radio expects a ping once per second and drops the
// client after 15 s without one.
const KeepaliveInterval = time.Second

// StartKeepalive enables the radio's keepalive ("keepalive enable") and
// sends "ping" once per second until the connection ends. If this process
// stops responding, the radio disconnects it, which also ends any
// transmission it keyed.
func (c *Client) StartKeepalive(ctx context.Context) error {
	r, err := c.Command(ctx, "keepalive enable")
	if err != nil {
		return err
	}
	if !r.OK() {
		return fmt.Errorf("flex: keepalive enable: %08X %s", r.Code, r.Text)
	}
	go func() {
		t := time.NewTicker(KeepaliveInterval)
		defer t.Stop()
		for {
			select {
			case <-c.Done():
				return
			case <-t.C:
				pctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				_, _ = c.Command(pctx, "ping")
				cancel()
			}
		}
	}()
	return nil
}
