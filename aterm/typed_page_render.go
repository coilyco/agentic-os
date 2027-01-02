package main

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"
)

// One renderer a kind, in th- kit classes only (aterm-client/src/brand/controls.css).
// The client inlines that sheet into the frame, so nothing here styles anything.

//go:embed typed_page.js
var typedPageScript string

func (p typedPage) render(title string) string {
	var b strings.Builder
	b.WriteString("<!doctype html><html lang=\"en\"><head><meta charset=\"utf-8\">")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">")
	b.WriteString("<meta name=\"treehouse-page\" content=\"" + esc(p.Kind) + "\">")
	b.WriteString("<title>" + esc(title) + "</title></head><body class=\"th-page\"><main class=\"th-stack\">")
	b.WriteString("<p class=\"th-muted\">COILYCO</p>")
	b.WriteString("<h1 class=\"th-heading th-heading--lg\">" + esc(title) + "</h1>")
	p.Spec.writeSections(&b, 0)
	// The wrapper takes no class, since a kit display rule would beat `hidden`.
	b.WriteString("<div id=\"th-loading\" role=\"status\"><p class=\"th-muted\">Loading your saved answers.</p></div>")
	b.WriteString("<form id=\"th-typed\" class=\"th-stack\" autocomplete=\"off\" novalidate>")
	switch p.Kind {
	case pageKindChecklist:
		p.Spec.renderChecklist(&b)
	case pageKindForm:
		p.Spec.renderForm(&b)
	case pageKindDecisions:
		p.Spec.renderDecisions(&b)
	}
	b.WriteString("<div class=\"th-button-row\"><button type=\"button\" id=\"th-submit\" class=\"th-button th-button--primary\" disabled>Submit</button></div>")
	b.WriteString("<p id=\"th-status\" class=\"th-muted\" role=\"status\" aria-live=\"polite\"></p></form>")
	b.WriteString("</main><script>" + typedPageScript + "</script></body></html>\n")
	return b.String()
}

// writeSections draws the context that sits above group or field number before.
func (s typedSpec) writeSections(b *strings.Builder, before int) {
	questionForm{Sections: s.Sections}.writeSections(b, before)
}

func (s typedSpec) renderChecklist(b *strings.Builder) {
	number := 0
	for index, group := range s.Groups {
		s.writeSections(b, index+1)
		b.WriteString("<section class=\"th-card\">")
		heading := strings.TrimSpace(group.Heading)
		if heading != "" {
			b.WriteString("<h2 class=\"th-card__title\">" + esc(heading) + "</h2>")
		}
		b.WriteString("<div class=\"th-card__body\">")
		for _, item := range group.Items {
			number++
			b.WriteString("<div class=\"th-field\" data-key=\"" + esc(checklistKeyPrefix+item.ID) + "\" data-type=\"item\">")
			b.WriteString("<label class=\"th-option\"><input class=\"th-check\" type=\"checkbox\">")
			b.WriteString("<span class=\"th-option__body\"><span class=\"th-option__label\">" + esc(item.Text))
			if item.Inferred {
				b.WriteString(" <span class=\"th-badge\">Inferred</span>")
			}
			b.WriteString("</span></span></label>")
			writeNote(b, number)
			b.WriteString("</div>")
		}
		b.WriteString("</div></section>")
	}
}

// writeNote is the note a tick or a decision takes, folded until asked for. What the
// script hides has no class, since a kit display rule would beat `hidden`.
func writeNote(b *strings.Builder, number int) {
	note := fmt.Sprintf("th-note-%d", number)
	b.WriteString("<div data-add-note><button type=\"button\" class=\"th-button th-button--quiet\" aria-controls=\"" + note + "\">Add a note</button></div>")
	b.WriteString("<div hidden data-note-wrap><div class=\"th-field\"><label class=\"th-label\" for=\"" + note + "\">Note</label>")
	b.WriteString(fmt.Sprintf("<input class=\"th-input\" type=\"text\" id=\"%s\" data-value maxlength=\"%d\"></div></div>", note, maxPageLine))
}

func (s typedSpec) renderDecisions(b *strings.Builder) {
	if at, ok := s.deadline(); ok {
		// The client shows a Z time in the reader's own zone.
		b.WriteString("<p class=\"th-muted\">Defaults apply at " + at.UTC().Format("2006-01-02 15:04Z") + ".</p>")
	}
	for index, item := range s.Items {
		s.writeSections(b, index+1)
		item.render(b, index+1)
	}
}

