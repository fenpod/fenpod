package apply

// failGuestScriptRow marks a package step row as failed with a stable message.
func failGuestScriptRow(row map[string]any, msg string) (map[string]any, string) {
	row["status"] = "error"
	row["message"] = msg
	return row, msg
}
