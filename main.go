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

type Message struct {
	Event     string                 `json:"event"`
	Type      string                 `json:"type"`
	Sender    string                 `json:"sender"`
	Targets   []string               `json:"targets"`
	Payload   map[string]interface{} `json:"payload"`
	Timestamp int64                  `json:"timestamp"`
}

var NODE_NAME = os.Getenv("NODE_NAME")

func buildMessage(event, msgType string, targets []string, payload map[string]interface{}) Message {
	return Message{
		Event:     event,
		Type:      msgType,
		Sender:    NODE_NAME,
		Targets:   targets,
		Payload:   payload,
		Timestamp: time.Now().Unix(),
	}
}

func sendData(msg Message, commType string, targetNodes []string) {
	body, _ := json.Marshal(msg)

	for _, node := range targetNodes {
		if commType == "UNICAST" && node != targetNodes[0] {
			continue
		}

		url := fmt.Sprintf("http://%s:8080/receive", node)
		http.Post(url, "application/json", bytes.NewBuffer(body))
	}
}

func receiveHandler(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)

	var msg Message
	json.Unmarshal(body, &msg)

	fmt.Println("\n📥 RECEIVED ON:", NODE_NAME)
	out, _ := json.MarshalIndent(msg, "", "  ")
	fmt.Println(string(out))

	w.Write([]byte("OK"))
}

func main() {
	fmt.Println("P2P Daemon running on:", NODE_NAME)

	http.HandleFunc("/receive", receiveHandler)

	http.ListenAndServe(":8080", nil)
}
