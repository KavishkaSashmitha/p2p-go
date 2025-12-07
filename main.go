package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

var NODE_NAME = os.Getenv("NODE_NAME")
var NODE_IP = os.Getenv("NODE_IP") // Node's real IP

type Message struct {
	Event     string                 `json:"event"`
	Type      string                 `json:"type"`
	Sender    string                 `json:"sender"`
	SenderIP  string                 `json:"sender_ip"`
	Targets   []string               `json:"targets"`
	Payload   map[string]interface{} `json:"payload"`
	Timestamp int64                  `json:"timestamp"`
}

func buildMessage(event, msgType string, targets []string, payload map[string]interface{}) Message {
	return Message{
		Event:     event,
		Type:      msgType,
		Sender:    NODE_NAME,
		SenderIP:  NODE_IP,
		Targets:   targets,
		Payload:   payload,
		Timestamp: time.Now().Unix(),
	}
}

func sendData(msg Message, targets []string) {
	body, _ := json.Marshal(msg)
	for _, ip := range targets {
		if ip == NODE_IP {
			continue
		}
		_, err := http.Post("http://"+ip+":8080/receive",
			"application/json",
			bytes.NewBuffer(body))
		if err != nil {
			fmt.Println("send error:", err)
		}
	}
}

func receiveHandler(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var msg Message
	_ = json.Unmarshal(body, &msg)

	fmt.Println("\n📥 RECEIVED ON NODE:", NODE_NAME, "(", NODE_IP, ")")
	out, _ := json.MarshalIndent(msg, "", "  ")
	fmt.Println(string(out))

	w.Write([]byte("OK"))
}

func main() {
	fmt.Println("Node Daemon running on:", NODE_NAME, "IP:", NODE_IP)

	http.HandleFunc("/receive", receiveHandler)
	http.ListenAndServe(":8080", nil)
}
