package events

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Channel is the Postgres NOTIFY channel the platform's processes share
// their live events on.
const Channel = "rendimiento_events"

// maxInline is the largest message sent in the NOTIFY itself (Postgres
// allows 8000 bytes); a larger event is stored and only its id is sent.
const maxInline = 7000

// Wire is what the bridge needs from the database (the store).
type Wire interface {
	Notify(ctx context.Context, channel, payload string) error
	// Listen calls fn with each notification on channel until ctx ends or
	// the connection fails.
	Listen(ctx context.Context, channel string, fn func(payload string)) error
	PutEvent(ctx context.Context, payload []byte) (int64, error)
	GetEvent(ctx context.Context, id int64) ([]byte, error)
	PruneEvents(ctx context.Context, before time.Time) error
}

// Bridge joins the hubs of the platform's processes through Postgres, so a
// run's log lines reach the UI from whichever process runs it, and two
// versions overlapping during an update see the same events. Each process
// publishes on its own hub as before; the bridge sends those events out and
// delivers the other processes' events to its hub. A process never gets its
// own events back.
type Bridge struct {
	Hub  *Hub
	Wire Wire
	Log  *slog.Logger

	origin  string
	out     chan wireOut
	dropped atomic.Int64
}

type wireOut struct {
	topic string
	e     Event
}

// message is what travels on the channel: the event itself, or (when too
// large) the id of the row that holds it.
type message struct {
	Origin string          `json:"o"`
	Topic  string          `json:"t"`
	Type   string          `json:"y,omitempty"`
	Data   json.RawMessage `json:"d,omitempty"`
	Ref    int64           `json:"r,omitempty"`
}

// Run relays this process's events and delivers the others' until ctx ends.
func (b *Bridge) Run(ctx context.Context) {
	if b.Log == nil {
		b.Log = slog.Default()
	}
	var id [8]byte
	_, _ = rand.Read(id[:])
	b.origin = hex.EncodeToString(id[:])
	b.out = make(chan wireOut, 1024)
	b.Hub.SetRelay(func(topic string, e Event) {
		select {
		case b.out <- wireOut{topic, e}:
		default: // Postgres is behind: other processes' subscribers refetch on reconnect
			if b.dropped.Add(1)%100 == 1 {
				b.Log.Warn("live events: dropping events for other processes", "dropped", b.dropped.Load())
			}
		}
	})
	defer b.Hub.SetRelay(nil)
	go b.send(ctx)
	for ctx.Err() == nil {
		err := b.Wire.Listen(ctx, Channel, func(p string) { b.receive(ctx, p) })
		if ctx.Err() != nil {
			return
		}
		b.Log.Warn("live events: listening stopped; retrying", "err", err)
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
		}
	}
}

// Origin identifies this process on the channel (set by Run).
func (b *Bridge) Origin() string { return b.origin }

func (b *Bridge) send(ctx context.Context) {
	prune := time.NewTicker(time.Minute)
	defer prune.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-prune.C:
			// A stored event is only needed while it is being delivered.
			if err := b.Wire.PruneEvents(ctx, time.Now().Add(-10*time.Minute)); err != nil {
				b.Log.Warn("live events: pruning stored events", "err", err)
			}
		case o := <-b.out:
			batch := b.gather(ctx, o)
			if err := b.publish(ctx, batch); err != nil {
				b.Log.Warn("live events: sending events to other processes", "events", len(batch), "err", err)
			}
		}
	}
}

// batchWindow is how long the bridge gathers events into one NOTIFY: a
// step's log lines arrive many at a time, and one notification each, sent
// one after another, was what filled the queue.
const batchWindow = 100 * time.Millisecond

// maxBatch bounds the events gathered at once, so a flood is still sent
// in pieces while the queue fills behind it.
const maxBatch = 512

// gather returns first and the events that arrive within batchWindow.
func (b *Bridge) gather(ctx context.Context, first wireOut) []wireOut {
	batch := []wireOut{first}
	window := time.NewTimer(batchWindow)
	defer window.Stop()
	for len(batch) < maxBatch {
		select {
		case <-ctx.Done():
			return batch
		case <-window.C:
			return batch
		case o := <-b.out:
			batch = append(batch, o)
		}
	}
	return batch
}

// maxPayload is the largest NOTIFY the bridge sends (Postgres refuses one
// of 8000 bytes or more).
const maxPayload = 7900

// publish sends a batch of events in as few notifications as fit: one
// message alone, as before (a previous version, during an update, reads
// it), or several as a JSON array of messages.
func (b *Bridge) publish(ctx context.Context, batch []wireOut) error {
	var pack []string
	size := 1 // the array's brackets, with the commas between messages
	flush := func() error {
		defer func() { pack, size = pack[:0], 1 }()
		switch len(pack) {
		case 0:
			return nil
		case 1:
			return b.Wire.Notify(ctx, Channel, pack[0])
		}
		return b.Wire.Notify(ctx, Channel, "["+strings.Join(pack, ",")+"]")
	}
	var errs []error
	for _, o := range batch {
		m, err := b.encode(ctx, o)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if len(pack) > 0 && size+1+len(m) > maxPayload {
			if err := flush(); err != nil {
				errs = append(errs, err)
			}
		}
		pack = append(pack, m)
		size += 1 + len(m)
	}
	if err := flush(); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// encode is one event's message: the event itself or, when larger than
// maxInline, the id of the row PutEvent stored it in.
func (b *Bridge) encode(ctx context.Context, o wireOut) (string, error) {
	data, err := json.Marshal(o.e.Data)
	if err != nil {
		return "", err
	}
	m := message{Origin: b.origin, Topic: o.topic, Type: o.e.Type, Data: data}
	payload, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	if len(payload) > maxInline {
		id, err := b.Wire.PutEvent(ctx, payload)
		if err != nil {
			return "", err
		}
		payload, _ = json.Marshal(message{Origin: b.origin, Topic: o.topic, Ref: id})
	}
	return string(payload), nil
}

func (b *Bridge) receive(ctx context.Context, payload string) {
	if strings.HasPrefix(payload, "[") { // a batch
		var batch []json.RawMessage
		if err := json.Unmarshal([]byte(payload), &batch); err != nil {
			return
		}
		for _, m := range batch {
			b.receiveOne(ctx, m)
		}
		return
	}
	b.receiveOne(ctx, []byte(payload))
}

func (b *Bridge) receiveOne(ctx context.Context, payload []byte) {
	var m message
	if err := json.Unmarshal(payload, &m); err != nil || m.Origin == b.origin {
		return
	}
	if m.Ref != 0 {
		full, err := b.Wire.GetEvent(ctx, m.Ref)
		if err != nil {
			b.Log.Warn("live events: reading a stored event", "id", strconv.FormatInt(m.Ref, 10), "err", err)
			return
		}
		if err := json.Unmarshal(full, &m); err != nil {
			return
		}
	}
	b.Hub.Deliver(m.Topic, Event{Type: m.Type, Data: m.Data})
}
