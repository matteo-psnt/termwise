package allowlist

import (
	"slices"
	"strings"
)

func defaultValidators() map[string]validator {
	return map[string]validator{
		"bat":        validateBatCommand,
		"dasel":      validateDaselCommand,
		"date":       validateDateCommand,
		"find":       validateFindCommand,
		"go":         validateGoCommand,
		"hostname":   validateHostnameCommand,
		"nvidia-smi": validateNvidiaSmiCommand,
		"npm":        validateNpmCommand,
		"printf":     validatePrintfCommand,
		"sysctl":     validateSysctlCommand,
		"uniq":       validateUniqCommand,
		"xargs":      validateXargsCommand,
		"xxd":        validateXxdCommand,
	}
}

func validateFindCommand(e *ruleEngine, cmd parsedCommand) string {
	for i := 0; i < len(cmd.Args); i++ {
		switch cmd.Args[i] {
		case "-delete", "-ok", "-okdir", "-execdir":
			return "find's " + cmd.Args[i] + " action requires approval"
		case "-exec":
			words := findExecWords(cmd.Args[i+1:])
			if len(words) == 0 {
				return "find -exec without a command and terminator requires approval"
			}
			nested := parsedCommandFromTokens(words)
			if reason := e.builtinReason(nested); reason != "" {
				return "find -exec: " + reason
			}
			// {} stands for paths known only when find runs, and + passes many.
			if strings.Contains(strings.Join(words, " "), "{}") && !e.argumentProof(nested.Name) {
				return "find -exec passes " + nested.Name + " paths found at run time, which it could take as a flag or an output file"
			}
			i += len(words) + 1
		}
	}
	return ""
}

// findExecWords returns the command in the words after -exec, up to what find
// ends it at: a ";", or a "+" straight after "{}". Any other "+" is one of the
// command's own arguments. It returns nil when nothing ends the command.
func findExecWords(args []string) []string {
	for i, arg := range args {
		if arg == ";" || (arg == "+" && i > 0 && args[i-1] == "{}") {
			return args[:i]
		}
	}
	return nil
}

// goReadFlags are the go flags that only choose what to print. Others can write
// files (-fix, -debug-trace, -gcflags=-cpuprofile=f) or run a program
// (-toolexec, -vettool), and new ones appear with Go releases, so any flag not
// listed needs approval.
var goReadFlags = []string{
	"C", "a", "all", "c", "changed", "cmd", "compiled", "deps", "e", "export", "f", "find", "json", "m",
	"mod", "race", "retracted", "short", "src", "tags", "test", "u", "v", "versions",
}

func validateGoCommand(e *ruleEngine, cmd parsedCommand) string {
	isEnv := firstPositional(e.ruleMetadata(cmd.Name), cmd.Args) == "env"
	for _, tok := range cmd.Args {
		name := goFlagName(tok)
		switch {
		case name == "":
		case isEnv && (name == "w" || name == "u"):
			return "go env -" + name + " writes the go env file"
		case !slices.Contains(goReadFlags, name):
			return "go's -" + name + " flag requires approval"
		case name == "mod" && !strings.HasSuffix(tok, "=readonly") && !strings.HasSuffix(tok, "=vendor"):
			return "go's -mod flag can rewrite go.mod"
		}
	}
	return ""
}

// goFlagName returns the name of a Go-style flag: the flag package accepts
// -name and --name alike, with an optional =value. Non-flags give "".
func goFlagName(tok string) string {
	if len(tok) < 2 || tok[0] != '-' || tok == "--" {
		return ""
	}
	name := strings.TrimPrefix(strings.TrimPrefix(tok, "-"), "-")
	name, _, _ = strings.Cut(name, "=")
	return name
}

func validateSysctlCommand(_ *ruleEngine, cmd parsedCommand) string {
	for _, tok := range cmd.Args {
		if strings.Contains(tok, "=") {
			return "setting a sysctl value requires approval"
		}
	}
	return ""
}

