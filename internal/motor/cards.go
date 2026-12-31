package motor

// The engine has no network. For cards of other computers it offers ports on
// itself, and the server brings the connections: it leaves some waiting at a
// socket in the shared folder, each for one port. So the engine reaches exactly
// the cards that were entered, and nothing else.

import (
	"context"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// CardPorts is how many cards of other computers can take part.
const CardPorts = 8

const (
	cardSocket    = "karten.sock"
	firstCardPort = 50101
)

// CardAddress is where the engine finds the card with this number.
func CardAddress(number int) string {
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(firstCardPort+number))
}

// ServeCards opens the ports beside the engine until ctx ends.
func ServeCards(ctx context.Context, dir string, mode os.FileMode) {
	path := filepath.Join(dir, cardSocket)
	os.Remove(path) // left over, missing is fine
	waiting, err := net.Listen("unix", path)
	if err == nil {
		err = os.Chmod(path, mode)
	}
	if err != nil {
		log.Printf("no cards of other computers: %v", err)
		return
	}
	context.AfterFunc(ctx, func() { waiting.Close() })
	var parked [CardPorts]chan net.Conn
	for i := range parked {
		parked[i] = make(chan net.Conn, 1)
		port, err := net.Listen("tcp", CardAddress(i))
		if err != nil {
			log.Printf("port for a card: %v", err)
			continue
		}
		context.AfterFunc(ctx, func() { port.Close() })
		go func() {
			for {
				c, err := port.Accept()
				if err != nil {
					return
				}
				go connect(c, parked[i])
			}
		}()
	}
	for {
		c, err := waiting.Accept()
		if err != nil {
			return
		}
		go func() {
			var number [1]byte
			c.SetReadDeadline(time.Now().Add(5 * time.Second))
			if _, err := io.ReadFull(c, number[:]); err != nil || int(number[0]) >= CardPorts {
				c.Close()
				return
			}
			c.SetReadDeadline(time.Time{})
			line := parked[number[0]]
			for {
				select {
				case line <- c:
					return
				case old := <-line: // the server has started again
					old.Close()
				}
			}
		}()
	}
}

// connect gives a connection of the engine to the next waiting one.
func connect(engine net.Conn, line chan net.Conn) {
	late := time.After(10 * time.Second)
	for {
		select {
		case way := <-line:
			if _, err := way.Write([]byte{1}); err != nil { // its server is gone
				way.Close()
				continue
			}
			join(engine, way)
		case <-late:
			engine.Close()
		}
		return
	}
}

func join(a, b net.Conn) {
	done := make(chan struct{}, 2)
	pass := func(to, from net.Conn) {
		io.Copy(to, from) // an end is normal here
		done <- struct{}{}
	}
	go pass(a, b)
	go pass(b, a)
	<-done
	a.Close()
	b.Close()
	<-done
}

// OfferCard keeps one connection waiting at the engine for the card with this
// number and calls use when the engine takes it. It returns when ctx ends.
func OfferCard(ctx context.Context, dir string, number int, use func(net.Conn)) {
	for ctx.Err() == nil {
		c, err := (&net.Dialer{}).DialContext(ctx, "unix", filepath.Join(dir, cardSocket))
		if err != nil { // the engine is not there or too old
			select {
			case <-ctx.Done():
			case <-time.After(2 * time.Second):
			}
			continue
		}
		stop := context.AfterFunc(ctx, func() { c.Close() })
		var taken [1]byte
		_, err = c.Write([]byte{byte(number)})
		if err == nil {
			_, err = io.ReadFull(c, taken[:])
		}
		stop()
		if err != nil {
			c.Close()
			select {
			case <-ctx.Done():
			case <-time.After(time.Second):
			}
			continue
		}
		go use(c)
	}
}
