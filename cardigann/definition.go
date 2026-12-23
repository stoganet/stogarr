// Package cardigann loads and runs Cardigann indexer definitions, the YAML
// format Jackett uses to describe how to log in to a tracker, search it and read its results.
package cardigann

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"go.yaml.in/yaml/v3"
)

// Definition is one indexer definition: everything needed to use one tracker.
// Its fields follow Jackett's definition schema.
type Definition struct {
	ID              string    `yaml:"id"`
	Replaces        []string  `yaml:"replaces"`
	Name            string    `yaml:"name"`
	Description     string    `yaml:"description"`
	Language        string    `yaml:"language"`
	Type            string    `yaml:"type"`
	Encoding        string    `yaml:"encoding"`
	FollowRedirect  bool      `yaml:"followredirect"`
	TestLinkTorrent *bool     `yaml:"testlinktorrent"`
	RequestDelay    float64   `yaml:"requestDelay"`
	Links           []string  `yaml:"links"`
	LegacyLinks     []string  `yaml:"legacylinks"`
	Certificates    []string  `yaml:"certificates"`
	Caps            Caps      `yaml:"caps"`
	Settings        []Setting `yaml:"settings"`
	Login           *Login    `yaml:"login"`
	Search          Search    `yaml:"search"`
	Download        *Download `yaml:"download"`
}

// Caps lists the tracker's categories and the Torznab search modes it supports.
type Caps struct {
	Categories        map[string]string   `yaml:"categories"`
	CategoryMappings  []CategoryMapping   `yaml:"categorymappings"`
	Modes             map[string][]string `yaml:"modes"`
	AllowRawSearch    bool                `yaml:"allowrawsearch"`
	AllowTVSearchIMDb bool                `yaml:"allowtvsearchimdb"`
}

// CategoryMapping maps one tracker category to a Newznab category.
type CategoryMapping struct {
	ID      Scalar `yaml:"id"`
	Cat     string `yaml:"cat"`
	Desc    string `yaml:"desc"`
	Default bool   `yaml:"default"`
}

// Setting is one option the user fills in for the tracker, such as a username.
// Templates read it as .Config.<Name>.
type Setting struct {
	Name     string            `yaml:"name"`
	Label    string            `yaml:"label"`
	Type     string            `yaml:"type"`
	Default  Scalar            `yaml:"default"`
	Options  map[string]string `yaml:"options"`
	Defaults []string          `yaml:"defaults"`
}

// Login describes how to log in to the tracker.
type Login struct {
	Method            string              `yaml:"method"`
	Cookies           []string            `yaml:"cookies"`
	Path              string              `yaml:"path"`
	SubmitPath        string              `yaml:"submitpath"`
	Form              string              `yaml:"form"`
	Captcha           *Captcha            `yaml:"captcha"`
	Inputs            map[string]Scalar   `yaml:"inputs"`
	Selectors         bool                `yaml:"selectors"`
	SelectorInputs    map[string]Selector `yaml:"selectorinputs"`
	GetSelectorInputs map[string]Selector `yaml:"getselectorinputs"`
	Error             []ErrorCheck        `yaml:"error"`
	Test              *PageTest           `yaml:"test"`
	Headers           map[string][]string `yaml:"headers"`
}

// Captcha describes a captcha on the login form.
type Captcha struct {
	Type     string `yaml:"type"`
	Selector string `yaml:"selector"`
	Input    string `yaml:"input"`
}

// ErrorCheck marks a reply as failed when Selector matches; Message, if set, extracts the error text.
type ErrorCheck struct {
	Path     string    `yaml:"path"`
	Selector string    `yaml:"selector"`
	Message  *Selector `yaml:"message"`
}

// PageTest confirms a login worked: Selector must match on the page at Path.
type PageTest struct {
	Path     string `yaml:"path"`
	Selector string `yaml:"selector"`
}

// Search describes the search requests and how to read their results.
type Search struct {
	Path                 string              `yaml:"path"`
	Paths                []SearchPath        `yaml:"paths"`
	AllowEmptyInputs     bool                `yaml:"allowEmptyInputs"`
	Inputs               map[string]Scalar   `yaml:"inputs"`
	Headers              map[string][]string `yaml:"headers"`
	KeywordsFilters      []Filter            `yaml:"keywordsfilters"`
	Error                []ErrorCheck        `yaml:"error"`
	PreprocessingFilters []Filter            `yaml:"preprocessingfilters"`
	Rows                 Rows                `yaml:"rows"`
	Fields               Fields              `yaml:"fields"`
}

