// internal/completion/completion.go

// Package completion writes tab completion scripts for bash, zsh, fish and
// PowerShell. They're made from the commands' own flag definitions, so
// they never fall out of step with them.
package completion

import (
	"flag"
	"fmt"
	"sort"
	"strings"
)

// Command is shellrecap or one of its subcommands
type Command struct {
	Name  string // "" for shellrecap itself
	About string // a few words on what it does
	Flags *flag.FlagSet
	// Values are the choices of flags that take one of a few values
	Values map[string][]string
	// Args are the choices of its first argument, like the shells of
	// `shellrecap completion`
	Args []string
}

// Shells are the shells there are scripts for
var Shells = []string{"bash", "zsh", "fish", "powershell"}

type flagInfo struct {
	name, usage string
	takesValue  bool
	values      []string
}

// flags lists a command's flags, sorted by name
func (c Command) flags() []flagInfo {
	var out []flagInfo
	if c.Flags == nil {
		return out
	}
	c.Flags.VisitAll(func(f *flag.Flag) {
		// Boolean flags don't take a value
		isBool := false
		if b, ok := f.Value.(interface{ IsBoolFlag() bool }); ok {
			isBool = b.IsBoolFlag()
		}
		out = append(out, flagInfo{name: f.Name, usage: short(f.Usage), takesValue: !isBool, values: c.Values[f.Name]})
	})
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

// short is the first clause of a flag's help, without characters the
// shells' completion syntax treats specially
func short(usage string) string {
	if i := strings.IndexAny(usage, ":(;"); i > 0 {
		usage = usage[:i]
	}
	return strings.TrimSpace(strings.NewReplacer("[", "", "]", "", "'", "", "\"", "", "`", "", "$", "", "\\", "").
		Replace(usage))
}

// Script writes the completion script for a shell
func Script(shell string, root Command, subs []Command) (string, error) {
	switch shell {
	case "bash":
		return bash(root, subs), nil
	case "zsh":
		return zsh(root, subs), nil
	case "fish":
		return fish(root, subs), nil
	case "powershell", "pwsh":
		return powershell(root, subs), nil
	}
	return "", fmt.Errorf("no completions for %q (use %s)", shell, strings.Join(Shells, ", "))
}

func dashed(fs []flagInfo) []string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = "--" + f.name
	}
	return out
}

func bash(root Command, subs []Command) string {
	var b strings.Builder
	b.WriteString("# shellrecap completions for bash. Load them with:\n" +
		"#   source <(shellrecap completion bash)\n" +
		"_shellrecap() {\n" +
		"    local cur=\"${COMP_WORDS[COMP_CWORD]}\" prev=\"${COMP_WORDS[COMP_CWORD-1]}\" sub=\"\"\n" +
		"    if [[ ${COMP_CWORD} -gt 1 && ${COMP_WORDS[1]} != -* ]]; then sub=\"${COMP_WORDS[1]}\"; fi\n" +
		"    case \"$sub:$prev\" in\n")
	for _, c := range append([]Command{root}, subs...) {
		for _, f := range c.flags() {
			if len(f.values) > 0 {
				fmt.Fprintf(&b, "        %s:--%s|%s:-%s) COMPREPLY=($(compgen -W %q -- \"$cur\")); return ;;\n",
					c.Name, f.name, c.Name, f.name, strings.Join(f.values, " "))
			}
		}
		if len(c.Args) > 0 {
			fmt.Fprintf(&b, "        %s:%s) COMPREPLY=($(compgen -W %q -- \"$cur\")); return ;;\n",
				c.Name, c.Name, strings.Join(c.Args, " "))
		}
	}
	b.WriteString("    esac\n    case \"$prev\" in\n")
	b.WriteString("        --out|-out) COMPREPLY=($(compgen -d -- \"$cur\")); return ;;\n")
	var valued []string
	seen := map[string]bool{"out": true}
	for _, c := range append([]Command{root}, subs...) {
		for _, f := range c.flags() {
			if f.takesValue && len(f.values) == 0 && !seen[f.name] {
				seen[f.name] = true
				valued = append(valued, "--"+f.name, "-"+f.name)
			}
		}
	}
	if len(valued) > 0 {
		fmt.Fprintf(&b, "        %s) return ;;\n", strings.Join(valued, "|"))
	}
	b.WriteString("    esac\n    local opts\n    case \"$sub\" in\n")
	for _, c := range subs {
		fmt.Fprintf(&b, "        %s) opts=%q ;;\n", c.Name, strings.Join(dashed(c.flags()), " "))
	}
	var names []string
	for _, c := range subs {
		names = append(names, c.Name)
	}
	fmt.Fprintf(&b, "        *) opts=%q\n", strings.Join(dashed(root.flags()), " "))
	fmt.Fprintf(&b, "           if [[ ${COMP_CWORD} -eq 1 ]]; then opts=\"%s $opts\"; fi ;;\n", strings.Join(names, " "))
	b.WriteString("    esac\n    COMPREPLY=($(compgen -W \"$opts\" -- \"$cur\"))\n}\n" +
		"complete -F _shellrecap shellrecap\n")
	return b.String()
}

// zshSpec is a flag in zsh's _arguments syntax
func zshSpec(f flagInfo) string {
	spec := "--" + f.name + "[" + f.usage + "]"
	switch {
	case len(f.values) > 0:
		spec += ":" + f.name + ":(" + strings.Join(f.values, " ") + ")"
	case f.takesValue && (f.name == "out"):
		spec += ":" + f.name + ":_files -/"
	case f.takesValue:
		spec += ":" + f.name + ": "
	}
	return "'" + spec + "'"
}

