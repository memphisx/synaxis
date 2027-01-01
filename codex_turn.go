//go:build !controlplane

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
	"time"
)

type rpcMap = map[string]any
type codexTokens struct{ TotalTokens, InputTokens, OutputTokens, CachedInputTokens int64 }
type codexTurn struct {
	Plan []struct {
		Step   string `json:"step"`
		Status string `json:"status"`
	}
	ThreadID string
	TurnID   string
	ItemID   string
	Delta    string
	Turn     struct {
		ID, Status string
		Error      json.RawMessage
	}
	TokenUsage struct {
		Last, Total        codexTokens
		ModelContextWindow int64
	}
	Item struct {
		ID, Type, Text, Review, Command, Status, AggregatedOutput, Tool, Server, Model string
		ExitCode, DurationMs                                                           *int64
		ReceiverThreadIds                                                              []string
		Summary                                                                        []string
		Changes                                                                        []struct{ Path, Diff string }
	}
}

// Classify stderr without persisting it. App Server may exit before sending a JSON error.
type providerStderr struct{ issue string }

func (s *providerStderr) Write(b []byte) (int, error) {
	if issue := classifyIssue(strings.ToLower(string(b))); issue != "" {
		s.issue = issue
	}
	return len(b), nil
}

var providerHTTP = regexp.MustCompile(`(?i)(?:httpstatuscode[" ]*:[ ]*|http |status(?: code)?[ :]+)([45][0-9]{2})\b`)

type approvalFunc func(hookRequest) bool

