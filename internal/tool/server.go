package tool

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// Handler answers a request. callers are the process that connected and
// its ancestors, nearest first, down to the child of pid 1 (launchd or init).
type Handler func(req Request, callers []int) Response

type Server struct {
	listener *net.UnixListener
	closed   chan struct{}
}

const exchangeTimeout = 15 * time.Second

// Start serves handle at path, a socket only the user can connect to. A
// socket left there by a Jun that ended is replaced; one that answers is
// another Jun's, and Start fails.
func Start(path string, handle Handler, subscribe Subscribe) (*Server, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if info, err := os.Lstat(path); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return nil, fmt.Errorf("%s is not a socket", path)
		}
		if conn, err := net.DialTimeout("unix", path, time.Second); err == nil {
			return nil, errors.Join(fmt.Errorf("another Jun serves %s", path), conn.Close())
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return nil, errors.Join(err, listener.Close())
	}
	s := &Server{listener: listener, closed: make(chan struct{})}
	go s.serve(handle, subscribe)
	return s, nil
}

// Close stops serving and removes the socket; connections being answered
// finish on their own, and watches end.
func (s *Server) Close() error {
	close(s.closed)
	return s.listener.Close()
}

func (s *Server) serve(handle Handler, subscribe Subscribe) {
	for {
		conn, err := s.listener.AcceptUnix()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			log.Printf("Jun: agent tools stopped: %v", err)
			return
		}
		go s.answer(conn, handle, subscribe)
	}
}

func (s *Server) answer(conn *net.UnixConn, handle Handler, subscribe Subscribe) {
	defer func() {
		if err := conn.Close(); err != nil {
			log.Printf("Jun: agent tools: %v", err)
		}
	}()
	if err := conn.SetDeadline(time.Now().Add(exchangeTimeout)); err != nil {
		log.Printf("Jun: agent tools: %v", err)
		return
	}
	req, callers, err := receive(conn)
	if err == nil && req.Op == OpWatch {
		if err := streamEvents(conn, subscribe, s.closed); err != nil {
			log.Printf("Jun: agent tools: watch: %v", err)
		}
		return
	}
	resp := Response{}
	if err != nil {
		resp.Error = err.Error()
	} else {
		resp = handle(req, callers)
	}
	if err := json.NewEncoder(conn).Encode(resp); err != nil {
		log.Printf("Jun: agent tools: %v", err)
	}
}

// receive reads the request, and who sent it.
func receive(conn *net.UnixConn) (Request, []int, error) {
	uid, pid, err := peer(conn)
	if err != nil {
		return Request{}, nil, fmt.Errorf("caller: %w", err)
	}
	if uid != uint32(os.Getuid()) {
		return Request{}, nil, errors.New("not your user")
	}
	callers, err := ancestry(pid, parent)
	if err != nil {
		return Request{}, nil, fmt.Errorf("caller: %w", err)
	}
	line, err := bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return Request{}, nil, fmt.Errorf("read request: %w", err)
	}
	var req Request
	if err := json.Unmarshal(line, &req); err != nil {
		return Request{}, nil, errors.New("bad request")
	}
	return req, callers, nil
}

// ancestry is pid and its ancestors, nearest first, ending before pid 1.
func ancestry(pid int, parent func(int) (int, error)) ([]int, error) {
	var chain []int
	for pid > 1 {
		if slices.Contains(chain, pid) {
			return nil, fmt.Errorf("process %d is its own ancestor", pid)
		}
		chain = append(chain, pid)
		next, err := parent(pid)
		if err != nil {
			return nil, fmt.Errorf("parent of process %d: %w", pid, err)
		}
		pid = next
	}
	return chain, nil
}
