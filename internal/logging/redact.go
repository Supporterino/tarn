package logging

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/kubernetes-csi/csi-lib-utils/protosanitizer"
	"google.golang.org/protobuf/proto"
)

// unloggable is returned when v cannot be encoded; it never contains the input.
const unloggable = `{"error":"unloggable value"}`

// Redact returns v as compact JSON without HTML escaping, with secrets removed.
//
// Protobuf messages first go through protosanitizer, which strips fields marked csi_secret.
// Then every top-level key containing "secret" gets the value "redacted".
//
// Ported from bin/democratic-csi requestHandlerProxy (key.includes("secret")).
func Redact(v any) string {
	var raw []byte
	if m, ok := v.(proto.Message); ok {
		raw = []byte(protosanitizer.StripSecrets(m).String())
	} else {
		var err error
		if raw, err = json.Marshal(v); err != nil {
			return unloggable
		}
	}

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var tree any
	if err := dec.Decode(&tree); err != nil {
		return unloggable
	}
	if obj, ok := tree.(map[string]any); ok {
		for k := range obj {
			if strings.Contains(k, "secret") {
				obj[k] = "redacted"
			}
		}
	}

	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(tree); err != nil {
		return unloggable
	}
	return strings.TrimSuffix(out.String(), "\n")
}
