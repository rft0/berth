// Package proto defines what the berth on your PC and the berth on the server
// say to each other over SSH.
//
// The client writes one Request as a JSON line, followed by the raw payload if
// the method has one. The server answers with JSON lines, one Frame each, and
// the last one is a result or an error.
package proto

import "encoding/json"

// Version goes up when an old client and a new server (or the other way
// around) would no longer understand each other.
const Version = 2

// Request is the first line the client sends.
type Request struct {
	Version int             `json:"version"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// Frame types.
const (
	Event  = "event"  // progress for a person, in Text
	Output = "output" // raw bytes, in Data: app logs, apt output
	Result = "result" // the end: the answer is in Value
	Error  = "error"  // the end: Text says why, Data may hold app logs
)

// Frame is one line from the server.
type Frame struct {
	Type  string          `json:"type"`
	Text  string          `json:"text,omitempty"`
	Data  []byte          `json:"data,omitempty"`
	Value json.RawMessage `json:"value,omitempty"`
}

// Params of the simple methods.
type (
	// App names an app.
	App struct {
		App string `json:"app"`
	}
	// Action is a change to an app, with a note on who or what caused it.
	Action struct {
		App     string `json:"app"`
		Trigger string `json:"trigger"`
	}
	// Rollback goes back to a deployment, 0 = the previous version.
	Rollback struct {
		App string `json:"app"`
		ID  int64  `json:"id"`
	}
	// Remove deletes an app.
	Remove struct {
		App     string `json:"app"`
		Volumes bool   `json:"volumes"`
	}
	// Deployments lists history.
	Deployments struct {
		App   string `json:"app"`
		Limit int    `json:"limit"`
	}
	// Logs reads output.
	Logs struct {
		App    string `json:"app"`
		ID     int64  `json:"id"`
		Tail   int    `json:"tail"`
		Follow bool   `json:"follow"`
	}
	// Domain adds or removes a hostname.
	Domain struct {
		App  string `json:"app"`
		Host string `json:"host"`
	}
	// EnvUnset removes a variable.
	EnvUnset struct {
		App     string `json:"app"`
		Key     string `json:"key"`
		Restart bool   `json:"restart"`
	}
	// Volume adds or removes a persistent directory.
	Volume struct {
		App  string `json:"app"`
		Path string `json:"path"`
	}
	// Dashboard turns the web interface on.
	Dashboard struct {
		Host string `json:"host"`
	}
	// Account is somebody who can log in to the dashboard.
	Account struct {
		Name     string `json:"name"`
		Password string `json:"password,omitempty"`
		Admin    bool   `json:"admin,omitempty"`
	}
	// Caddy reads or replaces an editable part of the Caddyfile.
	Caddy struct {
		Part string `json:"part"`
		App  string `json:"app,omitempty"`
		Text string `json:"text,omitempty"`
	}
)
