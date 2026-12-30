package cardigann

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"text/template"
	"text/template/parse"
	"time"

	"github.com/dlclark/regexp2/v2"
)

// definitionTemplate is one template from a definition, checked against the names it may read where it is used.
type definitionTemplate struct {
	text string
	t    *template.Template
}

// scope is the set of names a template can read where it is used in a definition.
type scope struct {
	config   map[string]bool // setting names and sitelink, true for a list
	query    bool            // .Query.*
	keywords bool            // .Keywords and .Categories
	results  map[string]bool // fields read earlier, nil outside fields
	download bool            // .DownloadUri.*
}

// regexTimeout limits each re_replace match, so a slow regex can't hang a search.
const regexTimeout = time.Second

// errRegexTimeout is returned when a re_replace match takes longer than regexTimeout.
var errRegexTimeout = fmt.Errorf("regex took longer than %v", regexTimeout)

// kind is what a value in a template holds.
type kind int

const (
	anyKind  kind = iota // text, a list, or true or false
	textKind             // text
	listKind             // a list of text
)

func (k kind) String() string {
	switch k {
	case textKind:
		return "text"
	case listKind:
		return "a list"
	}
	return "any value"
}

// queryNames are Jackett's .Query.* values.
var queryNames = []string{
	"Type", "Q", "Series", "Ep", "Season", "Movie", "Year",
	"Limit", "Offset", "Extended", "Categories", "APIKey",
	"TVDBID", "TVRageID", "IMDBID", "IMDBIDShort", "TMDBID",
	"TVMazeID", "TraktID", "DoubanID", "Album", "Artist",
	"Label", "Track", "Genre", "Episode", "Author", "Title",
	"Publisher", "Keywords",
	"IsBookSearch", "IsDoubanQuery", "IsGenreQuery", "IsIdSearch",
	"IsImdbQuery", "IsMovieSearch", "IsMusicSearch", "IsRssSearch",
	"IsSearch", "IsTVRageQuery", "IsTVSearch", "IsTmdbQuery",
	"IsTraktQuery", "IsTvdbQuery", "IsTvmazeQuery",
}

// downloadURINames are Jackett's .DownloadUri.* values. .DownloadUri.Query.<key> is read separately.
var downloadURINames = []string{
	"AbsoluteUri", "AbsolutePath", "Scheme", "Host", "Port", "PathAndQuery",
}

// parseTemplate parses text and checks that it uses only Jackett's constructs and names s allows.
// With escape, every value the template prints is URL-encoded, as Jackett does in search paths.
func parseTemplate(text string, s scope, escape bool) (*definitionTemplate, error) {
	regexes := map[string]*regexp2.Regexp{}
	funcs := template.FuncMap{
		"join": strings.Join,
		"re_replace": func(in, pattern, repl string) (string, error) {
			out, err := regexes[pattern].Replace(in, repl, -1, -1)
			if err != nil {
				// Not wrapped, so no library error text, which could quote the input, reaches the caller.
				return "", errRegexTimeout
			}
			return out, nil
		},
		"escape": func(v any) string { return url.QueryEscape(fmt.Sprint(v)) },
	}
	t, err := template.New("").Funcs(funcs).Option("missingkey=error").Parse(rewriteTemplate(text))
	if err != nil {
		return nil, fmt.Errorf("template %q: %w", text, err)
	}
	if len(t.Templates()) > 1 {
		return nil, fmt.Errorf("template %q: define and block are not allowed", text)
	}
	c := checker{scope: s, regexes: regexes}
	if err := c.list(t.Root, false); err != nil {
		return nil, fmt.Errorf("template %q: %w", text, err)
	}
	if escape {
		escapeActions(t.Root)
	}
	return &definitionTemplate{text: text, t: t}, nil
}

var (
	// An action may hold one level of nested actions.
	templateAction  = regexp.MustCompile(`(?s){{(?:{{.*?}}|.)*?}}`)
	nestedTemplate  = regexp.MustCompile(`(?s)"([^"{]*){{\s*(.*?)\s*}}"`)
	oddConfigName   = regexp.MustCompile(`\.Config\.(\d[\w-]*|[\w-]*-[\w-]*)`)
	backslashString = regexp.MustCompile("\"([^\"`]*\\\\[^\"`]*)\"")
)

