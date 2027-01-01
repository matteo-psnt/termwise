package allowlist

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

type parsedCommand struct {
	Name string
	Args []string
	// Globs is set when a word has an unquoted *, ? or [, so the command gets
	// file names that Args does not show.
	Globs bool
}

// misreadable reports whether a command has something the parser and bash are
// known to read differently, so that what is judged is not what would run:
//
//   - control characters: the parser drops a carriage return, bash keeps it;
//   - a backslash before a newline: after a $ or in a comment, only one of the
//     two joins the lines;
//   - a $ before a non-ASCII character: bash 3.2 takes it for a variable name.
func misreadable(command string) bool {
	for i := range len(command) {
		switch c := command[i]; {
		case c < ' ' && c != '\n' && c != '\t', c == 0x7f:
			return true
		case c == '\n' && i > 0 && command[i-1] == '\\':
			return true
		case c >= 0x80 && i > 0 && command[i-1] == '$':
			return true
		}
	}
	return false
}

func (e *ruleEngine) parseCommand(command string) ([]parsedCommand, error) {
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(command), "")
	if err != nil {
		return nil, errors.New("it could not be parsed")
	}
	if len(file.Stmts) != 1 {
		return nil, errors.New("it is more than one statement")
	}
	return e.parseStmt(file.Stmts[0])
}

func (e *ruleEngine) parseStmt(stmt *syntax.Stmt) ([]parsedCommand, error) {
	if stmt == nil || stmt.Cmd == nil {
		return nil, errors.New("part of it is empty")
	}
	if stmt.Negated || stmt.Background || stmt.Coprocess || stmt.Disown {
		return nil, errors.New("it negates a command or runs one in the background")
	}
	if err := e.validateRedirects(stmt.Redirs); err != nil {
		return nil, err
	}

	switch cmd := stmt.Cmd.(type) {
	case *syntax.CallExpr:
		segment, err := parseCallExpr(cmd)
		if err != nil {
			return nil, err
		}
		return []parsedCommand{segment}, nil
	case *syntax.BinaryCmd:
		switch cmd.Op {
		case syntax.Pipe, syntax.AndStmt, syntax.OrStmt:
		default:
			return nil, errors.New("it joins commands with an operator other than |, && or ||")
		}

		left, err := e.parseStmt(cmd.X)
		if err != nil {
			return nil, err
		}
		right, err := e.parseStmt(cmd.Y)
		if err != nil {
			return nil, err
		}
		return append(left, right...), nil
	default:
		return nil, errors.New("it uses a loop, subshell, function or other compound command")
	}
}

func parseCallExpr(cmd *syntax.CallExpr) (parsedCommand, error) {
	if len(cmd.Args) == 0 {
		return parsedCommand{}, errors.New("it only sets variables")
	}
	if err := validateAssignments(cmd.Assigns); err != nil {
		return parsedCommand{}, err
	}

	tokens := make([]string, 0, len(cmd.Args))
	globs := false
	for _, word := range cmd.Args {
		lit, ok := literalWord(word)
		if !ok {
			return parsedCommand{}, errNotLiteral
		}
		tokens = append(tokens, lit)
		globs = globs || strings.ContainsAny(unquoted(word), "*?[")
	}
	parsed := parsedCommandFromTokens(tokens)
	parsed.Globs = globs
	return parsed, nil
}

var errNotLiteral = errors.New("it uses a word only known when it runs, such as $VAR, $(...), {a,b} or an unquoted backslash")

func validateAssignments(assigns []*syntax.Assign) error {
	for _, assign := range assigns {
		if assign == nil || assign.Append || assign.Naked || assign.Index != nil || assign.Array != nil || assign.Name == nil {
			return errors.New("it sets a variable in a way only known when it runs")
		}
		name := assign.Name.Value
		pager := isPagerVar(name)
		if !harmlessEnvVar(name) && !pager {
			return fmt.Errorf("setting %s requires approval", name)
		}
		value := ""
		if assign.Value != nil {
			lit, ok := literalWord(assign.Value)
			if !ok {
				return errors.New("it sets a variable in a way only known when it runs")
			}
			value = lit
		}
		// The pager variables name a program. Only cat (found on PATH, which
		// cannot be set here) and the empty value, which turns the pager
		// off, are harmless; this allows the common GIT_PAGER=cat git log.
		if pager && value != "" && value != "cat" {
			return fmt.Errorf("setting %s to anything but cat requires approval", name)
		}
	}
	return nil
}

