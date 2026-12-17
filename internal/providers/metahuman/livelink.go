// Package metahuman is the Unreal / MetaHuman face sink for the native pipeline.
//
// Nuance Live cannot drive MetaHumans: it delivers a finished video+audio
// WebRTC stream of its own licensed personas. To use Epic MetaHumans you must
// run the native provider and push ARKit-52 blendshapes into Unreal via Live Link
// (same approach used by Estuary, Convai, NPSync, and similar SDKs).
//
// This file defines the FaceDriver contract + a UDP Live Link stub. Replace
// EncodeFrame with a real Live Link / CBOR packet encoder when you wire UE.
package metahuman

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/asharksfishbowl/AI-Avatar-Trainer/internal/providers"
)

// Config for the Live Link UDP sink.
type Config struct {
	Host    string
	Port    int
	Subject string // Live Link subject name; MetaHuman Face_AnimBP binds to this
}

// LiveLinkSink pushes ARKit-52 weights toward Unreal Engine.
type LiveLinkSink struct {
	addr    *net.UDPAddr
	conn    *net.UDPConn
	subject string
	mu      sync.Mutex
	closed  bool
}

// NewLiveLinkSink dials the Unreal Live Link receiver.
func NewLiveLinkSink(cfg Config) (*LiveLinkSink, error) {
	host := cfg.Host
	if host == "" {
		host = "127.0.0.1"
	}
	port := cfg.Port
	if port == 0 {
		port = 11111
	}
	addr, err := net.ResolveUDPAddr("udp", fmt.Sprintf("%s:%d", host, port))
	if err != nil {
		return nil, err
	}
	conn, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		return nil, err
	}
	subject := cfg.Subject
	if subject == "" {
		subject = "AvatarTrainer"
	}
	return &LiveLinkSink{addr: addr, conn: conn, subject: subject}, nil
}

// PushFrame implements providers.FaceDriver.
// Payload is intentionally a simple JSON line for scaffolding; swap for a
// production Live Link binary/CBOR encoder before shipping.
func (s *LiveLinkSink) PushFrame(ctx context.Context, t time.Duration, weights map[string]float32) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return fmt.Errorf("metahuman: sink closed")
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	// Placeholder framing — real Live Link uses Unreal's protocol.
	frame := fmt.Sprintf(`{"subject":%q,"t_ms":%d,"weights":%s}`+"\n",
		s.subject, t.Milliseconds(), mustJSONWeights(weights))
	_, err := s.conn.Write([]byte(frame))
	return err
}

func (s *LiveLinkSink) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true
	return s.conn.Close()
}

// Ensure interface compliance.
var _ providers.FaceDriver = (*LiveLinkSink)(nil)

func mustJSONWeights(weights map[string]float32) string {
	if len(weights) == 0 {
		return "{}"
	}
	buf := "{"
	first := true
	for k, v := range weights {
		if !first {
			buf += ","
		}
		first = false
		buf += fmt.Sprintf("%q:%g", k, v)
	}
	buf += "}"
	return buf
}

// ARKit52Names is the standard 52-curve set MetaHuman Face_AnimBP expects.
// Keep this list as the interchange contract between lip-sync and Unreal.
var ARKit52Names = []string{
	"eyeBlinkLeft", "eyeLookDownLeft", "eyeLookInLeft", "eyeLookOutLeft", "eyeLookUpLeft", "eyeSquintLeft", "eyeWideLeft",
	"eyeBlinkRight", "eyeLookDownRight", "eyeLookInRight", "eyeLookOutRight", "eyeLookUpRight", "eyeSquintRight", "eyeWideRight",
	"jawForward", "jawLeft", "jawRight", "jawOpen",
	"mouthClose", "mouthFunnel", "mouthPucker", "mouthLeft", "mouthRight",
	"mouthSmileLeft", "mouthSmileRight", "mouthFrownLeft", "mouthFrownRight",
	"mouthDimpleLeft", "mouthDimpleRight", "mouthStretchLeft", "mouthStretchRight",
	"mouthRollLower", "mouthRollUpper", "mouthShrugLower", "mouthShrugUpper",
	"mouthPressLeft", "mouthPressRight", "mouthLowerDownLeft", "mouthLowerDownRight",
	"mouthUpperUpLeft", "mouthUpperUpRight",
	"browDownLeft", "browDownRight", "browInnerUp", "browOuterUpLeft", "browOuterUpRight",
	"cheekPuff", "cheekSquintLeft", "cheekSquintRight",
	"noseSneerLeft", "noseSneerRight",
	"tongueOut",
}