// rewriteTemplate makes Jackett syntax Go can't parse readable: "x{{ join .Categories "," }}"
// becomes (print "x" (join .Categories ",")), .Config.cat-id becomes
// (index .Config "cat-id"), and "[\s]+" a raw string.
// Like Jackett, it uses regexes, not a parser.
func rewriteTemplate(text string) string {
	return templateAction.ReplaceAllStringFunc(text, func(a string) string {
		a = nestedTemplate.ReplaceAllString(a, `(print "$1" ($2))`)
		a = oddConfigName.ReplaceAllString(a, `(index .Config "$1")`)
		return backslashString.ReplaceAllString(a, "`$1`")
	})
}

// execute fills in the template with v, as built by baseValues and the caller.
func (t *definitionTemplate) execute(v map[string]any) (string, error) {
	var b strings.Builder
	err := t.t.Execute(&b, v)
	if errors.Is(err, errRegexTimeout) {
		return "", fmt.Errorf("fill template %q: %w", t.text, errRegexTimeout)
	}
	if err != nil {
		// Not wrapped, because text/template prints values in some errors, and a value may be a password.
		return "", fmt.Errorf("fill template %q: failed", t.text)
	}
	return b.String(), nil
}

// baseValues returns the values every template reads: settings, sitelink, .True, .False and .Today.Year.
// config holds the user's settings: bool for checkboxes, []string for multi-selects, string otherwise.
func baseValues(settings []Setting, config map[string]any, sitelink string, today time.Time) map[string]any {
	c := map[string]any{"sitelink": sitelink}
	for _, s := range settings {
		c[s.Name] = templateValue(config[s.Name], s.Type == "multi-select")
	}
	return map[string]any{
		"Config": c,
		"True":   "True",
		"False":  "",
		"Today":  map[string]any{"Year": todayYear(today)},
	}
}

// queryValues returns every .Query.* value, empty unless q sets it.
func queryValues(q map[string]any) map[string]any {
	out := make(map[string]any, len(queryNames))
	for _, name := range queryNames {
		out[name] = ""
	}
	out["Categories"] = []string{}
	for name, v := range q {
		out[name] = templateValue(v, name == "Categories")
	}
	return out
}

// templateValue stores a value the way Jackett's templates see it: an unset, off
// or spaces-only value is empty text, and a checkbox that is on is "True".
// A list value is always a list, empty unless v is one, because the load check
// lets lists reach join and range.
func templateValue(v any, list bool) any {
	if list {
		if l, ok := v.([]string); ok {
			return l
		}
		return []string{}
	}
	switch v := v.(type) {
	case nil:
		return ""
	case bool:
		if v {
			return "True"
		}
		return ""
	case []string:
		return v
	case string:
		if strings.TrimSpace(v) == "" {
			return ""
		}
		return v
	default:
		return templateValue(fmt.Sprint(v), false)
	}
}

// todayYear is Jackett's .Today.Year, which is last year during January.
func todayYear(today time.Time) string {
	if today.Month() == time.January {
		return fmt.Sprint(today.Year() - 1)
	}
	return fmt.Sprint(today.Year())
}

// checker walks a parsed template and refuses anything Jackett's templates can't do.
type checker struct {
	scope   scope
	regexes map[string]*regexp2.Regexp
}

func (c *checker) list(l *parse.ListNode, inRange bool) error {
	if l == nil {
		return nil
	}
	for _, n := range l.Nodes {
		if err := c.node(n, inRange); err != nil {
			return err
		}
	}
	return nil
}

func (c *checker) node(n parse.Node, inRange bool) error {
	switch n := n.(type) {
	case *parse.TextNode:
		return nil
	case *parse.ActionNode:
		return c.pipe(n.Pipe, inRange, false, textKind)
	case *parse.IfNode:
		// Jackett's if only reads names that start with a dot.
		if v := findVariable(n.Pipe); v != nil {
			return fmt.Errorf("if %s: %s can only be printed", n.Pipe, v)
		}
		if err := c.pipe(n.Pipe, inRange, false, anyKind); err != nil {
			return err
		}
		if err := c.list(n.List, inRange); err != nil {
			return err
		}
		return c.list(n.ElseList, inRange)
	case *parse.RangeNode:
		if n.ElseList != nil {
			return fmt.Errorf("range with else is not allowed")
		}
		if err := c.pipe(n.Pipe, inRange, true, listKind); err != nil {
			return err
		}
		return c.list(n.List, true)
	default:
		return fmt.Errorf("%s is not allowed", n)
	}
}

