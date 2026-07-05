package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"jlpt-sensai/internal/db"
	"jlpt-sensai/internal/engine"
	"math"
	"os"
	"strings"
)

type Server struct {
	DB *db.DB
}

type JSONRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
	ID      interface{}     `json:"id,omitempty"`
}

type JSONRPCResponse struct {
	JSONRPC string      `json:"jsonrpc"`
	Result  interface{} `json:"result,omitempty"`
	Error   *RPCError   `json:"error,omitempty"`
	ID      interface{} `json:"id"`
}

type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func NewServer(database *db.DB) *Server {
	return &Server{DB: database}
}

func (s *Server) Start() {
	reader := bufio.NewReader(os.Stdin)
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				break
			}
			s.sendError(nil, -32603, "Internal read error: "+err.Error())
			continue
		}

		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		var req JSONRPCRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			s.sendError(nil, -32700, "Parse error: "+err.Error())
			continue
		}

		s.handleRequest(&req)
	}
}

func (s *Server) handleRequest(req *JSONRPCRequest) {
	switch req.Method {
	case "initialize":
		s.sendResult(req.ID, map[string]interface{}{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]interface{}{},
			"serverInfo": map[string]string{
				"name":    "jlpt-sensai-mcp",
				"version": "1.0.0",
			},
		})

	case "tools/list":
		s.sendResult(req.ID, map[string]interface{}{
			"tools": []map[string]interface{}{
				{
					"name":        "mcp_start_placement",
					"description": "Start a new Japanese placement test session.",
					"inputSchema": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"expected_level": map[string]interface{}{
								"type": "string",
								"enum": []string{"N5", "N4", "N3", "N2"},
							},
						},
						"required": []string{"expected_level"},
					},
				},
				{
					"name":        "mcp_submit_placement_answer",
					"description": "Submit an answer to the current placement test question.",
					"inputSchema": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"session_id": map[string]interface{}{"type": "integer"},
							"domain":     map[string]interface{}{"type": "string"},
							"item_id":    map[string]interface{}{"type": "integer"},
							"choice_idx": map[string]interface{}{"type": "integer"},
						},
						"required": []string{"session_id", "domain", "item_id", "choice_idx"},
					},
				},
				{
					"name":        "mcp_get_due_reviews",
					"description": "Fetch pending spaced repetition (SRS) review items for study.",
					"inputSchema": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"domain": map[string]interface{}{
								"type": "string",
								"enum": []string{"kana", "vocab", "kanji", "grammar"},
							},
						},
						"required": []string{"domain"},
					},
				},
				{
					"name":        "mcp_submit_review",
					"description": "Log an SRS practice review result using SM-2 grades.",
					"inputSchema": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"user_item_id": map[string]interface{}{"type": "integer"},
							"correct":      map[string]interface{}{"type": "boolean"},
							"grade":        map[string]interface{}{"type": "integer"},
						},
						"required": []string{"user_item_id", "correct", "grade"},
					},
				},
				{
					"name":        "mcp_get_projection",
					"description": "Query time-to-level projections for a specific domain.",
					"inputSchema": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"domain": map[string]interface{}{"type": "string"},
						},
						"required": []string{"domain"},
					},
				},
			},
		})

	case "tools/call":
		s.handleToolCall(req)

	default:
		s.sendError(req.ID, -32601, "Method not found")
	}
}

