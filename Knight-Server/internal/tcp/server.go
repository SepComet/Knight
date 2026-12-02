// Package tcp 提供基于 TCP + 4 字节大端长度前缀分帧的传输层服务端实现，
// 满足 session.Gate、session.Sender 与 lobby.Sender 接口，用于与 KCP 进行延迟/带宽对照实验。
package tcp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"

	"knight-server/internal/kcp2k"
)

// MaxFrameSize 单帧最大负载（1 MiB），防止异常长度头导致 OOM。
const MaxFrameSize = 1 << 20

const sendQueueSize = 256

// Callbacks TCP 传输层事件回调。
type Callbacks struct {
	OnConnect    func(connID string)
	OnData       func(connID string, data []byte, channel kcp2k.Channel)
	OnDisconnect func(connID string)
	OnError      func(connID string, err error)
}

type clientConn struct {
	id        string
	conn      net.Conn
	sendCh    chan []byte
	closeOnce sync.Once
	onClose   func()
}

func (c *clientConn) close() {
	c.closeOnce.Do(func() {
		close(c.sendCh)
		_ = c.conn.Close()
		if c.onClose != nil {
			c.onClose()
		}
	})
}

// Server TCP 传输层网关（满足 session.Gate / session.Sender / lobby.Sender）。
type Server struct {
	ln     net.Listener
	cb     Callbacks
	nextID atomic.Uint64

	mu     sync.Mutex
	closed bool
	conns  map[string]*clientConn
	wg     sync.WaitGroup
}

// Listen 在指定地址监听 TCP 连接。
func Listen(addr string, cb Callbacks) (*Server, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	return &Server{
		ln:    ln,
		cb:    cb,
		conns: make(map[string]*clientConn),
	}, nil
}

// LocalAddr 返回实际监听地址（测试传 127.0.0.1:0 时使用）。
func (s *Server) LocalAddr() net.Addr {
	return s.ln.Addr()
}

// Run 阻塞接收新连接并驱动读写循环，直到调用 Stop。
func (s *Server) Run() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			s.mu.Lock()
			closed := s.closed
			s.mu.Unlock()
			if closed {
				return
			}
			if s.cb.OnError != nil {
				s.cb.OnError("", err)
			}
			continue
		}

		if tcpConn, ok := conn.(*net.TCPConn); ok {
			_ = tcpConn.SetNoDelay(true)
		}

		id := fmt.Sprintf("tcp-%d", s.nextID.Add(1))
		cc := &clientConn{
			id:     id,
			conn:   conn,
			sendCh: make(chan []byte, sendQueueSize),
		}
		cc.onClose = func() {
			s.mu.Lock()
			delete(s.conns, id)
			s.mu.Unlock()
			if s.cb.OnDisconnect != nil {
				s.cb.OnDisconnect(id)
			}
		}

		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			_ = conn.Close()
			return
		}
		s.conns[id] = cc
		s.mu.Unlock()

		if s.cb.OnConnect != nil {
			s.cb.OnConnect(id)
		}

		s.wg.Add(2)
		go func() {
			defer s.wg.Done()
			s.writeLoop(cc)
		}()
		go func() {
			defer s.wg.Done()
			s.readLoop(cc)
		}()
	}
}

func (s *Server) readLoop(cc *clientConn) {
	defer cc.close()
	for {
		payload, err := ReadFrame(cc.conn)
		if err != nil {
			if !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) && s.cb.OnError != nil {
				s.cb.OnError(cc.id, err)
			}
			return
		}
		if s.cb.OnData != nil {
			s.cb.OnData(cc.id, payload, kcp2k.ChannelReliable)
		}
	}
}

func (s *Server) writeLoop(cc *clientConn) {
	defer cc.close()
	for pkt := range cc.sendCh {
		if err := WriteFrame(cc.conn, pkt); err != nil {
			if !errors.Is(err, net.ErrClosed) && s.cb.OnError != nil {
				s.cb.OnError(cc.id, err)
			}
			return
		}
	}
}

// Send 非阻塞入队发送一帧数据（忽略 channel 参数，TCP 统一有序可靠传输）。
func (s *Server) Send(connID string, data []byte, _ kcp2k.Channel) {
	s.mu.Lock()
	cc, ok := s.conns[connID]
	s.mu.Unlock()
	if !ok {
		return
	}

	cp := make([]byte, len(data))
	copy(cp, data)

	defer func() {
		// 并发 close 竞态下向已关闭 channel 发送会 panic，静默兜底
		_ = recover()
	}()
	select {
	case cc.sendCh <- cp:
	default:
		// 发送队列满：断开慢连接，避免阻塞业务 goroutine
		cc.close()
	}
}

// Disconnect 主动断开指定连接。
func (s *Server) Disconnect(connID string) {
	s.mu.Lock()
	cc, ok := s.conns[connID]
	s.mu.Unlock()
	if ok {
		cc.close()
	}
}

// Stop 关闭监听与全部活跃连接，并等待收发 goroutine 退出。
func (s *Server) Stop() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	conns := make([]*clientConn, 0, len(s.conns))
	for _, cc := range s.conns {
		conns = append(conns, cc)
	}
	s.mu.Unlock()

	_ = s.ln.Close()
	for _, cc := range conns {
		cc.close()
	}
	s.wg.Wait()
}

// WriteFrame 写入 4 字节大端长度头 + 载荷。
func WriteFrame(w io.Writer, data []byte) error {
	if len(data) > MaxFrameSize {
		return fmt.Errorf("frame too large: %d > %d", len(data), MaxFrameSize)
	}
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(data)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	_, err := w.Write(data)
	return err
}

// ReadFrame 读取 4 字节大端长度头 + 载荷。
func ReadFrame(r io.Reader) ([]byte, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(hdr[:])
	if n > MaxFrameSize {
		return nil, fmt.Errorf("frame too large: %d > %d", n, MaxFrameSize)
	}
	buf := make([]byte, n)
	if n > 0 {
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
	}
	return buf, nil
}