// pipe checks what is inside one {{ }} or one pair of brackets, which must give a value of kind want.
func (c *checker) pipe(p *parse.PipeNode, inRange, decl bool, want kind) error {
	if len(p.Decl) > 0 && (!decl || p.IsAssign || len(p.Decl) > 2) {
		return fmt.Errorf("variable %s is not allowed", p.Decl[0])
	}
	if len(p.Cmds) != 1 {
		return fmt.Errorf("pipeline %s is not allowed", p)
	}
	return c.command(p.Cmds[0], inRange, want)
}

func (c *checker) command(cmd *parse.CommandNode, inRange bool, want kind) error {
	fn, ok := cmd.Args[0].(*parse.IdentifierNode)
	if !ok {
		if len(cmd.Args) > 1 {
			return fmt.Errorf("%s: one value per action", cmd)
		}
		return c.operand(cmd.Args[0], inRange, want)
	}
	args := cmd.Args[1:]
	switch fn.Ident {
	case "and", "or":
		if want == listKind {
			return fmt.Errorf("%s does not give a list", cmd)
		}
	case "eq", "ne":
		// They give true or false, which only a condition can use.
		if want != anyKind {
			return fmt.Errorf("%s does not give %s", cmd, want)
		}
	case "join", "print":
		if want == listKind {
			return fmt.Errorf("%s does not give a list", cmd)
		}
	case "re_replace":
		if want == listKind {
			return fmt.Errorf("%s does not give a list", cmd)
		}
	default:
		return fmt.Errorf("function %s is not allowed", fn.Ident)
	}
	// Jackett only prints range variables, and Go keeps the index as a number,
	// which eq and re_replace fail on when the template runs.
	for _, a := range args {
		if v := findVariable(a); v != nil {
			return fmt.Errorf("%s: %s can only be printed", cmd, v)
		}
	}
	switch fn.Ident {
	case "and", "or":
		if len(args) < 2 {
			return fmt.Errorf("%s needs two or more values", cmd)
		}
		// Jackett reads their values as text and takes a list as empty, so a list is refused.
		for _, a := range args {
			if id, ok := fieldName(a); ok {
				if list, _ := c.lookup(id); list {
					return fmt.Errorf("%s is a list", nameText(id))
				}
			}
		}
		// They give one of their values, so each must fit where the result goes.
		return c.operands(args, inRange, false, want)
	case "eq", "ne":
		if len(args) != 2 {
			return fmt.Errorf("%s needs two values", cmd)
		}
		return c.operands(args, inRange, true, textKind)
	case "join":
		if len(args) != 2 || !isString(args[1]) {
			return fmt.Errorf("%s: join needs a value and a quoted separator", cmd)
		}
		return c.operand(args[0], inRange, listKind)
	case "print":
		// From rewriteTemplate's nested actions.
		return c.operands(args, inRange, true, textKind)
	default: // re_replace
		if len(args) != 3 || !isString(args[1]) || !isString(args[2]) {
			return fmt.Errorf("%s: re_replace needs a value, a quoted regex and a quoted replacement", cmd)
		}
		if err := c.compile(args[1].(*parse.StringNode).Text); err != nil {
			return fmt.Errorf("%s: %w", cmd, err)
		}
		return c.operand(args[0], inRange, textKind)
	}
}

func (c *checker) operands(args []parse.Node, inRange, literals bool, want kind) error {
	for _, a := range args {
		if literals && isString(a) {
			continue
		}
		if err := c.operand(a, inRange, want); err != nil {
			return err
		}
	}
	return nil
}

func (c *checker) operand(n parse.Node, inRange bool, want kind) error {
	if id, ok := fieldName(n); ok {
		name := nameText(id)
		if inRange {
			return fmt.Errorf("%s inside range is not allowed", name)
		}
		list, ok := c.lookup(id)
		switch {
		case !ok:
			return fmt.Errorf("unknown name %s", name)
		case list && want == textKind:
			return fmt.Errorf("%s is a list", name)
		case !list && want == listKind:
			return fmt.Errorf("%s is not a list", name)
		}
		return nil
	}
	switch n := n.(type) {
	case *parse.VariableNode:
		// The parser already refuses undeclared variables, and $ alone would print every value.
		if n.Ident[0] == "$" || len(n.Ident) > 1 {
			return fmt.Errorf("%s is not allowed", n)
		}
		if want == listKind {
			return fmt.Errorf("%s is not a list", n)
		}
		return nil
	case *parse.DotNode:
		if !inRange {
			return fmt.Errorf("dot outside range is not allowed")
		}
		if want == listKind {
			return fmt.Errorf("dot is not a list")
		}
		return nil
	case *parse.PipeNode:
		return c.pipe(n, inRange, false, want)
	default:
		return fmt.Errorf("%s is not allowed", n)
	}
}

