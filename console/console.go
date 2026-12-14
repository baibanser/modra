package console

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// ErrInvalidCommand is returned when a Command definition or its parsed input
// is invalid.
var ErrInvalidCommand = errors.New("console: invalid command")

var (
	commandNamePattern  = regexp.MustCompile(`^[a-z][a-z0-9:_-]*$`)
	argumentNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	optionNamePattern   = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
)

// OptionKind describes how an option consumes arguments.
type OptionKind int

const (
	// OptionString consumes a value (--name=value or --name value).
	OptionString OptionKind = iota
	// OptionBool is a switch (--name or --name=true|false).
	OptionBool
)

// Argument is a positional command argument.
type Argument struct {
	Name        string
	Required    bool
	Description string
}

// Option is a long-form flag (--name). Short flags are not supported.
type Option struct {
	Name        string
	Kind        OptionKind
	Default     string
	Description string
}

// Command is a console command. Run must not call os.Exit; errors are returned
// to the caller.
type Command struct {
	Name         string
	Description  string
	Arguments    []Argument
	Options      []Option
	Run          func(ctx context.Context, inv *Invocation) error
	RequiresBoot bool
}

// Invocation holds parsed arguments, options, and output for one command run.
type Invocation struct {
	args    map[string]string
	options map[string]string
	bools   map[string]bool
	out     io.Writer
}

// Arg returns the positional argument value, or "" when absent.
func (inv *Invocation) Arg(name string) string {
	if inv == nil {
		return ""
	}
	return inv.args[name]
}

// Option returns the string option value, or its default when not provided.
func (inv *Invocation) Option(name string) string {
	if inv == nil {
		return ""
	}
	return inv.options[name]
}

// Bool returns a boolean option value, or its default when not provided.
func (inv *Invocation) Bool(name string) bool {
	if inv == nil {
		return false
	}
	return inv.bools[name]
}

// Out returns the writer commands should write human or JSON output to.
func (inv *Invocation) Out() io.Writer {
	if inv == nil || inv.out == nil {
		return io.Discard
	}
	return inv.out
}

// Validate checks command metadata and required fields.
func (c Command) Validate() error {
	if !commandNamePattern.MatchString(c.Name) {
		return fmt.Errorf("%w: invalid name %q", ErrInvalidCommand, c.Name)
	}
	if c.Run == nil {
		return fmt.Errorf("%w: %s has no Run function", ErrInvalidCommand, c.Name)
	}

	argNames := make(map[string]bool, len(c.Arguments))
	optionalSeen := false
	for _, arg := range c.Arguments {
		if !argumentNamePattern.MatchString(arg.Name) {
			return fmt.Errorf("%w: %s has invalid argument name %q", ErrInvalidCommand, c.Name, arg.Name)
		}
		if argNames[arg.Name] {
			return fmt.Errorf("%w: %s has duplicate argument %q", ErrInvalidCommand, c.Name, arg.Name)
		}
		argNames[arg.Name] = true
		if arg.Required && optionalSeen {
			return fmt.Errorf("%w: %s required argument %q follows an optional argument", ErrInvalidCommand, c.Name, arg.Name)
		}
		if !arg.Required {
			optionalSeen = true
		}
	}

	optNames := make(map[string]bool, len(c.Options))
	for _, opt := range c.Options {
		if !optionNamePattern.MatchString(opt.Name) {
			return fmt.Errorf("%w: %s has invalid option name %q", ErrInvalidCommand, c.Name, opt.Name)
		}
		if opt.Name == "help" {
			return fmt.Errorf("%w: %s option name %q is reserved", ErrInvalidCommand, c.Name, opt.Name)
		}
		if optNames[opt.Name] {
			return fmt.Errorf("%w: %s has duplicate option %q", ErrInvalidCommand, c.Name, opt.Name)
		}
		optNames[opt.Name] = true
		switch opt.Kind {
		case OptionString:
		case OptionBool:
			if opt.Default != "" {
				if _, err := strconv.ParseBool(opt.Default); err != nil {
					return fmt.Errorf("%w: %s option --%s has invalid bool default %q", ErrInvalidCommand, c.Name, opt.Name, opt.Default)
				}
			}
		default:
			return fmt.Errorf("%w: %s option --%s has unsupported kind %d", ErrInvalidCommand, c.Name, opt.Name, opt.Kind)
		}
	}
	return nil
}