func (s *Server) handleToolCall(req *JSONRPCRequest) {
	var callArgs struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(req.Params, &callArgs); err != nil {
		s.sendError(req.ID, -32602, "Invalid params")
		return
	}

	switch callArgs.Name {
	case "mcp_start_placement":
		var args struct {
			ExpectedLevel string `json:"expected_level"`
		}
		json.Unmarshal(callArgs.Arguments, &args)

		// Call internal placement start logic
		var sessionID int64
		err := s.DB.Conn.QueryRow("INSERT INTO placement_sessions DEFAULT VALUES RETURNING id").Scan(&sessionID)
		if err != nil {
			s.sendToolError(req.ID, err.Error())
			return
		}

		firstDomain := "vocab"
		if strings.ToUpper(args.ExpectedLevel) == "N5" {
			firstDomain = "kana"
		}

		unused, err := s.DB.GetUnusedItemsForSession(int64(sessionID), firstDomain)
		if err != nil || len(unused) == 0 {
			s.sendToolError(req.ID, "No items available to test")
			return
		}

		initialTheta := -1.0 // Simple default
		firstItem := engine.SelectItem(unused, initialTheta)

		s.sendToolResponse(req.ID, map[string]interface{}{
			"session_id": sessionID,
			"domain":     firstDomain,
			"item":       firstItem,
		})

	case "mcp_submit_placement_answer":
		var args struct {
			SessionID int    `json:"session_id"`
			Domain    string `json:"domain"`
			ItemID    int    `json:"item_id"`
			ChoiceIdx int    `json:"choice_idx"`
		}
		json.Unmarshal(callArgs.Arguments, &args)

		// 1. Fetch item
		var item db.Item
		var contentStr string
		err := s.DB.Conn.QueryRow("SELECT id, domain, content, difficulty_b FROM items WHERE id = ?", args.ItemID).
			Scan(&item.ID, &item.Domain, &contentStr, &item.DifficultyB)
		if err != nil {
			s.sendToolError(req.ID, "Item not found: "+err.Error())
			return
		}
		json.Unmarshal([]byte(contentStr), &item.Content)

		isCorrect := args.ChoiceIdx == item.Content.CorrectIndex

		// 2. Query previous responses
		rows, err := s.DB.Conn.Query(`
			SELECT pr.correct, i.difficulty_b 
			FROM placement_responses pr
			JOIN items i ON pr.item_id = i.id
			WHERE pr.session_id = ? AND pr.domain = ?
		`, args.SessionID, args.Domain)
		
		posterior := engine.InitializePrior()
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var prevCorrect bool
				var prevDiff float64
				if err := rows.Scan(&prevCorrect, &prevDiff); err == nil {
					posterior = engine.UpdatePosterior(posterior, prevDiff, prevCorrect)
				}
			}
		}

		posterior = engine.UpdatePosterior(posterior, item.DifficultyB, isCorrect)
		currentTheta := engine.EstimateTheta(posterior)

		// Save response
		_, _ = s.DB.Conn.Exec(`
			INSERT INTO placement_responses (session_id, domain, item_id, correct, theta_estimate_after)
			VALUES (?, ?, ?, ?, ?)
		`, args.SessionID, args.Domain, args.ItemID, isCorrect, currentTheta)

		low, high, width := engine.GetCredibleInterval(posterior, 0.90)
		itemsCount := len(posterior)
		domainFinished := engine.IsStoppingRuleMet(width, itemsCount)

		var nextDomain string
		var nextItem *db.Item
		var finishedAll bool

		if domainFinished {
			// Save ability
			_, _ = s.DB.Conn.Exec(`
				INSERT INTO domain_ability (session_id, domain, theta, credible_interval_low, credible_interval_high, items_administered)
				VALUES (?, ?, ?, ?, ?, ?)
			`, args.SessionID, args.Domain, currentTheta, low, high, itemsCount)
			_ = s.DB.LogThetaHistory(args.Domain, currentTheta, "placement")

			switch args.Domain {
			case "kana":
				nextDomain = "vocab"
			case "vocab":
				nextDomain = "kanji"
			case "kanji":
				nextDomain = "grammar"
			case "grammar":
				finishedAll = true
			}

			if finishedAll {
				_, _ = s.DB.Conn.Exec("UPDATE placement_sessions SET completed_at = CURRENT_TIMESTAMP WHERE id = ?", args.SessionID)
			} else {
				unusedNext, _ := s.DB.GetUnusedItemsForSession(int64(args.SessionID), nextDomain)
				if len(unusedNext) > 0 {
					selected := engine.SelectItem(unusedNext, currentTheta)
					nextItem = &selected
				}
			}
		} else {
			unused, _ := s.DB.GetUnusedItemsForSession(int64(args.SessionID), args.Domain)
			if len(unused) > 0 {
				selected := engine.SelectItem(unused, currentTheta)
				nextItem = &selected
			}
		}

		s.sendToolResponse(req.ID, map[string]interface{}{
			"correct":         isCorrect,
			"current_theta":   currentTheta,
			"domain_finished": domainFinished,
			"finished_all":    finishedAll,
			"next_domain":     nextDomain,
			"next_item":       nextItem,
		})

	case "mcp_get_due_reviews":
		var args struct {
			Domain string `json:"domain"`
		}
		json.Unmarshal(callArgs.Arguments, &args)

		rows, err := s.DB.Conn.Query(`
			SELECT r.user_item_id, r.item_id, r.domain, r.ease_factor, r.interval_days, r.repetitions, i.content, i.jlpt_level
			FROM review_state r
			JOIN items i ON r.item_id = i.id
			WHERE r.domain = ? AND r.due_date <= date('now')
			LIMIT 15
		`, args.Domain)
		if err != nil {
			s.sendToolError(req.ID, err.Error())
			return
		}
		defer rows.Close()

		var due []map[string]interface{}
		for rows.Next() {
			var r map[string]interface{} = make(map[string]interface{})
			var userItemID, itemID, intervalDays, repetitions int
			var domain, contentStr, jlptLevel string
			var easeFactor float64

			if err := rows.Scan(&userItemID, &itemID, &domain, &easeFactor, &intervalDays, &repetitions, &contentStr, &jlptLevel); err == nil {
				var content map[string]interface{}
				json.Unmarshal([]byte(contentStr), &content)
				r["user_item_id"] = userItemID
				r["item_id"] = itemID
				r["domain"] = domain
				r["ease_factor"] = easeFactor
				r["interval_days"] = intervalDays
				r["repetitions"] = repetitions
				r["content"] = content
				r["jlpt_level"] = jlptLevel
				due = append(due, r)
			}
		}

		s.sendToolResponse(req.ID, due)

	case "mcp_submit_review":
		var args struct {
			UserItemID int  `json:"user_item_id"`
			Correct    bool `json:"correct"`
			Grade      int  `json:"grade"`
		}
		json.Unmarshal(callArgs.Arguments, &args)

		// 1. Fetch current review state
		var easeFactor float64
		var intervalDays, repetitions int
		var domain string
		err := s.DB.Conn.QueryRow(`
			SELECT ease_factor, interval_days, repetitions, domain 
			FROM review_state WHERE user_item_id = ?
		`, args.UserItemID).Scan(&easeFactor, &intervalDays, &repetitions, &domain)
		if err != nil {
			s.sendToolError(req.ID, "Review record not found")
			return
		}

		// Calculate SM2 logic
		nextInterval := 1
		nextEase := easeFactor
		nextReps := 0

		if args.Grade >= 3 {
			nextReps = repetitions + 1
			if nextReps == 1 {
				nextInterval = 1
			} else if nextReps == 2 {
				nextInterval = 6
			} else {
				nextInterval = int(math.Ceil(float64(intervalDays) * easeFactor))
			}
			nextEase = easeFactor + (0.1 - float64(5-args.Grade)*(0.08+float64(5-args.Grade)*0.02))
		} else {
			nextReps = 0
			nextInterval = 1
			nextEase = easeFactor - 0.2
		}

		if nextEase < 1.3 {
			nextEase = 1.3
		}

		mastered := nextInterval >= 21

		_, err = s.DB.Conn.Exec(`
			UPDATE review_state 
			SET ease_factor = ?, interval_days = ?, repetitions = ?, due_date = date('now', '+' || ? || ' days'), last_reviewed = date('now'), mastered = ?
			WHERE user_item_id = ?
		`, nextEase, nextInterval, nextReps, nextInterval, mastered, args.UserItemID)
		if err != nil {
			s.sendToolError(req.ID, "Failed to update review state: "+err.Error())
			return
		}

		s.sendToolResponse(req.ID, map[string]interface{}{
			"success":       true,
			"next_interval": nextInterval,
			"mastered":      mastered,
		})

	case "mcp_get_projection":
		var args struct {
			Domain string `json:"domain"`
		}
		json.Unmarshal(callArgs.Arguments, &args)

		// Query theta history
		dbPoints, err := s.DB.GetThetaHistory(args.Domain)
		if err != nil {
			s.sendToolError(req.ID, err.Error())
			return
		}

		var currentTheta float64 = -1.0
		if len(dbPoints) > 0 {
			currentTheta = dbPoints[len(dbPoints)-1].Theta
		}

		var weeksToN3 float64
		if len(dbPoints) >= 2 {
			var engPoints []engine.HistoryPoint
			for _, p := range dbPoints {
				engPoints = append(engPoints, engine.HistoryPoint{Theta: p.Theta, Days: p.Days})
			}
			slope, intercept, err := engine.LinearFit(engPoints)
			if err == nil {
				lastDay := engPoints[len(engPoints)-1].Days
				daysToN3, errN3 := engine.PredictDaysToThreshold(slope, intercept, currentTheta, 0.0, lastDay)
				if errN3 == nil {
					weeksToN3 = daysToN3 / 7.0
				}
			}
		}

		s.sendToolResponse(req.ID, map[string]interface{}{
			"domain":        args.Domain,
			"current_theta": currentTheta,
			"weeks_to_n3":   weeksToN3,
		})

	default:
		s.sendError(req.ID, -32601, "Tool not found")
	}
}