// The adapter only emits recognized events. App Server responses contain
// profile details and historical turns which do not belong in the live feed.
func runCodexTurn(reader io.Reader, input, output io.Writer, c Command, resume string, approve approvalFunc, ready func()) bool {
	send, emit := json.NewEncoder(input), json.NewEncoder(output)
	report := func(stage string, raw json.RawMessage) {
		reason := strings.ToLower(string(raw))
		status := ""
		if m := providerHTTP.FindStringSubmatch(reason); len(m) > 1 {
			status = m[1]
			reason += " http " + status
		}
		issue := classifyIssue(reason)
		log.Printf("Session %s Codex stage=%s http_status=%q provider_issue=%q", c.ID, stage, status, issue)
		// Only forward a fixed diagnostic, never the provider response.
		message := map[string]string{
			"budget":     "Turn limit reached. Review the run before continuing.",
			"network":    "Network connection lost. Check the last action before retrying.",
			"model":      "Model unavailable. Review the profile’s model selection.",
			"overloaded": "Provider overloaded. Try again later.",
			"auth":       "Authentication failed. Sign in to this profile again.",
			"rate":       "Rate limit reached. Retry later.",
			"quota":      "Usage limit reached. Check your provider account.",
			"context":    "Context window exceeded. Start a new conversation.",
		}[issue]
		if status != "" {
			message = "Provider returned HTTP " + status + ". " + message
		}
		if message == "" {
			message = "Codex failed during " + stage + "."
		}
		emit.Encode(rpcMap{"type": "error", "message": message, "diagnostic": diagnose(stage, reason)})
	}
	request := func(id int, method string, params rpcMap) bool {
		return send.Encode(rpcMap{"id": id, "method": method, "params": params}) == nil
	}
	if !request(1, "initialize", rpcMap{"clientInfo": rpcMap{"name": "synaxis", "version": "1.0.0"}}) {
		return false
	}
	scan := bufio.NewScanner(reader)
	scan.Buffer(nil, 8<<20)
	var thread, turn, method string
	name, arg := slash(c.Input)
	expected := 1
	var changedFiles []byte
	var usage codexTokens
	var previous int64
	for scan.Scan() {
		var msg struct {
			ID, Params, Result, Error json.RawMessage
			Method                    string
		}
		if json.Unmarshal(scan.Bytes(), &msg) != nil {
			return false
		}
		if msg.Method == "" {
			var id int
			if json.Unmarshal(msg.ID, &id) != nil || id != expected {
				return false
			}
			if len(msg.Error) > 0 && string(msg.Error) != "null" {
				report(map[int]string{1: "initialize", 2: "thread", 3: "turn-start", 4: "turn-start"}[id], msg.Error)
				return false
			}
			expected++
			switch id {
			case 1:
				if send.Encode(rpcMap{"method": "initialized"}) != nil {
					return false
				}
				method := "thread/start"
				params := rpcMap{}
				if resume != "" {
					method = "thread/resume"
					if name == "fork" {
						method = "thread/fork"
					}
					params["threadId"] = resume
					if name == "fork" && arg != "" {
						if !threadID.MatchString(arg) {
							return false
						}
						params["lastTurnId"] = arg
					} else {
						params["excludeTurns"] = true
					}
				}
				if c.WorkDir != "" {
					// Resolve relative to the directory pinned by the launcher.
					params["cwd"] = "."
				}
				if c.OneShot.Model != "" {
					params["model"] = c.OneShot.Model
				}
				if !request(2, method, params) {
					return false
				}
			case 2:
				var r struct {
					Thread struct {
						ID    string
						Turns []json.RawMessage
					}
				}
				if json.Unmarshal(msg.Result, &r) != nil || !threadID.MatchString(r.Thread.ID) || resume != "" && (resume != r.Thread.ID) != (name == "fork") {
					return false
				}
				var last struct{ ID string }
				if name == "fork" && arg != "" && (len(r.Thread.Turns) == 0 || json.Unmarshal(r.Thread.Turns[len(r.Thread.Turns)-1], &last) != nil || last.ID != arg) {
					emit.Encode(rpcMap{"type": "error", "message": "Codex could not verify the selected fork point. The original thread is unchanged."})
					return false
				}
				thread = r.Thread.ID
				emit.Encode(rpcMap{"type": "thread.started", "thread_id": thread})
				if name == "fork" && resume != "" {
					emit.Encode(rpcMap{"type": "item.completed", "item": rpcMap{"type": "agent_message", "text": "Fork created. Further messages continue on the new Codex thread."}})
					return emit.Encode(rpcMap{"type": "turn.completed"}) == nil
				}
				if name != "" {
					var params rpcMap
					method, params = codexCommand(name, arg, thread)
					if !request(3, method, params) {
						return false
					}
					continue
				}
				items := []rpcMap{{"type": "text", "text": c.Input}}
				for _, a := range c.media() {
					switch a.Kind {
					case "image":
						items = append(items, rpcMap{"type": "image", "url": a.Data})
					case "text":
						items = append(items, rpcMap{"type": "text", "text": a.text()})
					default:
						return false
					}
				}
				params := rpcMap{"threadId": thread, "input": items}
				if c.OneShot.Effort != "" {
					params["effort"] = c.OneShot.Effort
				}
				if !request(3, "turn/start", params) {
					return false
				}
			case 3, 4:
				if id == 3 && method != "" && method != "review/start" {
					if method == "thread/compact/start" {
						if ready != nil {
							ready()
						}
						continue
					}
					text, items := codexReply(method, name, arg, msg.Result, func(commands []rpcMap) { emit.Encode(rpcMap{"type": "commands", "commands": commands}) })
					if items != nil {
						params := rpcMap{"threadId": thread, "input": items}
						if c.OneShot.Effort != "" {
							params["effort"] = c.OneShot.Effort
						}
						if !request(4, "turn/start", params) {
							return false
						}
						continue
					}
					emit.Encode(rpcMap{"type": "item.completed", "item": rpcMap{"type": "agent_message", "text": text}})
					return emit.Encode(rpcMap{"type": "turn.completed"}) == nil
				}
				var r codexTurn
				if json.Unmarshal(msg.Result, &r) != nil || r.Turn.ID == "" {
					return false
				}
				turn = r.Turn.ID
				if ready != nil {
					ready()
				}
			default:
				return false
			}
			continue
		}
		var v codexTurn
		if json.Unmarshal(msg.Params, &v) != nil {
			continue
		}
		if method == "thread/compact/start" && msg.Method == "turn/started" && v.ThreadID == thread {
			turn = v.Turn.ID
		}
		belongs := thread != "" && thread == v.ThreadID && turn != "" && turn == v.TurnID
		if len(msg.ID) > 0 {
			reply := rpcMap{"id": msg.ID}
			switch msg.Method {
			case "item/commandExecution/requestApproval", "item/fileChange/requestApproval":
				decision := "decline"
				if belongs && v.ItemID != "" && c.OneShot.Review && approve != nil && len(msg.Params) <= permissionLimit {
					name := "CodexCommand"
					input := msg.Params
					if msg.Method == "item/fileChange/requestApproval" {
						name = "CodexPatch"
						var files struct{ ID string }
						if json.Unmarshal(changedFiles, &files) != nil || files.ID != v.ItemID {
							input = nil
						} else {
							input, _ = json.Marshal(rpcMap{"request": msg.Params, "changes": json.RawMessage(changedFiles)})
						}
					}
					if len(input) > 0 && len(input) <= permissionLimit && approve(hookRequest{Event: "PermissionRequest", Tool: name, Input: input, CWD: c.WorkDir}) {
						decision = "accept"
					}
				}
				reply["result"] = rpcMap{"decision": decision}
			default:
				reply["error"] = rpcMap{"code": -32601, "message": "Unsupported request"}
			}
			if send.Encode(reply) != nil {
				return false
			}
			continue
		}
		if msg.Method == "turn/completed" && thread != "" && v.ThreadID == thread && turn != "" && v.Turn.ID == turn {
			if v.Turn.Status != "completed" {
				report("turn", v.Turn.Error)
				return false
			}
			if method == "thread/compact/start" {
				emit.Encode(rpcMap{"type": "item.completed", "item": rpcMap{"type": "agent_message", "text": "Context compacted."}})
			}
			event := rpcMap{"type": "turn.completed", "turn_id": turn}
			if usage.TotalTokens > 0 {
				event["usage"] = rpcMap{"input_tokens": usage.InputTokens, "output_tokens": usage.OutputTokens, "cached_input_tokens": usage.CachedInputTokens}
			}
			return emit.Encode(event) == nil
		}
		if !belongs {
			continue
		}
		item := v.Item
		switch msg.Method {
		case "turn/plan/updated":
			if len(v.Plan) > 0 {
				emit.Encode(rpcMap{"type": "plan.updated", "plan": v.Plan})
			}
		case "item/commandExecution/outputDelta":
			emit.Encode(rpcMap{"type": "command.delta", "id": v.ItemID, "text": v.Delta})
		case "item/agentMessage/delta":
			emit.Encode(rpcMap{"type": "agent.delta", "id": v.ItemID, "text": v.Delta})
		case "thread/tokenUsage/updated":
			// Total includes earlier turns on resume. Count each fresh model response once.
			last, total := v.TokenUsage.Last, v.TokenUsage.Total
			if total.TotalTokens > previous && last.TotalTokens > 0 {
				previous = total.TotalTokens
				usage.TotalTokens += last.TotalTokens
				usage.InputTokens += last.InputTokens
				usage.OutputTokens += last.OutputTokens
				usage.CachedInputTokens += last.CachedInputTokens
			}
			if v.TokenUsage.ModelContextWindow > 0 {
				emit.Encode(rpcMap{"type": "context.updated", "used": v.TokenUsage.Last.TotalTokens, "limit": v.TokenUsage.ModelContextWindow})
			}
		case "item/started", "item/completed":
			data := rpcMap{"id": item.ID, "status": item.Status}
			if item.DurationMs != nil {
				data["duration_ms"] = *item.DurationMs
			}
			switch item.Type {
			case "exitedReviewMode":
				data["type"] = "agent_message"
				data["text"] = item.Review
			case "agentMessage":
				data["type"] = "agent_message"
				data["text"] = item.Text
			case "collabAgentToolCall":
				data["type"] = "subagent"
				data["tool"] = item.Tool
				data["model"] = item.Model
				data["count"] = len(item.ReceiverThreadIds)
			case "commandExecution":
				if item.ExitCode != nil {
					data["exit_code"] = *item.ExitCode
				}
				data["type"] = "command_execution"
				data["command"] = item.Command
				data["aggregated_output"] = item.AggregatedOutput
			case "mcpToolCall":
				data["server"] = item.Server
				data["type"] = "mcp_tool_call"
				data["tool"] = item.Tool
			case "reasoning":
				if msg.Method == "item/completed" {
					for _, s := range item.Summary {
						emit.Encode(rpcMap{"type": "provider.summary", "text": s})
					}
				}
				continue
			case "fileChange":
				if msg.Method == "item/started" {
					changedFiles, _ = json.Marshal(rpcMap{"id": item.ID, "files": item.Changes})
					continue
				}
				data["type"] = "file_change"
				changes := []rpcMap{}
				for _, f := range item.Changes {
					changes = append(changes, rpcMap{"path": f.Path, "diff": f.Diff})
				}
				data["changes"] = changes
			default:
				continue
			}
			emit.Encode(rpcMap{"type": map[string]string{"item/started": "item.started", "item/completed": "item.completed"}[msg.Method], "item": data})
		}
	}
	return false
}