// validateXargsCommand approves xargs only when the nested command it would
// run is itself approved by the builtin allowlist and is argument-proof (see
// argumentProof).
//
// The validator parses xargs's own flags to locate the nested command start
// index. Any flag not in the known set causes an immediate rejection — this
// produces false negatives (safe commands require manual approval) but never
// false positives (dangerous commands auto-approved).
//
// Safety constraints:
//   - -a / --arg-file is always rejected: it reads input from a file instead
//     of the pipeline, changing the input source in a way we cannot reason about.
//   - Combined short flags (e.g. -rn10) are rejected: getopt combining semantics
//     are ambiguous in terms of which flags consume values.
//   - Unknown flags are rejected rather than assumed safe.
func validateXargsCommand(e *ruleEngine, cmd parsedCommand) string {
	i := 0
	for i < len(cmd.Args) {
		tok := cmd.Args[i]

		// "--" ends options; everything after is the nested command.
		if tok == "--" {
			i++
			break
		}
		// Non-flag token: the nested command starts here.
		if !strings.HasPrefix(tok, "-") {
			break
		}

		// -a / --arg-file: reads input from a file rather than the pipeline.
		if tok == "-a" || tok == "--arg-file" || strings.HasPrefix(tok, "--arg-file=") {
			return "xargs -a reads its arguments from a file, which requires approval"
		}

		if isXargsOptionalValueFlag(tok) {
			i++
			continue
		}

		// Long flags (--flag, --flag=value, or --flag value).
		if strings.HasPrefix(tok, "--") {
			if idx := strings.IndexByte(tok, '='); idx >= 0 {
				// --flag=value: inline, one token.
				if isXargsLongValueFlag(tok[:idx]) {
					i++
					continue
				}
				return xargsUnknownFlag(tok)
			}
			// --flag without "=".
			if isXargsLongValueFlag(tok) {
				if i+1 >= len(cmd.Args) {
					return "xargs's " + tok + " flag is missing its value"
				}
				i += 2 // value is the next token
				continue
			}
			if isXargsStandaloneFlag(tok) {
				i++
				continue
			}
			return xargsUnknownFlag(tok)
		}

		// Short flags.
		// A two-byte token is the flag letter alone (e.g. -n).
		// A longer token uses the first two bytes as the flag and the rest
		// as an inline value (e.g. -n10, -I{}, -P4).
		// Combined flags like -rn10 have an unknown flag letter in position 2
		// (after -r) and are rejected conservatively.
		if len(tok) < 2 {
			return xargsUnknownFlag(tok)
		}
		flagLetter := tok[:2]
		if isXargsShortValueFlag(flagLetter) {
			if len(tok) > 2 {
				i++ // inline value (e.g. -n10)
			} else {
				if i+1 >= len(cmd.Args) {
					return "xargs's " + tok + " flag is missing its value"
				}
				i += 2 // separate value (e.g. -n 10)
			}
			continue
		}
		if isXargsStandaloneFlag(tok) {
			i++
			continue
		}
		return xargsUnknownFlag(tok) // unknown or combined short flag
	}

	// No nested command: xargs defaults to running echo, which is safe.
	if i >= len(cmd.Args) {
		return ""
	}

	nested := parsedCommandFromTokens(cmd.Args[i:])
	if xargsReplacesName(cmd.Args[:i], nested.Name) {
		return "xargs could replace the name of the command it runs"
	}
	if reason := e.builtinReason(nested); reason != "" {
		return "xargs runs a command that needs approval: " + reason
	}
	if !e.argumentProof(nested.Name) {
		return "xargs passes " + nested.Name + " arguments read at run time, which could turn on a flag that requires approval"
	}
	return ""
}

func xargsUnknownFlag(tok string) string {
	return "xargs's " + tok + " flag is not known to be safe"
}

// argumentProof reports whether a command is safe whatever arguments it is
// given: its rule has no denied flags, no validator and no subcommand list.
//
// xargs appends words read from stdin at run time (or splices them in with
// -I), so echo -delete | xargs find . runs find . -delete. The words a command
// line shows are not the words the nested command gets, so only a command no
// argument can make unsafe may run under xargs.
func (e *ruleEngine) argumentProof(name string) bool {
	for _, rule := range e.builtinRules {
		if rule.Cmd != name {
			continue
		}
		return len(rule.Deny.Flags) == 0 && len(rule.Allow.Subcommands) == 0 && e.validators[name] == nil
	}
	return false
}

// isXargsShortValueFlag reports whether the two-byte string (e.g. "-n") is a
// short xargs flag that takes a value as the next token or inline.
func isXargsShortValueFlag(flag string) bool {
	switch flag {
	case "-d", // --delimiter
		"-E", // end-of-file string
		"-I", // replacement string (see also -i handled separately)
		"-L", // --max-lines
		"-n", // --max-args
		"-P", // --max-procs
		"-s": // --max-chars
		return true
	}
	return false
}

// isXargsLongValueFlag reports whether the long flag name (without "=") takes
// a value as the next token or inline after "=".
func isXargsLongValueFlag(flag string) bool {
	switch flag {
	case "--delimiter",
		"--max-args",
		"--max-procs",
		"--max-chars":
		return true
	}
	return false
}

