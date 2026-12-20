package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A question page is ask_choice's schema as a hosted page (COI-5275), in th- brand
// classes only. Walkthrough: tooling-aterm-client references/page-ask.md.

const (
	maxPageQuestions = 32
	maxPageSections  = 32
	maxPageText      = 20000
	maxPageLine      = 1000

	// questionKeyPrefix names a question's answer key: q1 for the first question.
	questionKeyPrefix = "q"
	// questionSubmittedKey is written after every answer, so one notice reads as one submit.
	questionSubmittedKey = "submitted"
)

// questionPageMarker is how the daemon recognises a page it rendered.
const questionPageMarker = `<meta name="treehouse-page" content="question">`

type formSection struct {
	Heading  string `json:"heading,omitempty"`
	Markdown string `json:"markdown"`
	// Before is the question number the section sits above, 0 for the top of the page.
	Before int `json:"before,omitempty"`
}

// formQuestion is askQuestionInput as the page keeps it. Options stay in the seat's
// order, so a stored pick is the seat's own index. The page lists recommended first.
type formQuestion struct {
	Question   string         `json:"question"`
	Header     string         `json:"header,omitempty"`
	Multi      bool           `json:"multi,omitempty"`
	AllowOther bool           `json:"allow_other,omitempty"`
	Options    []choiceOption `json:"options,omitempty"`
}

type questionForm struct {
	Sections  []formSection  `json:"sections,omitempty"`
	Questions []formQuestion `json:"questions"`
}

func questionKey(number int) string { return questionKeyPrefix + strconv.Itoa(number) }

func lineTooLong(label, value string) error {
	if utf8.RuneCountInString(value) > maxPageLine {
		return fmt.Errorf("%s is at most %d characters", label, maxPageLine)
	}
	return nil
}

// validate holds a form to what a page can show. ask_choice takes 2 to 4 options.
// A page also takes none, with allow_other, which is a free-text question.
func (f questionForm) validate() error {
	if len(f.Questions) == 0 {
		return errors.New("a question page needs at least one question")
	}
	if len(f.Questions) > maxPageQuestions {
		return fmt.Errorf("a question page takes at most %d questions", maxPageQuestions)
	}
	for index, q := range f.Questions {
		number := index + 1
		if strings.TrimSpace(q.Question) == "" {
			return fmt.Errorf("question %d has no question text", number)
		}
		for label, value := range map[string]string{"the question": q.Question, "the header": q.Header} {
			if err := lineTooLong(fmt.Sprintf("question %d: %s", number, label), value); err != nil {
				return err
			}
		}
		switch n := len(q.Options); {
		case n == 0 && !q.AllowOther:
			return fmt.Errorf("question %d needs %d to %d options, or allow_other for free text", number, minToolOptions, maxToolOptions)
		case n == 1 || n > maxToolOptions:
			return fmt.Errorf("question %d takes %d to %d options, or none with allow_other", number, minToolOptions, maxToolOptions)
		}
		if len(q.Options) == 0 && q.Multi {
			return fmt.Errorf("question %d is free text, so multiSelect means nothing", number)
		}
		for position, option := range q.Options {
			if strings.TrimSpace(option.Label) == "" {
				return fmt.Errorf("question %d: option %d has no label", number, position)
			}
			if strings.TrimSpace(option.Description) == "" {
				return fmt.Errorf("question %d: option %d has no description", number, position)
			}
			if err := lineTooLong(fmt.Sprintf("question %d: option %d", number, position), option.Label+option.Description); err != nil {
				return err
			}
		}
	}
	return validateSections(f.Sections, len(f.Questions), "question")
}

// validateSections holds context sections to a page of anchors things named noun.
func validateSections(sections []formSection, anchors int, noun string) error {
	if len(sections) > maxPageSections {
		return fmt.Errorf("a page takes at most %d sections", maxPageSections)
	}
	for index, section := range sections {
		switch {
		case strings.TrimSpace(section.Markdown) == "":
			return fmt.Errorf("section %d has no markdown", index+1)
		case utf8.RuneCountInString(section.Markdown) > maxPageText:
			return fmt.Errorf("section %d is over %d characters", index+1, maxPageText)
		case section.Before < 0 || section.Before > anchors:
			return fmt.Errorf("section %d sits before %s %d, and there are %d", index+1, noun, section.Before, anchors)
		}
		if err := lineTooLong(fmt.Sprintf("section %d heading", index+1), section.Heading); err != nil {
			return err
		}
	}
	return nil
}

