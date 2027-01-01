//go:build !controlplane

package main

import (
	"bufio"
	"crypto/rand"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"time"
)

type acpForm struct {
	SessionID, Mode, Message string
	RequestedSchema          struct {
		Properties struct {
			Answer struct {
				Type  string
				Enum  []string
				Items struct{ Enum []string }
			}
		}
	}
}
type acpParams struct {
	SessionID string
	Update    struct {
		SessionUpdate, Title string
		AvailableCommands    []struct {
			Name        string `json:"name"`
			Description string `json:"description"`
		}
		Content  struct{ Type, Text string }
		RawInput json.RawMessage
	}
	ToolCall struct {
		Title    string
		RawInput json.RawMessage
		Content  json.RawMessage
	}
	Options []struct{ OptionID, Kind string }
}

func acpAnswer(raw json.RawMessage, id string, ask func(*permissionRequest) string) rpcMap {
	declined := rpcMap{"action": "decline"}
	var f acpForm
	if json.Unmarshal(raw, &f) != nil || f.SessionID != id || f.Mode != "form" || len(f.Message) > 4096 || f.Message == "" {
		return declined
	}
	schema := f.RequestedSchema.Properties.Answer
	choices := schema.Enum
	multi := schema.Type == "array"
	if multi {
		choices = schema.Items.Enum
		if len(choices) == 0 {
			return declined
		}
	} else if schema.Type != "string" {
		return declined
	}
	if len(choices) > 32 {
		return declined
	}
	for _, v := range choices {
		if v == "" || len(v) > 256 {
			return declined
		}
	}
	req := &permissionRequest{ID: rand.Text(), Tool: "Hermes", Question: true, Choices: choices, Multiple: multi, Input: f.Message, Expires: time.Now().Add(4 * time.Minute).UTC()}
	reply := ask(req)
	if reply == "deny" || !req.accepts(reply) {
		return declined
	}
	var value any
	if json.Unmarshal([]byte(reply), &value) != nil {
		return declined
	}
	return rpcMap{"action": "accept", "content": rpcMap{"answer": value}}
}

