package main

import (
	"encoding/json"
	"os"
	"strings"
)

// parseArgs reads the client id and the debug flag, as the bridges before it
// did: -debug, --debug, -d or DISCORD_RPC_DEBUG=1 turn tracing on, and an id
// of digits names the Discord application.
func parseArgs() (clientID string, debug bool) {
	clientID = defaultClientID
	if id := os.Getenv("DISCORD_CLIENT_ID"); id != "" {
		clientID = id
	}
	debug = os.Getenv("DISCORD_RPC_DEBUG") == "1"

	for _, arg := range os.Args[1:] {
		switch strings.ToLower(arg) {
		case "-debug", "--debug", "-d":
			debug = true
			continue
		}
		if len(arg) >= 17 && len(arg) <= 20 && isDigits(arg) {
			clientID = arg
		}
	}
	return clientID, debug
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func jsonOf(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

func decodeJSON(b []byte, into any) error {
	return json.Unmarshal(b, into)
}