// fieldName gives the name n reads: .Config.x, or (index .Config "x") from rewriteTemplate.
func fieldName(n parse.Node) ([]string, bool) {
	switch n := n.(type) {
	case *parse.FieldNode:
		return n.Ident, true
	case *parse.PipeNode:
		if len(n.Decl) > 0 || len(n.Cmds) != 1 || len(n.Cmds[0].Args) != 3 {
			return nil, false
		}
		args := n.Cmds[0].Args
		fn, isFn := args[0].(*parse.IdentifierNode)
		config, isField := args[1].(*parse.FieldNode)
		key, isString := args[2].(*parse.StringNode)
		if isFn && isField && isString && fn.Ident == "index" && slices.Equal(config.Ident, []string{"Config"}) {
			return []string{"Config", key.Text}, true
		}
	}
	return nil, false
}

// nameText writes a name as the definition does, such as .Config.cat-id.
func nameText(id []string) string {
	return "." + strings.Join(id, ".")
}

// lookup reports whether the name id exists in the scope, and whether it holds a list.
func (c *checker) lookup(id []string) (list, ok bool) {
	s := c.scope
	switch {
	case len(id) == 1:
		switch id[0] {
		case "True", "False":
			return false, true
		case "Keywords":
			return false, s.keywords
		case "Categories":
			return true, s.keywords
		}
	case len(id) == 2 && id[0] == "Today":
		return false, id[1] == "Year"
	case len(id) == 2 && id[0] == "Config":
		list, ok := s.config[id[1]]
		return list, ok
	case len(id) == 2 && id[0] == "Query":
		return id[1] == "Categories", s.query && slices.Contains(queryNames, id[1])
	case len(id) == 2 && id[0] == "Result":
		return false, s.results[id[1]]
	case len(id) == 2 && id[0] == "DownloadUri":
		return false, s.download && slices.Contains(downloadURINames, id[1])
	case len(id) == 3 && id[0] == "DownloadUri":
		return false, s.download && id[1] == "Query"
	}
	return false, false
}

func (c *checker) compile(pattern string) error {
	re, err := compileRegex(pattern)
	if err != nil {
		return err
	}
	c.regexes[pattern] = re
	return nil
}

// compileRegex compiles a .NET regex from a definition, with a match time limit.
func compileRegex(pattern string) (*regexp2.Regexp, error) {
	re, err := regexp2.Compile(dotnetBlockNames.Replace(pattern), regexp2.None)
	if err != nil {
		return nil, fmt.Errorf("regex %q: %w", pattern, err)
	}
	re.MatchTimeout = regexTimeout
	return re, nil
}

// dotnetBlockNames rewrites the .NET Unicode block names definitions use into the script names regexp2 knows.
var dotnetBlockNames = strings.NewReplacer(
	`\p{IsCyrillic}`, `\p{Cyrillic}`,
	`\P{IsCyrillic}`, `\P{Cyrillic}`,
	`\p{IsCJKUnifiedIdeographs}`, `\p{Han}`,
	`\P{IsCJKUnifiedIdeographs}`, `\P{Han}`,
)

// findVariable returns the first variable in n, also inside brackets, or nil if there is none.
func findVariable(n parse.Node) *parse.VariableNode {
	switch n := n.(type) {
	case *parse.VariableNode:
		return n
	case *parse.PipeNode:
		for _, cmd := range n.Cmds {
			for _, a := range cmd.Args {
				if v := findVariable(a); v != nil {
					return v
				}
			}
		}
	}
	return nil
}

func isString(n parse.Node) bool {
	_, ok := n.(*parse.StringNode)
	return ok
}

// escapeActions makes every action in l pipe its value through escape, as html/template does.
func escapeActions(l *parse.ListNode) {
	if l == nil {
		return
	}
	for _, n := range l.Nodes {
		switch n := n.(type) {
		case *parse.ActionNode:
			n.Pipe.Cmds = append(n.Pipe.Cmds, &parse.CommandNode{
				NodeType: parse.NodeCommand,
				Pos:      n.Pos,
				Args:     []parse.Node{parse.NewIdentifier("escape").SetPos(n.Pos)},
			})
		case *parse.IfNode:
			escapeActions(n.List)
			escapeActions(n.ElseList)
		case *parse.RangeNode:
			escapeActions(n.List)
		}
	}
}
