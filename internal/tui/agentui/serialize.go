package agentui

import "github.com/matteo-psnt/termwise/internal/history"

// serializeThread converts a []ThreadEntry to []history.SerializedEntry.
func serializeThread(entries []ThreadEntry) []history.SerializedEntry {
	out := make([]history.SerializedEntry, 0, len(entries))
	for _, e := range entries {
		if _, ok := e.(TurnEndEntry); ok {
			continue // drawn for the live thread only
		}
		out = append(out, serializeEntry(e))
	}
	return out
}

func serializeEntry(e ThreadEntry) history.SerializedEntry {
	switch v := e.(type) {
	case UserEntry:
		return history.SerializedEntry{Type: history.EntryTypeUser, Content: v.Content}
	case AssistantEntry:
		return history.SerializedEntry{Type: history.EntryTypeAssistant, Content: v.Content}
	case ThinkingEntry:
		return history.SerializedEntry{Type: history.EntryTypeThinking, Content: v.Content}
	case ToolEntry:
		return history.SerializedEntry{Type: history.EntryTypeTool, Name: v.Name, Detail: v.Detail, Content: v.Output, IsError: v.IsError}
	case CommandEntry:
		return history.SerializedEntry{Type: history.EntryTypeCommand, Content: v.Content}
	case ErrorEntry:
		return history.SerializedEntry{Type: history.EntryTypeError, Content: v.Content}
	default:
		return history.SerializedEntry{Type: history.EntryTypeError, Content: "[unknown entry type]"}
	}
}

// deserializeThread converts []history.SerializedEntry back to []ThreadEntry.
func deserializeThread(entries []history.SerializedEntry) []ThreadEntry {
	out := make([]ThreadEntry, 0, len(entries))
	for _, e := range entries {
		if te := deserializeEntry(e); te != nil {
			out = append(out, te)
		}
	}
	return out
}

func deserializeEntry(e history.SerializedEntry) ThreadEntry {
	switch e.Type {
	case history.EntryTypeUser:
		return UserEntry{Content: e.Content}
	case history.EntryTypeAssistant:
		return AssistantEntry{Content: e.Content}
	case history.EntryTypeThinking:
		return ThinkingEntry{Content: e.Content, Done: true}
	case history.EntryTypeTool:
		return ToolEntry{Name: e.Name, Detail: e.Detail, Done: true, Output: e.Content, IsError: e.IsError}
	case history.EntryTypeCommand:
		return CommandEntry{Content: e.Content}
	case history.EntryTypeError:
		return ErrorEntry{Content: e.Content}
	default:
		return nil
	}
}
