package planning

// KeepApart is s as a heuristic generation reads it (State.keepApart).
func KeepApart(s State) State {
	s.keepApart = true
	return s
}

// SavedIssues exposes the issues of a run's plan as the saved plan holds them.
var SavedIssues = savedIssues
