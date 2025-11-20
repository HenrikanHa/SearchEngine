package http

import (
	"encoding/json"
	"net/http"
)

// WriteJSON sends data to the browser as JSON
func WriteJSON(w http.ResponseWriter, data interface{}) {
	// Tell the browser the response is JSON
	w.Header().Set("Content-Type", "application/json")
	// Convert data to JSON and write it to the response
	json.NewEncoder(w).Encode(data)
}