// ACP v1 over private stdio. Advertise no filesystem or terminal services.
// Only one-shot approval options can be selected, never persistent grants.
func runHermesACP(reader io.Reader, input, output io.Writer, c Command, resume string, ask func(*permissionRequest) string, ready func()) bool {
	cwd := c.WorkDir
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	if !filepath.IsAbs(cwd) {
		return false
	}
	enc, events := json.NewEncoder(input), json.NewEncoder(output)
	request := func(id int, method string, params rpcMap) bool {
		return enc.Encode(rpcMap{"jsonrpc": "2.0", "id": id, "method": method, "params": params}) == nil
	}
	if !request(1, "initialize", rpcMap{"protocolVersion": 1, "clientCapabilities": rpcMap{"elicitation": rpcMap{"form": rpcMap{}}}}) {
		return false
	}
	session := resume
	stage := 1
	var pending acpParams
	scan := bufio.NewScanner(reader)
	scan.Buffer(nil, 4<<20)
	for scan.Scan() {
		var m struct {
			ID, Params, Error json.RawMessage
			Method            string
			Result            struct {
				SessionID, StopReason string
				ProtocolVersion       int
				AgentCapabilities     struct {
					LoadSession         bool
					SessionCapabilities struct{ Fork *struct{} }
				}
			}
		}
		if json.Unmarshal(scan.Bytes(), &m) != nil {
			return false
		}
		if m.Method == "" {
			if len(m.Error) > 0 && string(m.Error) != "null" {
				return false
			}
			switch string(m.ID) {
			case "1":
				if stage != 1 || m.Result.ProtocolVersion != 1 {
					return false
				}
				args := rpcMap{"cwd": cwd, "mcpServers": []any{}}
				method := "session/new"
				canFork := m.Result.AgentCapabilities.SessionCapabilities.Fork != nil
				if canFork {
					events.Encode(rpcMap{"type": "commands", "canFork": true})
				}
				if c.ForkAt != "" {
					if !canFork || resume == "" || c.ForkAt != "latest" {
						return false
					}
					method = "session/fork"
					args["sessionId"] = resume
				} else if resume != "" {
					if !m.Result.AgentCapabilities.LoadSession {
						return false
					}
					method = "session/load"
					args["sessionId"] = resume
				}
				if !request(2, method, args) {
					return false
				}
				stage = 2
			case "2":
				if stage != 2 {
					return false
				}
				if c.ForkAt != "" && m.Result.SessionID == resume {
					return false
				}
				if resume == "" || c.ForkAt != "" {
					session = m.Result.SessionID
				}
				if !validThread("Hermes", session) {
					return false
				}
				if pending.SessionID == session {
					events.Encode(rpcMap{"type": "commands", "commands": pending.Update.AvailableCommands})
				}
				if !request(3, "session/prompt", rpcMap{"sessionId": session, "prompt": []rpcMap{{"type": "text", "text": c.textInput()}}}) {
					return false
				}
				stage = 3
				ready()
			case "3":
				if stage != 3 {
					return false
				}
				success := m.Result.StopReason == "end_turn"
				exit := 1
				if success {
					exit = 0
				}
				events.Encode(rpcMap{"type": "result", "session_id": session, "exit_code": exit})
				return success
			default:
				return false
			}
			continue
		}
		if m.Method == "session/update" {
			var p acpParams
			if stage < 2 || json.Unmarshal(m.Params, &p) != nil {
				continue
			}
			if stage == 2 {
				if p.Update.SessionUpdate == "available_commands_update" {
					pending = p
				}
				continue
			}
			if p.SessionID != session {
				continue
			}
			if p.Update.SessionUpdate == "available_commands_update" {
				events.Encode(rpcMap{"type": "commands", "commands": p.Update.AvailableCommands})
				continue
			}
			u := p.Update
			if u.SessionUpdate == "agent_message_chunk" && u.Content.Type == "text" {
				events.Encode(rpcMap{"type": "text", "text": u.Content.Text})
			} else if u.SessionUpdate == "tool_call" {
				events.Encode(rpcMap{"type": "tool_use", "name": u.Title, "input": u.RawInput})
			}
			continue
		}
		if len(m.ID) == 0 {
			continue
		}
		response := rpcMap{"jsonrpc": "2.0", "id": m.ID}
		switch m.Method {
		case "elicitation/create":
			if stage != 3 {
				return false
			}
			response["result"] = acpAnswer(m.Params, session, ask)
		case "session/request_permission":
			var p acpParams
			outcome := rpcMap{"outcome": "cancelled"}
			if stage == 3 && json.Unmarshal(m.Params, &p) == nil && p.SessionID == session && len(m.Params) <= permissionLimit {
				var allow, deny string
				count := 0
				for _, option := range p.Options {
					if option.Kind == "allow_once" {
						allow = option.OptionID
						count++
					}
					if option.Kind == "reject_once" {
						deny = option.OptionID
					}
				}
				if count == 1 && allow != "" && allow != deny {
					detail, _ := json.MarshalIndent(p.ToolCall, "", "  ")
					answer := ask(&permissionRequest{ID: rand.Text(), Tool: "Hermes", Input: string(detail), CWD: cwd, Expires: time.Now().Add(4 * time.Minute).UTC()})
					selected := ""
					if answer == "allow" {
						selected = allow
					} else if answer == "deny" {
						selected = deny
					}
					if selected != "" {
						outcome = rpcMap{"outcome": "selected", "optionId": selected}
					}
				}
			}
			response["result"] = rpcMap{"outcome": outcome}
		default:
			response["error"] = rpcMap{"code": -32601, "message": "Unsupported client method"}
		}
		if enc.Encode(response) != nil {
			return false
		}
	}
	return false
}