// SearchPath is one search request.
type SearchPath struct {
	Path           string            `yaml:"path"`
	Method         string            `yaml:"method"`
	FollowRedirect bool              `yaml:"followredirect"`
	Categories     []Scalar          `yaml:"categories"`
	Inputs         map[string]Scalar `yaml:"inputs"`
	InheritInputs  *bool             `yaml:"inheritinputs"`
	QuerySeparator string            `yaml:"queryseparator"`
	Response       *Response         `yaml:"response"`
}

// Response says how to read a search reply; without it the reply is HTML.
type Response struct {
	Type             string  `yaml:"type"`
	NoResultsMessage *string `yaml:"noResultsMessage"`
}

// Rows describes how to find the result rows in a search reply.
type Rows struct {
	After                           int       `yaml:"after"`
	DateHeaders                     *Selector `yaml:"dateheaders"`
	Selector                        string    `yaml:"selector"`
	Attribute                       string    `yaml:"attribute"`
	Optional                        bool      `yaml:"optional"`
	Multiple                        bool      `yaml:"multiple"`
	MissingAttributeEqualsNoResults bool      `yaml:"missingAttributeEqualsNoResults"`
	Case                            Cases     `yaml:"case"`
	Remove                          string    `yaml:"remove"`
	Text                            Scalar    `yaml:"text"`
	Filters                         []Filter  `yaml:"filters"`
	Count                           *Selector `yaml:"count"`
}

// Selector extracts one value: from Selector (and Attribute), from the first matching
// Case, or the fixed or templated Text, then runs Filters on it.
type Selector struct {
	Selector  string   `yaml:"selector"`
	Attribute string   `yaml:"attribute"`
	Optional  bool     `yaml:"optional"`
	Default   Scalar   `yaml:"default"`
	Case      Cases    `yaml:"case"`
	Remove    string   `yaml:"remove"`
	Text      Scalar   `yaml:"text"`
	Filters   []Filter `yaml:"filters"`
}

// Field is one named value read from each result row.
type Field struct {
	Name string
	Selector
}

// Fields keeps the definition's order, because a field's template may use fields read before it.
type Fields []Field

// Case is one selector: value pair; the first case whose selector matches gives the value.
type Case struct {
	Selector string
	Value    string
}

// Cases keeps the definition's order, because the first match wins.
type Cases []Case

// Filter transforms a value; Args are its arguments in order.
type Filter struct {
	Name string `yaml:"name"`
	Args Args   `yaml:"args"`
}

// Args holds a filter's arguments, written in definitions as one value or a list.
type Args []string

// Download describes special handling for downloading a release.
type Download struct {
	Method    string              `yaml:"method"`
	Before    *Before             `yaml:"before"`
	Selectors []FieldSelector     `yaml:"selectors"`
	InfoHash  *InfoHash           `yaml:"infohash"`
	Headers   map[string][]string `yaml:"headers"`
}

// Before is a request sent before downloading.
type Before struct {
	Path           string            `yaml:"path"`
	PathSelector   *FieldSelector    `yaml:"pathselector"`
	Method         string            `yaml:"method"`
	Inputs         map[string]Scalar `yaml:"inputs"`
	QuerySeparator string            `yaml:"queryseparator"`
}

// InfoHash builds a magnet link from a hash and title found on the download page.
type InfoHash struct {
	Hash              *FieldSelector `yaml:"hash"`
	Title             *FieldSelector `yaml:"title"`
	UseBeforeResponse bool           `yaml:"usebeforeresponse"`
}

// FieldSelector extracts one value from a download page.
type FieldSelector struct {
	Selector          string   `yaml:"selector"`
	Attribute         string   `yaml:"attribute"`
	UseBeforeResponse bool     `yaml:"usebeforeresponse"`
	Filters           []Filter `yaml:"filters"`
}

// Scalar is a definition value that may be written as a string, number or boolean;
// it holds the value as written.
type Scalar string

// Parse reads a definition. Unknown fields and missing required ones are errors,
// so a definition that parses is one the engine fully understands at the format level.
func Parse(data []byte) (*Definition, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var d Definition
	if err := dec.Decode(&d); err != nil {
		return nil, fmt.Errorf("parse definition yaml: %w", err)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); err == nil {
		return nil, fmt.Errorf("line %d: definition must be one document", extra.Line)
	} else if !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("parse definition yaml: %w", err)
	}
	if err := d.validate(); err != nil {
		return nil, fmt.Errorf("definition %q: %w", d.ID, err)
	}
	return &d, nil
}