func (s *Server) sendResult(id interface{}, result interface{}) {
	resp := JSONRPCResponse{
		JSONRPC: "2.0",
		Result:  result,
		ID:      id,
	}
	s.writeResponse(resp)
}

func (s *Server) sendError(id interface{}, code int, message string) {
	resp := JSONRPCResponse{
		JSONRPC: "2.0",
		Error: &RPCError{
			Code:    code,
			Message: message,
		},
		ID: id,
	}
	s.writeResponse(resp)
}

func (s *Server) sendToolResponse(id interface{}, content interface{}) {
	s.sendResult(id, map[string]interface{}{
		"content": []map[string]interface{}{
			{
				"type": "text",
				"text": s.toJSONString(content),
			},
		},
	})
}

func (s *Server) sendToolError(id interface{}, message string) {
	s.sendResult(id, map[string]interface{}{
		"isError": true,
		"content": []map[string]interface{}{
			{
				"type": "text",
				"text": message,
			},
		},
	})
}

func (s *Server) writeResponse(resp JSONRPCResponse) {
	data, _ := json.Marshal(resp)
	fmt.Println(string(data))
}

func (s *Server) toJSONString(val interface{}) string {
	data, err := json.MarshalIndent(val, "", "  ")
	if err != nil {
		return fmt.Sprintf("%v", val)
	}
	return string(data)
}