// harmlessEnvVar reports whether a variable is safe to set in front of an
// allowlisted command. A literal value is not enough: PAGER, GIT_EXTERNAL_DIFF,
// LESSOPEN, LD_PRELOAD, BASH_ENV, PATH and many more make a read-only command
// run whatever the value names. So this is an allow list of variables that
// only change formatting or locale, and everything else needs approval.
func harmlessEnvVar(name string) bool {
	switch name {
	case "LANG", "LANGUAGE", "TZ", "NO_COLOR", "CLICOLOR", "CLICOLOR_FORCE", "COLUMNS", "LINES", "TERM":
		return true
	}
	return strings.HasPrefix(name, "LC_")
}

func isPagerVar(name string) bool {
	return name == "PAGER" || name == "GIT_PAGER"
}

// literalWord returns the exact argument bash makes of a word, or false when
// that is not certain from the text alone. The rules compare arguments with
// flag names, so a word read even slightly differently from bash (\-delete,
// {-o,out}) would hide a flag from them.
//
// Globs are the one expansion let through: callers have to check for them.
func literalWord(word *syntax.Word) (string, bool) {
	if word == nil {
		return "", false
	}
	raw := unquoted(word)
	if strings.Contains(raw, `\`) {
		// Find's operators are the only escapes needed in practice; anything
		// else can be quoted instead.
		switch raw {
		case `\;`, `\(`, `\)`, `\!`:
			return raw[1:], len(word.Parts) == 1
		}
		return "", false
	}
	// Bash expands braces around a comma or a range, and leaves {} and
	// HEAD@{1} alone.
	if _, inner, ok := strings.Cut(raw, "{"); ok && (strings.Contains(inner, ",") || strings.Contains(inner, "..")) {
		return "", false
	}

	var b strings.Builder
	for _, part := range word.Parts {
		switch part := part.(type) {
		case *syntax.Lit:
			b.WriteString(part.Value)
		case *syntax.SglQuoted:
			if part.Dollar {
				return "", false
			}
			b.WriteString(part.Value)
		case *syntax.DblQuoted:
			if part.Dollar {
				return "", false
			}
			for _, inner := range part.Parts {
				lit, ok := inner.(*syntax.Lit)
				if !ok {
					return "", false
				}
				b.WriteString(dblQuoteEscapes.Replace(lit.Value))
			}
		default:
			return "", false
		}
	}
	return b.String(), true
}

// dblQuoteEscapes undoes the only escapes bash knows inside double quotes; a
// backslash before anything else stays.
var dblQuoteEscapes = strings.NewReplacer(`\\`, `\`, `\"`, `"`, "\\`", "`", `\$`, `$`)

// unquoted returns the parts of a word outside quotes, where the shell acts on
// special characters.
func unquoted(word *syntax.Word) string {
	var b strings.Builder
	for _, part := range word.Parts {
		if lit, ok := part.(*syntax.Lit); ok {
			b.WriteString(lit.Value)
		}
	}
	return b.String()
}

// parsedCommandFromTokens splits a command's words, of which there must be at
// least one, into its name and arguments.
//
// The name is kept exactly as written. Rules are keyed by bare names that the
// shell looks up on PATH; a word with a slash runs that file instead, so ./ls
// or /tmp/x/cat is some other program that only shares a name. Leaving the
// slash in means no rule matches and it needs approval.
func parsedCommandFromTokens(tokens []string) parsedCommand {
	return parsedCommand{Name: tokens[0], Args: slices.Clone(tokens[1:])}
}
