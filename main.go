package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// -------- ENUMS --------
type EventType string
type CommunicationType string
type ActionType string

const (
	Unicast   CommunicationType = "UNICAST"
	Broadcast CommunicationType = "BROADCAST"
	Multicast CommunicationType = "MULTICAST"
	Received  CommunicationType = "RECEIVED"

	EventScheduling   EventType = "SCHEDULING"
	EventStateUpdate  EventType = "STATE_UPDATE"
	EventMetricUpdate EventType = "METRIC_UPDATE"
	EventHandshake    EventType = "HANDSHAKE"
	EventDiscovery    EventType = "DISCOVERY"
	EventError        EventType = "ERROR"

	ActionNone        ActionType = "NONE"
	ActionUpdateState ActionType = "UPDATE_STATE"
	ActionReroute     ActionType = "REROUTE"
)

// -------- MESSAGE FORMAT --------
type Message struct {
	Event     EventType         `json:"event"`
	Type      CommunicationType `json:"type"`
	Sender    string            `json:"sender"`
	SenderIP  string            `json:"sender_ip"`
	Targets   []string          `json:"targets"`
	Payload   map[string]any    `json:"payload"`
	Timestamp int64             `json:"timestamp"`
	Action    ActionType        `json:"action"`
}

// Global variables
var (
	NODE_NAME string
	NODE_IP   string

	peersLock  sync.RWMutex
	allNodeIPs []string

	peersConfig     string
	refreshInterval = 10 * time.Second
)

// Utility logging
func logf(format string, a ...any) {
	fmt.Printf(format+"\n", a...)
}

// -------- PEER LOADING (CONFIGMAP or ENV) --------
func loadPeersFromFileOrEnv(cfg string) []string {
	if cfg == "" {
		return nil
	}

	// If file is present
	if _, err := os.Stat(cfg); err == nil {
		data, _ := os.ReadFile(cfg)
		lines := strings.Split(string(data), "\n")
		ips := []string{}
		for _, line := range lines {
			ip := strings.TrimSpace(line)
			if ip != "" {
				ips = append(ips, ip)
			}
		}
		return ips
	}

	// else treat as comma separated list
	parts := strings.Split(cfg, ",")
	out := []string{}
	for _, p := range parts {
		if ip := strings.TrimSpace(p); ip != "" {
			out = append(out, ip)
		}
	}
	return out
}

// -------- SENDER FUNCTION --------
func sendToNode(ip string, body []byte) {
	url := "http://" + ip + ":8080/receive"
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Post(url, "application/json", bytes.NewBuffer(body))
	if err != nil {
		logf("ERROR sending to %s: %v", ip, err)
		return
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	logf("Sent to node %s", ip)
}

func sendData(comm CommunicationType, msg Message, targets []string) {
	msg.Type = comm
	msg.Sender = NODE_NAME
	msg.SenderIP = NODE_IP
	msg.Timestamp = time.Now().Unix()

	body, _ := json.Marshal(msg)

	switch comm {
	case Unicast:
		if len(targets) != 1 {
			logf("Unicast requires exactly 1 target")
			return
		}
		sendToNode(targets[0], body)

	case Broadcast:
		peersLock.RLock()
		peers := append([]string{}, allNodeIPs...)
		peersLock.RUnlock()
		for _, ip := range peers {
			if ip != NODE_IP {
				go sendToNode(ip, body)
			}
		}

	case Multicast:
		for _, ip := range targets {
			if ip != NODE_IP {
				go sendToNode(ip, body)
			}
		}
	}
}

// -------- RECEIVE HANDLER --------
func receiveHandler(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var msg Message
	json.Unmarshal(body, &msg)

	logf("\n📥 RECEIVED on %s (%s):", NODE_NAME, NODE_IP)
	out, _ := json.MarshalIndent(msg, "", "  ")
	fmt.Println(string(out))

	w.Write([]byte("OK"))
}

// -------- BROADCAST HANDLER (FOR TESTING) --------
func broadcastHandler(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var msg Message
	json.Unmarshal(body, &msg)

	logf("\n📤 BROADCASTING from %s (%s):", NODE_NAME, NODE_IP)
	out, _ := json.MarshalIndent(msg, "", "  ")
	fmt.Println(string(out))

	sendData(Broadcast, msg, nil)
	w.Write([]byte("OK"))
}

// -------- UNICAST HANDLER (FOR TESTING) --------
func unicastHandler(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var msg Message
	json.Unmarshal(body, &msg)

	if len(msg.Targets) != 1 {
		w.Write([]byte("ERROR: unicast requires exactly 1 target"))
		return
	}

	logf("\n📤 UNICASTING to %s from %s (%s):", msg.Targets[0], NODE_NAME, NODE_IP)
	out, _ := json.MarshalIndent(msg, "", "  ")
	fmt.Println(string(out))

	sendData(Unicast, msg, msg.Targets)
	w.Write([]byte("OK"))
}

// -------- MULTICAST HANDLER (FOR TESTING) --------
func multicastHandler(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var msg Message
	json.Unmarshal(body, &msg)

	if len(msg.Targets) == 0 {
		w.Write([]byte("ERROR: multicast requires at least 1 target"))
		return
	}

	logf("\n📤 MULTICASTING to %v from %s (%s):", msg.Targets, NODE_NAME, NODE_IP)
	out, _ := json.MarshalIndent(msg, "", "  ")
	fmt.Println(string(out))

	sendData(Multicast, msg, msg.Targets)
	w.Write([]byte("OK"))
}

// -------- PEER REFRESHER --------
func refreshPeers(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(refreshInterval):
			peers := loadPeersFromFileOrEnv(peersConfig)
			if peers != nil {
				peersLock.Lock()
				allNodeIPs = peers
				peersLock.Unlock()
				// Silent refresh - no verbose logging
			}
		}
	}
}

// -------- MAIN --------
func main() {
	flag.StringVar(&peersConfig, "peers", "/etc/node-daemon/peers.txt", "peer IP list")
	flag.Parse()

	NODE_NAME = os.Getenv("NODE_NAME")
	NODE_IP = os.Getenv("NODE_IP")

	logf("Starting daemon on %s (%s)", NODE_NAME, NODE_IP)

	allNodeIPs = loadPeersFromFileOrEnv(peersConfig)
	logf("Initial peers: %v", allNodeIPs)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go refreshPeers(ctx)

	http.HandleFunc("/receive", receiveHandler)
	http.HandleFunc("/broadcast", broadcastHandler)
	http.HandleFunc("/unicast", unicastHandler)
	http.HandleFunc("/multicast", multicastHandler)

	logf("Listening on node network :8080")
	http.ListenAndServe(":8080", nil)
}