// questionFormFrom reads the form a page_ask frame carries.
func questionFormFrom(raw json.RawMessage) (questionForm, error) {
	var form questionForm
	if err := json.Unmarshal(raw, &form); err != nil {
		return questionForm{}, fmt.Errorf("the question form does not parse: %w", err)
	}
	return form, form.validate()
}

func esc(text string) string { return html.EscapeString(text) }

// render is the whole document, the title above, sections where they ask to sit and a
// card per question. Every seat string is escaped, and the one script is this file's.
func (f questionForm) render(title string) string {
	var b strings.Builder
	b.WriteString("<!doctype html><html lang=\"en\"><head><meta charset=\"utf-8\">")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">")
	b.WriteString(questionPageMarker)
	b.WriteString("<title>" + esc(title) + "</title></head><body class=\"th-page\"><main class=\"th-stack\">")
	b.WriteString("<p class=\"th-muted\">COILYCO</p>")
	b.WriteString("<h1 class=\"th-heading th-heading--lg\">" + esc(title) + "</h1>")
	f.writeSections(&b, 0)
	b.WriteString("<form id=\"th-ask\" class=\"th-stack\" autocomplete=\"off\" novalidate>")
	for index, q := range f.Questions {
		f.writeSections(&b, index+1)
		q.render(&b, index+1)
	}
	b.WriteString("<div class=\"th-button-row\"><button type=\"submit\" id=\"th-submit\" class=\"th-button th-button--primary\" disabled>Submit</button></div>")
	b.WriteString("<p id=\"th-status\" class=\"th-muted\" role=\"status\" aria-live=\"polite\"></p></form>")
	b.WriteString("</main><script>" + questionPageScript + "</script></body></html>")
	return b.String()
}

func (f questionForm) writeSections(b *strings.Builder, before int) {
	for _, section := range f.Sections {
		if section.Before != before {
			continue
		}
		b.WriteString("<section class=\"th-card\">")
		if heading := strings.TrimSpace(section.Heading); heading != "" {
			b.WriteString("<h2 class=\"th-card__title\">" + esc(heading) + "</h2>")
		}
		b.WriteString("<div class=\"th-card__body\">" + renderMarkdown(section.Markdown) + "</div></section>")
	}
}

func (q formQuestion) render(b *strings.Builder, number int) {
	multi := "0"
	if q.Multi {
		multi = "1"
	}
	b.WriteString(fmt.Sprintf("<section class=\"th-card\" data-q=\"%d\" data-multi=\"%s\" data-question=\"%s\">", number, multi, esc(q.Question)))
	if header := strings.TrimSpace(q.Header); header != "" {
		b.WriteString("<p class=\"th-muted\">" + esc(header) + "</p>")
	}
	b.WriteString("<h2 class=\"th-card__title\">" + esc(q.Question) + "</h2><div class=\"th-card__body\">")
	name := questionKey(number)
	if len(q.Options) > 0 {
		kind := "radio"
		if q.Multi {
			kind = "checkbox"
		}
		b.WriteString("<fieldset class=\"th-options\" aria-label=\"" + esc(q.Question) + "\">")
		// The recommended option is shown first, its data-index still the seat's own.
		for _, recommended := range []bool{true, false} {
			for index, option := range q.Options {
				if option.Recommended != recommended {
					continue
				}
				b.WriteString(fmt.Sprintf("<label class=\"th-option\"><input class=\"th-check\" type=\"%s\" name=\"%s\" data-index=\"%d\" data-label=\"%s\">",
					kind, name, index, esc(option.Label)))
				b.WriteString("<span class=\"th-option__body\"><span class=\"th-option__label\">" + esc(option.Label))
				if option.Recommended {
					b.WriteString(" <span class=\"th-badge th-badge--recommended\">Recommended</span>")
				}
				b.WriteString("</span><span class=\"th-option__desc\">" + esc(option.Description) + "</span></span></label>")
			}
		}
		b.WriteString("</fieldset>")
	}
	switch {
	case len(q.Options) == 0:
		b.WriteString(fmt.Sprintf("<div class=\"th-field\"><label class=\"th-label\" for=\"%s-other\">Your answer</label>"+
			"<textarea class=\"th-textarea\" id=\"%s-other\" data-other rows=\"4\"></textarea></div>", name, name))
	case q.AllowOther:
		b.WriteString(fmt.Sprintf("<div class=\"th-field\"><label class=\"th-label\" for=\"%s-other\">Other</label>"+
			"<input class=\"th-input\" type=\"text\" id=\"%s-other\" data-other>", name, name))
		hint := "Type your own answer instead."
		if q.Multi {
			hint = "Type your own answer as well."
		}
		b.WriteString("<span class=\"th-hint\">" + hint + "</span></div>")
	}
	b.WriteString("</div></section>")
}