func zsh(root Command, subs []Command) string {
	var b strings.Builder
	b.WriteString("#compdef shellrecap\n# shellrecap completions for zsh. Load them with:\n" +
		"#   source <(shellrecap completion zsh)\n" +
		"_shellrecap() {\n    local -a commands\n    commands=(\n")
	for _, c := range subs {
		fmt.Fprintf(&b, "        '%s:%s'\n", c.Name, c.About)
	}
	b.WriteString("    )\n    if (( CURRENT > 2 )) && [[ ${words[2]} != -* ]]; then\n" +
		"        local sub=${words[2]}\n        shift words\n        (( CURRENT-- ))\n        case $sub in\n")
	for _, c := range subs {
		fmt.Fprintf(&b, "            %s) _arguments", c.Name)
		for _, f := range c.flags() {
			b.WriteString(" \\\n                " + zshSpec(f))
		}
		if len(c.Args) > 0 {
			fmt.Fprintf(&b, " \\\n                '1:%s:(%s)'", c.Name, strings.Join(c.Args, " "))
		}
		b.WriteString(" ;;\n")
	}
	b.WriteString("        esac\n        return\n    fi\n    _arguments")
	for _, f := range root.flags() {
		b.WriteString(" \\\n        " + zshSpec(f))
	}
	b.WriteString(" \\\n        '1: :{_describe command commands}'\n}\n" +
		"if [[ $zsh_eval_context[-1] == loadautofunc ]]; then\n    _shellrecap \"$@\"\nelse\n" +
		"    compdef _shellrecap shellrecap\nfi\n")
	return b.String()
}

func fish(root Command, subs []Command) string {
	var b strings.Builder
	var names []string
	for _, c := range subs {
		names = append(names, c.Name)
	}
	b.WriteString("# shellrecap completions for fish. Load them with:\n" +
		"#   shellrecap completion fish | source\ncomplete -c shellrecap -f\n")
	for _, c := range subs {
		fmt.Fprintf(&b, "complete -c shellrecap -n __fish_use_subcommand -a %s -d '%s'\n", c.Name, c.About)
	}
	write := func(cond string, c Command) {
		for _, f := range c.flags() {
			line := fmt.Sprintf("complete -c shellrecap -n '%s' -l %s", cond, f.name)
			switch {
			case len(f.values) > 0:
				line += fmt.Sprintf(" -x -a '%s'", strings.Join(f.values, " "))
			case f.takesValue && f.name == "out":
				line += " -r -F"
			case f.takesValue:
				line += " -x"
			}
			b.WriteString(line + fmt.Sprintf(" -d '%s'\n", f.usage))
		}
		if len(c.Args) > 0 {
			fmt.Fprintf(&b, "complete -c shellrecap -n '%s' -a '%s'\n", cond, strings.Join(c.Args, " "))
		}
	}
	write("not __fish_seen_subcommand_from "+strings.Join(names, " "), root)
	for _, c := range subs {
		write("__fish_seen_subcommand_from "+c.Name, c)
	}
	return b.String()
}

func psList(items []string) string {
	quoted := make([]string, len(items))
	for i, s := range items {
		quoted[i] = "'" + s + "'"
	}
	return "@(" + strings.Join(quoted, ", ") + ")"
}

func powershell(root Command, subs []Command) string {
	var b strings.Builder
	var names []string
	for _, c := range subs {
		names = append(names, c.Name)
	}
	b.WriteString("# shellrecap completions for PowerShell. Load them with:\n" +
		"#   shellrecap completion powershell | Out-String | Invoke-Expression\n" +
		"Register-ArgumentCompleter -Native -CommandName shellrecap, shellrecap.exe -ScriptBlock {\n" +
		"    param($wordToComplete, $commandAst, $cursorPosition)\n" +
		"    $words = @($commandAst.CommandElements | ForEach-Object { $_.ToString() })\n" +
		"    $sub = ''\n" +
		"    if ($words.Count -gt 1 -and -not $words[1].StartsWith('-') -and ($words.Count -gt 2 -or $wordToComplete -eq '')) { $sub = $words[1] }\n" +
		"    $prev = if ($wordToComplete -eq '') { $words[-1] } elseif ($words.Count -gt 1) { $words[-2] } else { '' }\n" +
		"    $flags = @{\n")
	fmt.Fprintf(&b, "        '' = %s\n", psList(dashed(root.flags())))
	for _, c := range subs {
		fmt.Fprintf(&b, "        '%s' = %s\n", c.Name, psList(dashed(c.flags())))
	}
	b.WriteString("    }\n    $values = @{\n")
	for _, c := range append([]Command{root}, subs...) {
		for _, f := range c.flags() {
			if len(f.values) > 0 {
				fmt.Fprintf(&b, "        '%s:--%s' = %s\n", c.Name, f.name, psList(f.values))
			}
		}
		if len(c.Args) > 0 {
			fmt.Fprintf(&b, "        '%s:%s' = %s\n", c.Name, c.Name, psList(c.Args))
		}
	}
	b.WriteString("    }\n" +
		"    $key = $sub + ':' + ($prev -replace '^-+', '--')\n" +
		"    if ($values.ContainsKey($key)) { $candidates = $values[$key] }\n" +
		"    else {\n" +
		"        $candidates = $flags[$sub]\n" +
		"        if ($sub -eq '' -and ($words.Count -eq 1 -or ($words.Count -eq 2 -and $wordToComplete -ne ''))) {\n" +
		"            $candidates = " + psList(names) + " + $candidates\n" +
		"        }\n" +
		"    }\n" +
		"    $candidates | Where-Object { $_ -like \"$wordToComplete*\" } | ForEach-Object {\n" +
		"        [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)\n" +
		"    }\n}\n")
	return b.String()
}
