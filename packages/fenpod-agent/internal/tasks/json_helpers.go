package tasks

import "encoding/json"

func encodeJSON(v any) (json.RawMessage, error) {
	return json.Marshal(v)
}

func encodeJSONMust(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage("{}")
	}
	return b
}