var (
	markdownBold   = regexp.MustCompile(`\*\*([^*\n]+)\*\*`)
	markdownCode   = regexp.MustCompile("`([^`\n]+)`")
	markdownLink   = regexp.MustCompile(`\[([^\]\n]+)\]\((https?://[^)\s]+)\)`)
	markdownHeader = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	markdownBullet = regexp.MustCompile(`^\s*[-*]\s+(.*)$`)
	markdownNumber = regexp.MustCompile(`^\s*\d+[.)]\s+(.*)$`)
)

// inlineMarkdown escapes first and marks up after, so no seat text becomes a tag. A
// link is text and its address: the frame is sandboxed, and an anchor would go nowhere.
func inlineMarkdown(line string) string {
	out := esc(line)
	out = markdownCode.ReplaceAllString(out, "<code>$1</code>")
	out = markdownBold.ReplaceAllString(out, "<strong>$1</strong>")
	return markdownLink.ReplaceAllString(out, "$1 (<code>$2</code>)")
}

// renderMarkdown takes the small subset a context section needs: paragraphs, headings,
// bullet and numbered lists, fenced code, bold, code and links. Raw HTML stays text.
func renderMarkdown(source string) string {
	var out strings.Builder
	var paragraph []string
	list, fence := "", false
	flushParagraph := func() {
		if len(paragraph) > 0 {
			out.WriteString("<p class=\"th-lede\">" + inlineMarkdown(strings.Join(paragraph, " ")) + "</p>")
			paragraph = nil
		}
	}
	closeList := func() {
		if list != "" {
			out.WriteString("</" + list + ">")
			list = ""
		}
	}
	openList := func(kind string) {
		if list != kind {
			closeList()
			out.WriteString("<" + kind + ">")
			list = kind
		}
	}
	for _, line := range strings.Split(strings.ReplaceAll(source, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			flushParagraph()
			closeList()
			if fence {
				out.WriteString("</code></pre>")
			} else {
				out.WriteString("<pre><code>")
			}
			fence = !fence
			continue
		}
		if fence {
			out.WriteString(esc(line) + "\n")
			continue
		}
		switch trimmed := strings.TrimSpace(line); {
		case trimmed == "":
			flushParagraph()
			closeList()
		case markdownHeader.MatchString(trimmed):
			flushParagraph()
			closeList()
			out.WriteString("<h3 class=\"th-heading th-heading--sm\">" + inlineMarkdown(markdownHeader.FindStringSubmatch(trimmed)[2]) + "</h3>")
		case markdownBullet.MatchString(line):
			flushParagraph()
			openList("ul")
			out.WriteString("<li>" + inlineMarkdown(markdownBullet.FindStringSubmatch(line)[1]) + "</li>")
		case markdownNumber.MatchString(line):
			flushParagraph()
			openList("ol")
			out.WriteString("<li>" + inlineMarkdown(markdownNumber.FindStringSubmatch(line)[1]) + "</li>")
		default:
			closeList()
			paragraph = append(paragraph, trimmed)
		}
	}
	flushParagraph()
	closeList()
	if fence {
		out.WriteString("</code></pre>")
	}
	return out.String()
}

