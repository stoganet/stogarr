package cardigann

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// templateChecks collects the errors of every template in a definition, each named by its definition field.
type templateChecks struct {
	errs []error
	enc  siteEncoding // the encoding the site's pages use, for filters that need it
}

// checkTemplates checks every definition field Jackett fills in as a template. Each template may
// only use the values Jackett has at that point, for example no .Keywords at login.
func (d *Definition) checkTemplates() error {
	c := templateChecks{enc: parseEncoding(d.Encoding)}
	base := scope{config: map[string]bool{"sitelink": false}}
	for _, s := range d.Settings {
		base.config[s.Name] = s.Type == "multi-select"
	}
	queries := base
	queries.query = true
	search := queries
	search.keywords = true
	download := base
	download.download = true

	if l := d.Login; l != nil {
		c.text("login.path", l.Path, base, false)
		c.inputs("login.inputs", l.Inputs, base)
		c.headers("login.headers", l.Headers, base)
		for _, k := range slices.Sorted(maps.Keys(l.SelectorInputs)) {
			s := l.SelectorInputs[k]
			c.selector("login.selectorinputs."+k, &s, base)
		}
		for _, k := range slices.Sorted(maps.Keys(l.GetSelectorInputs)) {
			s := l.GetSelectorInputs[k]
			c.selector("login.getselectorinputs."+k, &s, base)
		}
		c.errorChecks("login.error", l.Error, base)
	}

	s := d.Search
	c.text("search.path", s.Path, search, true)
	json := false
	for i, p := range s.Paths {
		path := fmt.Sprintf("search.paths[%d]", i)
		c.text(path+".path", p.Path, search, true)
		c.inputs(path+".inputs", p.Inputs, search)
		json = json || p.Response != nil && p.Response.Type == "json"
	}
	c.inputs("search.inputs", s.Inputs, search)
	// Jackett also sends the search headers at login and download, with fewer names.
	headers := search
	if d.Login != nil && d.Login.Headers == nil || d.Download == nil || d.Download.Headers == nil {
		headers = base
	}
	c.headers("search.headers", s.Headers, headers)
	c.filters("search.keywordsfilters", s.KeywordsFilters, queries)
	c.filters("search.preprocessingfilters", s.PreprocessingFilters, search)
	c.errorChecks("search.error", s.Error, base)
	// Jackett reads JSON rows without the search values.
	rows := search
	if json {
		rows = base
	}
	c.text("search.rows.selector", s.Rows.Selector, rows, false)
	c.selector("search.rows.count", s.Rows.Count, search)
	c.selector("search.rows.dateheaders", s.Rows.DateHeaders, base)
	fields := search
	fields.results = map[string]bool{}
	for _, f := range s.Fields {
		// A field may read its own name, which is empty until the field is set.
		fields.results[strings.Split(f.Name, "|")[0]] = true
		c.selector("search.fields."+f.Name, &f.Selector, fields)
	}

	if dl := d.Download; dl != nil {
		c.headers("download.headers", dl.Headers, base)
		if b := dl.Before; b != nil {
			c.text("download.before.path", b.Path, download, false)
			c.inputs("download.before.inputs", b.Inputs, download)
			c.fieldSelector("download.before.pathselector", b.PathSelector, download)
		}
		for i, fs := range dl.Selectors {
			c.fieldSelector(fmt.Sprintf("download.selectors[%d]", i), &fs, download)
		}
		if ih := dl.InfoHash; ih != nil {
			c.fieldSelector("download.infohash.hash", ih.Hash, download)
			c.fieldSelector("download.infohash.title", ih.Title, download)
		}
	}
	return errors.Join(c.errs...)
}

func (c *templateChecks) text(path, text string, s scope, escape bool) {
	if _, err := parseTemplate(text, s, escape); err != nil {
		c.errs = append(c.errs, fmt.Errorf("%s: %w", path, err))
	}
}

// inputs checks request inputs. Jackett URL-encodes the values of a "$raw" input.
func (c *templateChecks) inputs(path string, inputs map[string]Scalar, s scope) {
	for _, k := range slices.Sorted(maps.Keys(inputs)) {
		c.text(path+"."+k, string(inputs[k]), s, k == "$raw")
	}
}

// headers checks request headers. Jackett sends only the first value of each.
func (c *templateChecks) headers(path string, headers map[string][]string, s scope) {
	for _, k := range slices.Sorted(maps.Keys(headers)) {
		if v := headers[k]; len(v) > 0 {
			c.text(path+"."+k, v[0], s, false)
		}
	}
}

func (c *templateChecks) errorChecks(path string, checks []ErrorCheck, s scope) {
	for i, e := range checks {
		c.selector(fmt.Sprintf("%s[%d].message", path, i), e.Message, s)
	}
}

func (c *templateChecks) selector(path string, sel *Selector, s scope) {
	if sel == nil {
		return
	}
	c.text(path+".selector", sel.Selector, s, false)
	c.text(path+".text", string(sel.Text), s, false)
	c.text(path+".default", string(sel.Default), s, false)
	for _, cs := range sel.Case {
		c.text(path+".case."+cs.Selector, cs.Value, s, false)
	}
	c.filters(path+".filters", sel.Filters, s)
}

func (c *templateChecks) fieldSelector(path string, sel *FieldSelector, s scope) {
	if sel == nil {
		return
	}
	c.text(path+".selector", sel.Selector, s, false)
	c.filters(path+".filters", sel.Filters, s)
}

// filters checks a definition's filters, including the arguments Jackett fills in as templates.
func (c *templateChecks) filters(path string, filters []Filter, s scope) {
	if _, err := compileFilters(path, filters, s, c.enc); err != nil {
		c.errs = append(c.errs, err)
	}
}
