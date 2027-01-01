package keybinding

// reserved holds the keys that shells and terminals need for basic editing,
// with why each can't be bound. Other shell shortcuts (^A, ^K, ^R…) are left
// out: giving one of those up is the user's choice.
var reserved = map[string]string{
	"^M":  "Ctrl+M is Enter",
	"^J":  "Ctrl+J is Enter",
	"^I":  "Ctrl+I is Tab",
	"^[":  "Ctrl+[ is Esc",
	"^H":  "Ctrl+H is Backspace",
	"^?":  "Ctrl+? is Backspace",
	"^C":  "Ctrl+C interrupts commands",
	"^D":  "Ctrl+D closes the shell",
	"^Z":  "Ctrl+Z suspends commands",
	"^S":  "Ctrl+S pauses terminal output",
	"^Q":  "Ctrl+Q resumes terminal output",
	`\e[`: "Alt+[ starts the arrow keys' sequences",
	`\eO`: "Alt+Shift+O starts the function keys' sequences",
}

// Reserved returns why binding, a zsh bindkey string from KeyMsgToZsh, would
// break basic shell editing, or "" when it is free to use.
func Reserved(binding string) string {
	return reserved[binding]
}