func (d *Definition) validate() error {
	var errs []error
	if d.ID == "" {
		errs = append(errs, errors.New("id is required"))
	}
	if d.Name == "" {
		errs = append(errs, errors.New("name is required"))
	}
	if len(d.Links) == 0 {
		errs = append(errs, errors.New("links is required"))
	}
	if _, ok := d.Caps.Modes["search"]; !ok {
		errs = append(errs, errors.New("caps.modes.search is required"))
	}
	if len(d.Search.Fields) == 0 {
		errs = append(errs, errors.New("search.fields is required"))
	}
	errs = append(errs, d.checkTemplates())
	return errors.Join(errs...)
}

// UnmarshalYAML accepts any scalar and keeps it as written.
func (s *Scalar) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode {
		return fmt.Errorf("line %d: want a single value", n.Line)
	}
	*s = Scalar(n.Value)
	return nil
}

// UnmarshalYAML accepts one value or a list of values.
func (a *Args) UnmarshalYAML(n *yaml.Node) error {
	switch n.Kind {
	case yaml.ScalarNode:
		*a = Args{n.Value}
	case yaml.SequenceNode:
		out := make(Args, 0, len(n.Content))
		for _, c := range n.Content {
			if c.Kind != yaml.ScalarNode {
				return fmt.Errorf("line %d: filter arguments must be single values", c.Line)
			}
			out = append(out, c.Value)
		}
		*a = out
	default:
		return fmt.Errorf("line %d: filter arguments must be a value or a list", n.Line)
	}
	return nil
}

// UnmarshalYAML reads the fields in definition order and rejects duplicate names.
func (f *Fields) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: fields must be a mapping", n.Line)
	}
	seen := map[string]bool{}
	budget := maxResolvedSize
	out := make(Fields, 0, len(n.Content)/2)
	for i := 0; i < len(n.Content); i += 2 {
		key := n.Content[i]
		if key.Kind == yaml.AliasNode {
			key = key.Alias
		}
		if key.Kind != yaml.ScalarNode {
			return fmt.Errorf("line %d: field name must be a single value", n.Content[i].Line)
		}
		name := key.Value
		if seen[name] {
			return fmt.Errorf("line %d: field %q appears twice", n.Content[i].Line, name)
		}
		seen[name] = true
		var s Selector
		if err := decodeStrict(n.Content[i+1], &s, &budget); err != nil {
			return fmt.Errorf("field %q: %w", name, err)
		}
		out = append(out, Field{Name: name, Selector: s})
	}
	*f = out
	return nil
}

// decodeStrict decodes n into v, rejecting unknown fields, which Node.Decode alone does not.
// It re-encodes n, so it resolves aliases first, because their anchors may sit outside n.
// budget is shared by the caller's calls, so many small expansions can't add up.
func decodeStrict(n *yaml.Node, v any, budget *int) error {
	resolved, err := resolveAliases(n, budget)
	if err != nil {
		return fmt.Errorf("line %d: %w", n.Line, err)
	}
	data, err := yaml.Marshal(resolved)
	if err != nil {
		return fmt.Errorf("re-encode line %d: %w", n.Line, err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("line %d: %w", n.Line, err)
	}
	return nil
}

// maxResolvedSize caps the size of a definition's fields once aliases are expanded.
// Each node counts as 1 plus the length of its value.
const maxResolvedSize = 1_000_000

// resolveAliases returns a copy of n with every alias replaced by a copy of the node it points to.
func resolveAliases(n *yaml.Node, budget *int) (*yaml.Node, error) {
	if n.Kind == yaml.AliasNode {
		return resolveAliases(n.Alias, budget)
	}
	if *budget -= 1 + len(n.Value); *budget < 0 {
		return nil, errors.New("value too large after resolving aliases")
	}
	c := *n
	c.Anchor = ""
	c.Content = make([]*yaml.Node, len(n.Content))
	for i, child := range n.Content {
		var err error
		if c.Content[i], err = resolveAliases(child, budget); err != nil {
			return nil, err
		}
	}
	return &c, nil
}

// UnmarshalYAML reads the cases in definition order.
func (c *Cases) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("line %d: case must be a mapping", n.Line)
	}
	out := make(Cases, 0, len(n.Content)/2)
	for i := 0; i < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Kind != yaml.ScalarNode {
			return fmt.Errorf("line %d: case key must be a single value", k.Line)
		}
		if v.Kind != yaml.ScalarNode {
			return fmt.Errorf("line %d: case value must be a single value", v.Line)
		}
		out = append(out, Case{Selector: k.Value, Value: v.Value})
	}
	*c = out
	return nil
}
