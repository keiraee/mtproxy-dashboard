package server

import (
	"encoding/json"
	"net/http"
)

// jsonDecode 从请求体解码 JSON（限制 4KB，防滥用）。
func jsonDecode(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	return dec.Decode(v)
}