// questionPageScript writes a store key per question, then `submitted`, pacing for the
// store's 10 writes a second. treehouse.store is the client's bridge.
const questionPageScript = `(() => {
  const cards = [...document.querySelectorAll("[data-q]")];
  const submit = document.getElementById("th-submit");
  const status = document.getElementById("th-status");
  const sleep = (ms) => new Promise((done) => setTimeout(done, ms));
  let busy = false;
  const value = (card) => {
    const picked = [...card.querySelectorAll("input[data-index]:checked")];
    const other = card.querySelector("[data-other]");
    const text = other ? other.value.trim() : "";
    if (!picked.length && !text) return null;
    return {
      question: card.dataset.question,
      picks: picked.map((input) => Number(input.dataset.index)),
      labels: picked.map((input) => input.dataset.label),
      text,
    };
  };
  const refresh = () => {
    const left = cards.filter((card) => !value(card)).length;
    submit.disabled = busy || left > 0;
    if (!busy) status.textContent = left ? left + (left === 1 ? " question" : " questions") + " left to answer." : "Ready to submit.";
  };
  const write = async (key, payload) => {
    for (;;) {
      try { return await treehouse.store.set(key, payload); }
      catch (error) {
        if (error.code !== "rate_limited") throw error;
        await sleep((error.retryAfter || 1) * 1000);
      }
    }
  };
  for (const card of cards) {
    const single = card.dataset.multi !== "1";
    const other = card.querySelector("[data-other]");
    card.addEventListener("input", (event) => {
      if (single && other && event.target === other && other.value) card.querySelectorAll("input[data-index]").forEach((input) => { input.checked = false; });
      refresh();
    });
    card.addEventListener("change", (event) => {
      if (single && other && event.target !== other) other.value = "";
      refresh();
    });
  }
  // Not on the form's submit: a frame without allow-forms never fires it (COI-5573).
  submit.addEventListener("click", async (event) => {
    event.preventDefault();
    if (busy || submit.disabled) return;
    busy = true;
    submit.disabled = true;
    submit.setAttribute("aria-busy", "true");
    status.textContent = "Sending.";
    try {
      for (const card of cards) {
        await write("` + questionKeyPrefix + `" + card.dataset.q, value(card));
        await sleep(120);
      }
      await write("` + questionSubmittedKey + `", { answered: cards.length });
      busy = false;
      refresh();
      status.textContent = "Sent. The seat that asked has been told. Change an answer and submit again to update it.";
    } catch (error) {
      busy = false;
      refresh();
      status.textContent = error.code === "locked" ? "Unlock this device, then press Submit again." : "Not sent: " + (error.message || error.code);
    } finally {
      submit.removeAttribute("aria-busy");
    }
  });
  treehouse.store.list().then((held) => {
    for (const card of cards) {
      const answer = held["` + questionKeyPrefix + `" + card.dataset.q];
      if (!answer) continue;
      for (const input of card.querySelectorAll("input[data-index]")) input.checked = (answer.picks || []).includes(Number(input.dataset.index));
      const other = card.querySelector("[data-other]");
      if (other) other.value = answer.text || "";
    }
    refresh();
    if (held["` + questionSubmittedKey + `"]) status.textContent = "Already sent. Change an answer and submit again to update it.";
  }, refresh);
  refresh();
})();`

// askPageBody is what a seat writes for ask_page, and what `treehouse page ask` reads
// from its file: ask_choice's questions, any number up to the cap, plus context sections.
type askPageBody struct {
	Questions []askQuestionInput `json:"questions" jsonschema:"1 to 32 questions, each shaped like an ask_choice question. 2 to 4 options each, or none with allow_other for a free-text question. A preview on an option is not shown on a page"`
	Sections  []formSection      `json:"sections,omitempty" jsonschema:"markdown context for the person, each with an optional heading, and before: the question number it sits above, or 0 or absent for the top of the page"`
}

// form is the body as the page keeps it, options in the seat's own order.
func (b askPageBody) form() questionForm {
	form := questionForm{Sections: b.Sections, Questions: make([]formQuestion, len(b.Questions))}
	for index, in := range b.Questions {
		form.Questions[index] = formQuestion{Question: in.Question, Header: in.Header, Multi: in.Multi,
			AllowOther: in.AllowOther == nil || *in.AllowOther}
		for _, option := range in.Options {
			form.Questions[index].Options = append(form.Questions[index].Options, choiceOption(option))
		}
	}
	return form
}

// askedLine is what ask_page and `page ask` report: the page, its address and the keys
// the answers will land under.
func askedLine(reply frame, questions int) string {
	line := fmt.Sprintf("asked %s, %d questions, shown to %d clients", reply.PageID, questions, reply.Delivered)
	if reply.URL != "" {
		line += "\n" + reply.URL
	}
	return line + fmt.Sprintf("\nAnswers land in the page store as %s to %s, then %s. You get one read_messages line when they submit, and read_page_store reads them.",
		questionKey(1), questionKey(questions), questionSubmittedKey)
}