// Usage returns a deterministic help text for the command.
func (c Command) Usage() string {
	var b strings.Builder
	b.WriteString("Usage: ")
	b.WriteString(c.Name)
	if len(c.Options) > 0 {
		b.WriteString(" [options]")
	}
	for _, arg := range c.Arguments {
		if arg.Required {
			fmt.Fprintf(&b, " <%s>", arg.Name)
		} else {
			fmt.Fprintf(&b, " [%s]", arg.Name)
		}
	}
	b.WriteString("\n")
	if c.Description != "" {
		b.WriteString("\n")
		b.WriteString(c.Description)
		b.WriteString("\n")
	}
	if len(c.Arguments) > 0 {
		b.WriteString("\nArguments:\n")
		for _, arg := range c.Arguments {
			desc := arg.Description
			if !arg.Required {
				if desc != "" {
					desc += " "
				}
				desc += "(optional)"
			}
			fmt.Fprintf(&b, "  %-14s %s\n", arg.Name, strings.TrimSpace(desc))
		}
	}
	b.WriteString("\nOptions:\n")
	for _, opt := range c.Options {
		label := "--" + opt.Name
		if opt.Kind == OptionString {
			label += " <value>"
		}
		desc := opt.Description
		if opt.Kind == OptionString && opt.Default != "" {
			if desc != "" {
				desc += " "
			}
			desc += "(default: " + opt.Default + ")"
		}
		if opt.Kind == OptionBool && opt.Default == "true" {
			if desc != "" {
				desc += " "
			}
			desc += "(default: true)"
		}
		fmt.Fprintf(&b, "  %-18s %s\n", label, strings.TrimSpace(desc))
	}
	fmt.Fprintf(&b, "  %-18s %s\n", "-h, --help", "Show this help")
	return b.String()
}

// Run validates cmd, parses args into an Invocation, and invokes cmd.Run.
// --help and -h print Command.Usage to out and return nil.
func Run(ctx context.Context, cmd Command, args []string, out io.Writer) error {
	if err := cmd.Validate(); err != nil {
		return err
	}
	if out == nil {
		out = io.Discard
	}

	inv := &Invocation{
		args:    make(map[string]string, len(cmd.Arguments)),
		options: make(map[string]string, len(cmd.Options)),
		bools:   make(map[string]bool, len(cmd.Options)),
		out:     out,
	}
	optDefs := make(map[string]Option, len(cmd.Options))
	for _, opt := range cmd.Options {
		optDefs[opt.Name] = opt
		switch opt.Kind {
		case OptionString:
			inv.options[opt.Name] = opt.Default
		case OptionBool:
			def := false
			if opt.Default != "" {
				def, _ = strconv.ParseBool(opt.Default)
			}
			inv.bools[opt.Name] = def
		}
	}

	var positional []string
	help := false
	optionsEnded := false
	for i := 0; i < len(args); i++ {
		token := args[i]
		if !optionsEnded {
			if token == "--" {
				optionsEnded = true
				continue
			}
			if token == "--help" || token == "-h" {
				help = true
				continue
			}
			if strings.HasPrefix(token, "--") {
				raw := strings.TrimPrefix(token, "--")
				name, value, hasValue := strings.Cut(raw, "=")
				if name == "" {
					return fmt.Errorf("console: %s: invalid option %q", cmd.Name, token)
				}
				opt, ok := optDefs[name]
				if !ok {
					return fmt.Errorf("console: %s: unknown option --%s", cmd.Name, name)
				}
				switch opt.Kind {
				case OptionBool:
					if hasValue {
						parsed, err := strconv.ParseBool(value)
						if err != nil {
							return fmt.Errorf("console: %s: option --%s requires a boolean value", cmd.Name, name)
						}
						inv.bools[name] = parsed
					} else {
						inv.bools[name] = true
					}
				case OptionString:
					if !hasValue {
						if i+1 >= len(args) {
							return fmt.Errorf("console: %s: option --%s requires a value", cmd.Name, name)
						}
						next := i + 1
						value = args[next] //nolint:gosec // next is bounds-checked above.
						i = next
					}
					inv.options[name] = value
				}
				continue
			}
			if strings.HasPrefix(token, "-") && token != "-" {
				return fmt.Errorf("console: %s: unknown option %q", cmd.Name, token)
			}
		}
		positional = append(positional, token)
	}

	if help {
		_, err := io.WriteString(out, cmd.Usage())
		return err
	}
	if len(positional) > len(cmd.Arguments) {
		return fmt.Errorf("console: %s: too many arguments", cmd.Name)
	}
	for i, arg := range cmd.Arguments {
		if i < len(positional) {
			inv.args[arg.Name] = positional[i]
			continue
		}
		if arg.Required {
			return fmt.Errorf("console: %s: missing required argument <%s>", cmd.Name, arg.Name)
		}
		inv.args[arg.Name] = ""
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return cmd.Run(ctx, inv)
}
