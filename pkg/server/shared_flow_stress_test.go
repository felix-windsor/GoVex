package server

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/govex-go/govex/pkg/flow"
	goxrt "github.com/govex-go/govex/pkg/runtime"
)

// stressComp mutates private state inside its handler, the exact state the #134
// race read from the writer's goroutine, and can also write the shared flow
// from that same handler, so writers and handlers overlap in many ways at once.
type stressComp struct {
	ctx    *goxrt.Context
	shared *flow.Handle[int]
	local  []int
	writes bool
}

func (c *stressComp) Render(w io.Writer) error {
	c.shared.Sync()
	id := c.ctx.NextEventID()
	c.ctx.RegisterHandler(id, func([]any) {
		for i := 0; i < 100; i++ {
			c.local = append(c.local, i)
		}
		if c.writes {
			for i := 0; i < 25; i++ {
				c.shared.Ctrl.Mutate(func(n *int) { *n++ })
			}
		}
	})
	_, err := fmt.Fprintf(w, "<p>shared:%d local:%d</p>", c.shared.Data, len(c.local))
	return err
}

// TestSharedFlowWriteIsolationStress reproduces the #134 scenario harder than
// one writer and one slow handler: four live tabs click a handler that mutates
// private state, two of them also write the shared flow from inside their
// handlers, and an outside goroutine writes the same flow the whole time.
// Renders must only run on each session's own worker; go test -race reports
// any render or state access from a writer's goroutine.
func TestSharedFlowWriteIsolationStress(t *testing.T) {
	const (
		sessions = 4
		clicks   = 15
		mutates  = 25
		external = 400
	)
	total := external + 2*(clicks+1)*mutates // the settle click runs the handler too
	var dialed int32
	shared := flow.DefineShared("verify-shared-write-stress", 0)
	app := New("T", func(ctx *goxrt.Context) goxrt.Component {
		return &stressComp{
			ctx:    ctx,
			shared: shared.Use(ctx),
			writes: atomic.AddInt32(&dialed, 1) <= 2,
		}
	})
	ts := httptest.NewServer(app)
	defer ts.Close()

	var conns []net.Conn
	var readers []*bufio.Reader
	for i := 0; i < sessions; i++ {
		conn, br := dialTestWS(t, ts.URL)
		defer conn.Close()
		conns = append(conns, conn)
		readers = append(readers, br)
		if msg := readTestWSMessage(t, br); !strings.Contains(msg.HTML, "shared:0 local:0") {
			t.Fatalf("session %d: unexpected initial HTML: %s", i, msg.HTML)
		}
	}

	// An outside goroutine writes the shared flow while every tab clicks.
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		writer := shared.Use(goxrt.NewContext())
		for i := 0; i < external; i++ {
			writer.Ctrl.Mutate(func(n *int) { *n++ })
		}
	}()

	for i := 1; i <= clicks; i++ {
		for _, conn := range conns {
			sendTestWSMessage(t, conn, clientMessage{Type: "event", ID: "evt_1", Seq: uint64(i)})
		}
	}
	wg.Wait()

	// One more click per tab after every write landed: its render must show the
	// final shared value and its own full local state.
	for i, conn := range conns {
		sendTestWSMessage(t, conn, clientMessage{Type: "event", ID: "evt_1", Seq: uint64(clicks + 1)})
		_ = conns[i].SetReadDeadline(time.Now().Add(10 * time.Second))
	}
	for i, br := range readers {
		// Block until the last patch: every shared write wakes each subscriber,
		// so the message that shows the totals arrives once all clicks landed.
		_ = conns[i].SetReadDeadline(time.Now().Add(10 * time.Second))
		want := fmt.Sprintf("shared:%d local:%d", total, (clicks+1)*100)
		var html string
		for !strings.Contains(html, want) {
			html = readTestWSMessage(t, br).HTML
		}
		if !strings.Contains(html, want) {
			t.Fatalf("session %d: expected %q after the clicks and shared writes, got %s", i, want, html)
		}
	}
}

// blockedComp parks the session worker inside an event handler until released.
type blockedComp struct {
	ctx     *goxrt.Context
	shared  *flow.Handle[int]
	private int
	entered chan struct{}
	release chan struct{}
}

func (c *blockedComp) Render(w io.Writer) error {
	c.shared.Sync()
	c.ctx.RegisterHandler("slow", func([]any) {
		c.private++
		close(c.entered)
		<-c.release
		c.private++
	})
	_, err := fmt.Fprintf(w, "<p>private:%d shared:%d</p>", c.private, c.shared.Data)
	return err
}

// TestSharedFlowUpdateQueueOverflow walks the fallback path of the #155 fix:
// while a subscriber's worker is parked inside a handler, more writes arrive
// than the update queue holds, so Update refuses and notifyShared marks the
// subscriber dirty directly from the writer's goroutine. That may only wake
// the subscriber's worker; go test -race reports any render from the writer.
func TestSharedFlowUpdateQueueOverflow(t *testing.T) {
	const writes = 1500 // above wsUpdateQueueLimit (1024)
	shared := flow.DefineShared("verify-shared-queue-overflow", 0)
	compCh := make(chan *blockedComp, 1)
	app := New("T", func(ctx *goxrt.Context) goxrt.Component {
		c := &blockedComp{
			ctx:     ctx,
			shared:  shared.Use(ctx),
			entered: make(chan struct{}),
			release: make(chan struct{}),
		}
		compCh <- c
		return c
	})
	ts := httptest.NewServer(app)
	defer ts.Close()

	conn, br := dialTestWS(t, ts.URL)
	defer conn.Close()
	_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	comp := <-compCh
	if msg := readTestWSMessage(t, br); !strings.Contains(msg.HTML, "private:0 shared:0") {
		t.Fatalf("unexpected initial HTML: %s", msg.HTML)
	}

	sendTestWSMessage(t, conn, clientMessage{Type: "event", ID: "slow", Seq: 1})
	select {
	case <-comp.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("slow handler did not start")
	}

	writer := shared.Use(goxrt.NewContext())
	for i := 0; i < writes; i++ {
		writer.Ctrl.Mutate(func(n *int) { *n++ })
	}
	close(comp.release)

	want := fmt.Sprintf("private:2 shared:%d", writes)
	var html string
	for i := 0; i < 10 && !strings.Contains(html, want); i++ {
		html = readTestWSMessage(t, br).HTML
	}
	if !strings.Contains(html, want) {
		t.Fatalf("expected %q after the queue overflowed, got %s", want, html)
	}
}
