package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"
)

// LokiPushRequest represents the structure for pushing logs to Loki
type LokiPushRequest struct {
	Streams []LokiStream `json:"streams"`
}

type LokiStream struct {
	Stream map[string]string `json:"stream"`
	Values [][]string        `json:"values"`
}

type LokiHandler struct {
	lokiURL    string
	service    string
	attrs      []slog.Attr
	httpClient *http.Client
	fallback   io.Writer
}

// HybridHandler sends logs to both Loki and structured JSON files
type HybridHandler struct {
	lokiHandler *LokiHandler
	jsonHandler slog.Handler
	serviceName string
	attrs       []slog.Attr
}

func NewLokiHandler(lokiURL, service string, fallback io.Writer) *LokiHandler {
	return &LokiHandler{
		lokiURL:    lokiURL,
		service:    service,
		attrs:      make([]slog.Attr, 0),
		httpClient: &http.Client{Timeout: 5 * time.Second},
		fallback:   fallback,
	}
}

func (h *LokiHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return true
}

func (h *LokiHandler) Handle(ctx context.Context, record slog.Record) error {
	// Create labels
	labels := map[string]string{
		"service": h.service,
		"level":   record.Level.String(),
	}

	// Add handler attributes as labels
	for _, attr := range h.attrs {
		if str, ok := attr.Value.Any().(string); ok {
			labels[attr.Key] = str
		}
	}

	// Create log entry
	logEntry := map[string]interface{}{
		"timestamp": record.Time.Format(time.RFC3339Nano),
		"level":     record.Level.String(),
		"message":   record.Message,
		"service":   h.service,
	}

	// Add record attributes
	attrs := make(map[string]interface{})
	record.Attrs(func(attr slog.Attr) bool {
		attrs[attr.Key] = attr.Value.Any()
		return true
	})
	if len(attrs) > 0 {
		logEntry["attrs"] = attrs
	}

	logJSON, err := json.Marshal(logEntry)
	if err != nil {
		return err
	}

	// Create Loki push request
	pushReq := LokiPushRequest{
		Streams: []LokiStream{
			{
				Stream: labels,
				Values: [][]string{
					{
						strconv.FormatInt(record.Time.UnixNano(), 10),
						string(logJSON),
					},
				},
			},
		},
	}

	// Send to Loki
	go h.sendToLoki(pushReq, logJSON)

	return nil
}