// xargsReplacesName reports whether one of the options may be a replacement
// string found in the command's name. GNU xargs puts its input there as well:
// xargs -I cat cat runs whatever it reads.
func xargsReplacesName(options []string, name string) bool {
	for _, tok := range options {
		for _, flag := range []string{"-I", "-i", "--replace="} {
			tok = strings.TrimPrefix(tok, flag)
		}
		if tok != "" && strings.Contains(name, tok) {
			return true
		}
	}
	return false
}

// isXargsOptionalValueFlag reports whether tok is a flag whose value may be
// left out, and so is only ever attached: -l cat runs cat, where -L cat would
// take it as the number of lines.
func isXargsOptionalValueFlag(tok string) bool {
	name, _, _ := strings.Cut(tok, "=")
	switch name {
	case "--replace", "--max-lines", "--eof":
		return true
	}
	return strings.HasPrefix(tok, "-i") || strings.HasPrefix(tok, "-l")
}

// isXargsStandaloneFlag reports whether the flag takes no value.
func isXargsStandaloneFlag(flag string) bool {
	switch flag {
	case "-r", "--no-run-if-empty",
		"-t", "--verbose",
		"-x", "--exit",
		"-0", "--null",
		"-p", "--interactive",
		"-o", "--open-tty",
		"--show-limits",
		"--version",
		"--help":
		return true
	}
	return false
}

// validateBatCommand rejects bat cache, whose --build and --clear rewrite or
// delete bat's syntax cache. bat only treats cache as a subcommand in first
// place, but rejecting the word anywhere keeps this simple; a file named
// cache costs one prompt.
func validateBatCommand(_ *ruleEngine, cmd parsedCommand) string {
	if slices.Contains(cmd.Args, "cache") {
		return "bat cache rewrites or deletes bat's cache"
	}
	return ""
}

// validateDaselCommand rejects dasel's write subcommands. cobra finds a
// subcommand after root flags whose values it knows and this does not, so
// the words are rejected wherever they appear.
func validateDaselCommand(_ *ruleEngine, cmd parsedCommand) string {
	for _, tok := range cmd.Args {
		if tok == "put" || tok == "delete" {
			return "dasel " + tok + " writes the file"
		}
	}
	return ""
}

// validateNpmCommand allows only registry package names as operands. A URL or
// a user/repo makes npm fetch it with git.
func validateNpmCommand(e *ruleEngine, cmd parsedCommand) string {
	if !slices.Contains([]string{"view", "info", "show"}, firstPositional(e.ruleMetadata(cmd.Name), cmd.Args)) {
		return ""
	}
	for _, tok := range cmd.Args {
		if strings.HasPrefix(tok, "-") {
			continue
		}
		name, scoped := strings.CutPrefix(tok, "@")
		if strings.Contains(tok, ":") || strings.Count(name, "/") > 1 || (strings.Contains(name, "/") && !scoped) {
			return "npm may fetch " + tok + " with git"
		}
	}
	return ""
}

// validatePrintfCommand rejects bash's printf -v, which sets a variable:
// printf -v PATH . makes the next command run from the current directory.
func validatePrintfCommand(_ *ruleEngine, cmd parsedCommand) string {
	if len(cmd.Args) > 0 && strings.HasPrefix(cmd.Args[0], "-v") {
		return "printf -v sets a variable"
	}
	return ""
}

// validateXxdCommand rejects a second operand, which xxd writes its output
// to (a second operand of "-" is stdout). xxd stops reading options at the
// first operand, so every word after it is an operand, dashes or not.
func validateXxdCommand(_ *ruleEngine, cmd parsedCommand) string {
	var operands []string
	for i := 0; i < len(cmd.Args); i++ {
		tok := cmd.Args[i]
		if tok == "--" {
			operands = append(operands, cmd.Args[i+1:]...)
			break
		}
		if len(tok) < 2 || tok[0] != '-' {
			operands = append(operands, cmd.Args[i:]...)
			break
		}
		// xxd reads --flag as -flag. Only a flag written exactly takes the
		// next word as its value; when unsure, the word counts as an operand,
		// which can only cost a prompt.
		word := tok
		if strings.HasPrefix(word, "--") {
			word = word[1:]
		}
		switch word {
		case "-c", "-cols", "-g", "-groupsize", "-l", "-len", "-n", "-name", "-o", "-offset", "-s", "-seek", "-R":
			i++
		}
	}
	if len(operands) < 2 || (len(operands) == 2 && operands[1] == "-") {
		return ""
	}
	return "xxd writes to the output file " + operands[1]
}

