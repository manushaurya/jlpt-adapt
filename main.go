package main

import (
	"log"
	"net/http"
	"os"

	"jlpt-adapt/internal/db"
	"jlpt-adapt/internal/handlers"
	"jlpt-adapt/internal/mcp"
	"jlpt-adapt/internal/middleware"
)

// corsHandler adds CORS headers to the response
func corsHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS, PUT, DELETE")
		w.Header().Set("Access-Control-Allow-Headers", "Accept, Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type responseWriter struct {
	http.ResponseWriter
	status int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.status = code
	rw.ResponseWriter.WriteHeader(code)
}

func (rw *responseWriter) Write(b []byte) (int, error) {
	return rw.ResponseWriter.Write(b)
}

// loggerMiddleware logs incoming HTTP requests and response statuses
func loggerMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rw := &responseWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rw, r)
		log.Printf("[HTTP] %s %s %s -> %d", r.Method, r.URL.Path, r.RemoteAddr, rw.status)
	})
}



func main() {
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "jlpt_adapt.db"
	}

	database, err := db.Open(dbPath)
	if err != nil {
		log.Fatalf("Failed to open database at %s: %v", dbPath, err)
	}
	defer database.Close()

	// Seed database with mock questions if empty
	if err := database.SeedMockDataIfEmpty(); err != nil {
		log.Fatalf("Failed to seed database: %v", err)
	}

	// Check if running as an MCP Server
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		server := mcp.NewServer(database)
		server.Start()
		return
	}

	placementHandler := &handlers.PlacementHandler{DB: database}
	srsHandler := &handlers.SRSHandler{DB: database}
	projectionHandler := &handlers.ProjectionHandler{DB: database}
	listeningHandler := &handlers.ListeningHandler{DB: database}

	mux := http.NewServeMux()

	// Serve static audio files from the data directory
	mux.Handle("/data/audio/", http.StripPrefix("/data/audio/", http.FileServer(http.Dir("data/audio"))))

	// Listening API endpoints
	mux.HandleFunc("/listening/download", listeningHandler.Download)
	mux.HandleFunc("/listening/next", listeningHandler.Next)
	mux.HandleFunc("/listening/import", listeningHandler.Import)

	// Placement API endpoints
	mux.HandleFunc("/placement/start", placementHandler.Start)
	mux.HandleFunc("/placement/kana/answer", placementHandler.Answer)
	mux.HandleFunc("/placement/vocab/answer", placementHandler.Answer)
	mux.HandleFunc("/placement/kanji/answer", placementHandler.Answer)
	mux.HandleFunc("/placement/grammar/answer", placementHandler.Answer)
	
	// Fallback to extract wildcard for result (e.g. /placement/{session_id}/result)
	mux.HandleFunc("/placement/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && len(r.URL.Path) > len("/placement/") {
			placementHandler.Result(w, r)
			return
		}
		http.NotFound(w, r)
	})

	// SRS and Dashboard endpoints
	mux.HandleFunc("/srs/seed", srsHandler.Seed)
	mux.HandleFunc("/review/due", srsHandler.Due)
	mux.HandleFunc("/review/submit", srsHandler.Submit)
	mux.HandleFunc("/streak", srsHandler.Streak)
	mux.HandleFunc("/session/start", srsHandler.StartSession)
	mux.HandleFunc("/session/log", srsHandler.LogSession)

	// Progress endpoints
	mux.HandleFunc("/progress/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && len(r.URL.Path) > len("/progress/") {
			srsHandler.Progress(w, r)
			return
		}
		http.NotFound(w, r)
	})

	// Mock Exams
	mux.HandleFunc("/mock/assemble", projectionHandler.AssembleMock)

	// Projection endpoints
	mux.HandleFunc("/projection/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && len(r.URL.Path) > len("/projection/") {
			projectionHandler.GetProjection(w, r)
			return
		}
		http.NotFound(w, r)
	})

	// Wrap routes with Auth middleware and CORS
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("Starting JLPT Adapt backend on port %s...", port)
	log.Printf("Auth Token Configuration: %s", func() string {
		if os.Getenv("API_TOKEN") != "" {
			return "Bearer Token Enabled"
		}
		return "Disabled (No API_TOKEN set in env)"
	}())

	handlerStack := corsHandler(loggerMiddleware(middleware.TokenAuth(mux)))
	if err := http.ListenAndServe(":"+port, handlerStack); err != nil {
		log.Fatalf("Server failed to start: %v", err)
	}
}