func (i decisionItem) render(b *strings.Builder, number int) {
	b.WriteString("<section class=\"th-card\" data-key=\"" + esc(decisionKeyPrefix+i.ID) + "\" data-type=\"decision\">")
	b.WriteString("<h2 class=\"th-card__title\">" + esc(i.Title) + "</h2><div class=\"th-card__body\">")
	if strings.TrimSpace(i.Detail) != "" {
		b.WriteString("<div>" + renderMarkdown(i.Detail) + "</div>")
	}
	b.WriteString("<fieldset class=\"th-options\" aria-label=\"" + esc(i.Title) + "\">")
	// The recommended option is shown first, as on a question page.
	for _, recommended := range []bool{true, false} {
		for _, option := range i.options() {
			if (option.ID == i.Recommended) != recommended {
				continue
			}
			b.WriteString(fmt.Sprintf("<label class=\"th-option\"><input class=\"th-check\" type=\"radio\" name=\"th-decision-%d\" value=\"%s\">", number, esc(option.ID)))
			b.WriteString("<span class=\"th-option__body\"><span class=\"th-option__label\">" + esc(option.Label))
			if recommended {
				b.WriteString(" <span class=\"th-badge th-badge--recommended\">Recommended</span>")
			}
			if option.ID == i.Default {
				b.WriteString(" <span class=\"th-badge\">Default</span>")
			}
			b.WriteString("</span>")
			if option.Description != "" {
				b.WriteString("<span class=\"th-option__desc\">" + esc(option.Description) + "</span>")
			}
			b.WriteString("</span></label>")
		}
	}
	b.WriteString("</fieldset>")
	if i.AllowCustom {
		custom := fmt.Sprintf("th-custom-%d", number)
		b.WriteString("<div class=\"th-field\"><label class=\"th-label\" for=\"" + custom + "\">Something else</label>")
		b.WriteString(fmt.Sprintf("<input class=\"th-input\" type=\"text\" id=\"%s\" data-custom maxlength=\"%d\"></div>", custom, maxPageLine))
	}
	writeNote(b, number)
	b.WriteString("<div hidden data-defaulted><p class=\"th-muted\">Set by default at the deadline.</p></div></div></section>")
}

// renderForm keeps fields in one card, split where a section sits between them.
func (s typedSpec) renderForm(b *strings.Builder) {
	open := false
	for index, field := range s.Fields {
		before := slices.ContainsFunc(s.Sections, func(each formSection) bool { return each.Before == index+1 })
		if before && open {
			b.WriteString("</div></section>")
			open = false
		}
		s.writeSections(b, index+1)
		if !open {
			b.WriteString("<section class=\"th-card\"><div class=\"th-card__body\">")
			open = true
		}
		field.render(b, index+1)
	}
	b.WriteString("</div></section>")
}

func (f formField) render(b *strings.Builder, number int) {
	id := fmt.Sprintf("th-field-%d", number)
	required := ""
	if f.Required {
		required = " data-required"
	}
	label := esc(f.Label)
	if f.Required {
		label += " <span class=\"th-badge\">Required</span>"
	}
	hint := ""
	if strings.TrimSpace(f.Hint) != "" {
		hint = "<span class=\"th-hint\">" + esc(f.Hint) + "</span>"
	}
	b.WriteString("<div class=\"th-field\" data-key=\"" + esc(formKeyPrefix+f.ID) + "\" data-type=\"" + esc(f.Type) + "\"" + required + ">")
	if f.Type == fieldBool {
		b.WriteString("<label class=\"th-option\"><input class=\"th-check\" type=\"checkbox\">")
		b.WriteString("<span class=\"th-option__body\"><span class=\"th-option__label\">" + label + "</span></span></label>" + hint + "</div>")
		return
	}
	b.WriteString("<label class=\"th-label\" for=\"" + id + "\">" + label + "</label>")
	switch f.Type {
	case fieldChoice:
		b.WriteString("<select class=\"th-select\" id=\"" + id + "\" data-value><option value=\"\">Choose one</option>")
		for _, option := range f.Options {
			b.WriteString("<option value=\"" + esc(option) + "\">" + esc(option) + "</option>")
		}
		b.WriteString("</select>")
	case fieldLongText:
		b.WriteString(fmt.Sprintf("<textarea class=\"th-textarea\" id=\"%s\" data-value rows=\"4\" maxlength=\"%d\"></textarea>", id, maxPageText))
	case fieldNumber:
		b.WriteString("<input class=\"th-input\" type=\"number\" step=\"any\" inputmode=\"decimal\" id=\"" + id + "\" data-value>")
	case fieldDate:
		b.WriteString("<input class=\"th-input\" type=\"date\" id=\"" + id + "\" data-value>")
	default:
		b.WriteString(fmt.Sprintf("<input class=\"th-input\" type=\"text\" id=\"%s\" data-value maxlength=\"%d\">", id, maxPageLine))
	}
	b.WriteString(hint + "</div>")
}