func (h *LokiHandler) sendToLoki(pushReq LokiPushRequest, fallbackLog []byte) {
	reqBody, err := json.Marshal(pushReq)
	if err != nil {
		h.writeToFallback(fallbackLog)
		return
	}

	req, err := http.NewRequest("POST", h.lokiURL+"/loki/api/v1/push", bytes.NewBuffer(reqBody))
	if err != nil {
		h.writeToFallback(fallbackLog)
		return
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := h.httpClient.Do(req)
	if err != nil {
		h.writeToFallback(fallbackLog)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		h.writeToFallback(fallbackLog)
	}
}

func (h *LokiHandler) writeToFallback(logData []byte) {
	if h.fallback != nil {
		h.fallback.Write(append(logData, '\n'))
	}
}

func (h *LokiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	newHandler := &LokiHandler{
		lokiURL:    h.lokiURL,
		service:    h.service,
		attrs:      make([]slog.Attr, len(h.attrs)+len(attrs)),
		httpClient: h.httpClient,
		fallback:   h.fallback,
	}
	copy(newHandler.attrs, h.attrs)
	copy(newHandler.attrs[len(h.attrs):], attrs)
	return newHandler
}

func (h *LokiHandler) WithGroup(name string) slog.Handler {
	return h
}

// HybridHandler methods - implements slog.Handler interface
func (h *HybridHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return true
}

func (h *HybridHandler) Handle(ctx context.Context, record slog.Record) error {
	// Add service name to record if not already present
	enrichedRecord := slog.NewRecord(record.Time, record.Level, record.Message, record.PC)
	enrichedRecord.Add("service", h.serviceName)
	
	// Add handler attributes
	for _, attr := range h.attrs {
		enrichedRecord.AddAttrs(attr)
	}
	
	// Add original record attributes
	record.Attrs(func(attr slog.Attr) bool {
		enrichedRecord.AddAttrs(attr)
		return true
	})

	// Send to both handlers concurrently
	go h.lokiHandler.Handle(ctx, enrichedRecord)
	go h.jsonHandler.Handle(ctx, enrichedRecord)
	
	return nil
}

func (h *HybridHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &HybridHandler{
		lokiHandler: h.lokiHandler.WithAttrs(attrs).(*LokiHandler),
		jsonHandler: h.jsonHandler.WithAttrs(attrs),
		serviceName: h.serviceName,
		attrs:       append(h.attrs, attrs...),
	}
}

func (h *HybridHandler) WithGroup(name string) slog.Handler {
	return &HybridHandler{
		lokiHandler: h.lokiHandler.WithGroup(name).(*LokiHandler),
		jsonHandler: h.jsonHandler.WithGroup(name),
		serviceName: h.serviceName,
		attrs:       h.attrs,
	}
}

func SetupLokiLogger(serviceName, lokiURL string) *slog.Logger {
	// Create fallback file logger
	os.MkdirAll("logs", 0755)
	fallbackFile, err := os.OpenFile("logs/app.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		panic(err)
	}

	// Create multi-writer for fallback (file + stdout)
	fallback := io.MultiWriter(fallbackFile, os.Stdout)

	handler := NewLokiHandler(lokiURL, serviceName, fallback)
	logger := slog.New(handler)

	return logger
}

// Hybrid: Logs to both Loki AND structured JSON files simultaneously
func SetupHybridLogger(serviceName, lokiURL string) *slog.Logger {
	// Create logs directory
	os.MkdirAll("logs", 0755)
	
	// Create structured JSON file for permanent storage
	jsonFile, err := os.OpenFile("logs/structured.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		panic(err)
	}

	// Create fallback file for when Loki is down
	fallbackFile, err := os.OpenFile("logs/fallback.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		panic(err)
	}

	// Create a custom handler that writes to both Loki and JSON file
	hybridHandler := &HybridHandler{
		lokiHandler: NewLokiHandler(lokiURL, serviceName, io.MultiWriter(fallbackFile, os.Stdout)),
		jsonHandler: slog.NewJSONHandler(io.MultiWriter(jsonFile, os.Stdout), &slog.HandlerOptions{
			Level: slog.LevelDebug,
		}),
		serviceName: serviceName,
	}

	logger := slog.New(hybridHandler)
	return logger
}

// Alternative: Simple file-based logger that works with the original Promtail setup
func SetupFileLogger(serviceName string) *slog.Logger {
	os.MkdirAll("app-logs", 0755)
	
	file, err := os.OpenFile("app-logs/app.log", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		panic(err)
	}

	// JSON handler that writes structured logs
	handler := slog.NewJSONHandler(io.MultiWriter(file, os.Stdout), &slog.HandlerOptions{
		Level: slog.LevelDebug,
	})

	logger := slog.New(handler).With("service", serviceName)
	return logger
}

func main() {
	// Option 1: Direct to Loki (use with docker-compose-simple.yml)
	// logger := SetupLokiLogger("my-go-app", "http://localhost:3100")
	
	// Option 2: File-based (use with original docker-compose.yml + Promtail)
	// logger := SetupFileLogger("my-go-app")

	// Option 3: Handles loki and file based logging
	logger := SetupHybridLogger("my-go-app","http://localhost:3100")

	slog.SetDefault(logger)

	// Test logging
	slog.Info("Application starting", "version", "1.0.0", "port", 8080)
	slog.Error("Database connection failed", "error", "connection timeout", "retry_count", 3)
	slog.Warn("High memory usage detected", "memory_usage", "85%")
	slog.Debug("Processing request", "user_id", "12345", "endpoint", "/api/users")

	// Keep the application running to see logs
	fmt.Println("Logging test complete. Check Grafana at http://localhost:3000")
	fmt.Println("Press Ctrl+C to exit")
	select {}
}