// Start the provider directly so the same process-group limits and workspace
// pinning apply. Only the JSON adapter writes to provider stdin.
func (a *agent) startCodexTurn(cmd *exec.Cmd, p *proc, c Command, thread string) (*os.File, <-chan bool, error) {
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, err
	}
	out, stdout, err := os.Pipe()
	if err != nil {
		in.Close()
		return nil, nil, err
	}
	defer stdout.Close()
	cmd.Stdout = stdout
	var stderr providerStderr
	cmd.Stderr = &stderr
	cmd.WaitDelay = 2 * time.Second
	read, write, err := os.Pipe()
	if err != nil {
		in.Close()
		out.Close()
		return nil, nil, err
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setsid = true
	if err = cmd.Start(); err != nil {
		read.Close()
		write.Close()
		return nil, nil, err
	}
	result := make(chan bool, 1)
	ctx, cancel := context.WithCancel(context.Background())
	exited := make(chan error, 1)
	go func() { err := cmd.Wait(); cancel(); exited <- err }()

	go func() {
		defer write.Close()
		startup := time.AfterFunc(30*time.Second, func() {
			log.Printf("Session %s tool=%q provider startup timed out after 30s", c.ID, c.Tool)
			cmd.Process.Kill()
		})
		var ok bool
		if c.OneShot.ACP {
			ok = runHermesACP(out, in, write, c, thread, func(request *permissionRequest) string { return a.askCard(p, request, ctx.Done()) }, func() { startup.Stop() })
		} else {
			ok = runCodexTurn(out, in, write, c, thread, func(r hookRequest) bool { return a.askPermission(p, r, ctx.Done()) == "allow" }, func() { startup.Stop() })
		}
		startup.Stop()
		in.Close()
		if !ok && c.OneShot.ACP {
			json.NewEncoder(write).Encode(rpcMap{"type": "result", "exit_code": 1, "error": "Hermes ACP stopped. Check the profile and ACP installation before retrying."})
		} else if !ok {
			json.NewEncoder(write).Encode(rpcMap{"type": "error", "message": "Codex did not complete this turn. Check the profile, workspace and installed version before retrying."})
		}
		// No further turns are submitted to this process.
		out.Close()
		timer := time.AfterFunc(3*time.Second, func() { cmd.Process.Kill() })
		err := <-exited
		timer.Stop()
		if !ok || err != nil {
			log.Printf("Session %s tool=%q adapter_completed=%t process_exit=%d stderr_issue=%q", c.ID, c.Tool, ok, cmd.ProcessState.ExitCode(), stderr.issue)
		}
		result <- ok && err == nil
	}()
	return read, result, nil
}
func finishCodex(result <-chan bool) error {
	if !<-result {
		return errors.New("incomplete")
	}
	return nil
}
