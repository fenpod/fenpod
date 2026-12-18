package tasks

type provisionCheckResult struct {
	OK     bool             `json:"ok"`
	Checks []provisionCheck `json:"checks"`
}

type provisionCheck struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Warning bool   `json:"warning,omitempty"`
	Detail  string `json:"detail,omitempty"`
}