// validateUniqCommand rejects a second operand, which uniq writes its output
// to. Only exact value flags skip their value; anything unsure counts as an
// operand.
func validateUniqCommand(_ *ruleEngine, cmd parsedCommand) string {
	operands := 0
	for i := 0; i < len(cmd.Args); i++ {
		tok := cmd.Args[i]
		if tok == "--" {
			operands += len(cmd.Args) - i - 1
			break
		}
		if len(tok) < 2 || tok[0] != '-' {
			operands++
			continue
		}
		switch tok {
		case "-f", "-s", "-w", "--skip-fields", "--skip-chars", "--check-chars":
			i++
		}
	}
	if operands < 2 {
		return ""
	}
	return "uniq with a second file writes its output to that file"
}

// validateDateCommand rejects setting the clock: -s/--set, or an operand that
// is not a +FORMAT, which GNU and BSD date both take as the new time (BSD
// date -j only parses it, so operands are fine there).
//
// Short flags are scanned as getopt bundles. d, f, r, v and z take a value
// (the rest of the bundle, or the next word); I takes only an attached one,
// so -Iseconds does not hide an s.
func validateDateCommand(_ *ruleEngine, cmd parsedCommand) string {
	noSet := false
	var operands []string
	for i := 0; i < len(cmd.Args); i++ {
		tok := cmd.Args[i]
		if tok == "--" {
			operands = append(operands, cmd.Args[i+1:]...)
			break
		}
		if len(tok) < 2 || tok[0] != '-' {
			operands = append(operands, tok)
			continue
		}
		if strings.HasPrefix(tok, "--") {
			if tokenMatchesDeniedFlag(tok, "--set") {
				return "date --set sets the clock"
			}
			switch tok {
			case "--date", "--file", "--reference":
				i++
			}
			continue
		}
	scan:
		for j := 1; j < len(tok); j++ {
			switch tok[j] {
			case 's':
				return "date -s sets the clock"
			case 'j':
				noSet = true
			case 'I':
				break scan
			case 'd', 'f', 'r', 'v', 'z':
				if j == len(tok)-1 {
					i++
				}
				break scan
			}
		}
	}
	if noSet {
		return ""
	}
	for _, op := range operands {
		if !strings.HasPrefix(op, "+") {
			return "date " + op + " sets the clock"
		}
	}
	return ""
}

// validateHostnameCommand allows only flags that print a name or address.
// An operand, -F/--file or -b/--boot sets the hostname, so anything not
// known to read fails closed.
func validateHostnameCommand(_ *ruleEngine, cmd parsedCommand) string {
	for _, tok := range cmd.Args {
		switch tok {
		case "-s", "--short", "-f", "--fqdn", "--long", "-d", "--domain",
			"-i", "--ip-address", "-I", "--all-ip-addresses", "-A", "--all-fqdns",
			"-a", "--alias", "-y", "--yp", "--nis", "-v", "--verbose",
			"-h", "--help", "-V", "--version":
		default:
			return "hostname " + tok + " may set the hostname"
		}
	}
	return ""
}

// validateNvidiaSmiCommand allows only nvidia-smi's query forms. Most of its
// other flags (-r, -pm, -pl, -ac, -lgc, -c, -e, -mig, ...) and subcommands
// change GPU state, and -f writes a log file, so anything not known to read
// fails closed.
func validateNvidiaSmiCommand(_ *ruleEngine, cmd parsedCommand) string {
	args := cmd.Args
	if len(args) > 0 && args[0] == "topo" {
		for _, tok := range args[1:] {
			if tok != "-m" && tok != "--matrix" {
				return nvidiaSmiUnknown("topo " + tok)
			}
		}
		return ""
	}
	for i := 0; i < len(args); i++ {
		tok := args[i]
		name, _, hasValue := strings.Cut(tok, "=")
		switch name {
		case "-L", "--list-gpus", "-q", "--query", "-x", "--xml-format",
			"-u", "--unit", "-h", "--help", "--version":
			if hasValue {
				return nvidiaSmiUnknown(tok)
			}
		case "-d", "--display", "-i", "--id", "-l", "--loop", "-lms", "--loop-ms",
			"--format", "--query-gpu", "--query-compute-apps", "--query-accounted-apps",
			"--query-retired-pages", "--query-remapped-rows", "--query-supported-clocks":
			if !hasValue {
				if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
					return "nvidia-smi's " + tok + " flag is missing its value"
				}
				i++
			}
		default:
			return nvidiaSmiUnknown(tok)
		}
	}
	return ""
}

func nvidiaSmiUnknown(arg string) string {
	return "nvidia-smi's " + arg + " is not a known read-only query"
}
