package elevenlabstest

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Paragraph is one of a fake chapter's blocks.
type Paragraph struct {
	ID    string
	Parts []Part
}

// Part is a node; a Type other than "tts_node" holds nothing else.
type Part struct {
	Type  string `json:"type"`
	Text  string `json:"text,omitempty"`
	Voice string `json:"voice_id,omitempty"`
}

// FakeChapter is a chapter in the fake's Studio.
type FakeChapter struct {
	ID, Name   string
	Video      bool
	Paragraphs []Paragraph
}

// FakeProject is a project in the fake's Studio.
type FakeProject struct {
	ID, Name, Voice string
	Chapters        []*FakeChapter
	// Fields is what it was created with.
	Fields map[string]string
}

// Say is a paragraph of one voice.
func Say(id, text, voice string) Paragraph {
	return Paragraph{ID: id, Parts: []Part{{Type: "tts_node", Text: text, Voice: voice}}}
}

// Studio runs fn on the fake's projects while no request does.
func (f *Fake) Studio(fn func(projects *[]*FakeProject)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(&f.projects)
}

// StudioWrites counts the Studio requests that could change something.
func (f *Fake) StudioWrites() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.writes
}

func (f *Fake) id(prefix string) string {
	f.lastID++
	return fmt.Sprintf("%s%04d", prefix, f.lastID)
}

func answer(w http.ResponseWriter, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

func describe(c *FakeChapter) map[string]any {
	blocks := []any{}
	for _, p := range c.Paragraphs {
		blocks = append(blocks, map[string]any{"block_id": p.ID, "nodes": p.Parts})
	}
	return map[string]any{"chapter_id": c.ID, "name": c.Name, "can_be_downloaded": false, "state": "default",
		"has_video": c.Video, "content": map[string]any{"blocks": blocks}}
}

func (f *Fake) studio(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.NoStudio {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"detail":{"status":"forbidden","message":"No access"}}`)
		return
	}
	if r.Method != http.MethodGet {
		f.writes++
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/v1/studio/projects"), "/"), "/")
	if parts[0] == "" {
		f.studioProjects(w, r)
		return
	}
	var project *FakeProject
	for _, p := range f.projects {
		if p.ID == parts[0] {
			project = p
		}
	}
	if project == nil || len(parts) < 2 || len(parts) > 3 || parts[1] != "chapters" {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"detail":{"status":"not_found","message":"Project not found"}}`)
		return
	}
	if len(parts) == 2 {
		f.studioChapters(w, r, project)
		return
	}
	for _, c := range project.Chapters {
		if c.ID == parts[2] {
			f.studioChapter(w, r, c)
			return
		}
	}
	http.NotFound(w, r)
}

func (f *Fake) studioProjects(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		list := []any{}
		for _, p := range f.projects {
			list = append(list, map[string]any{"project_id": p.ID, "name": p.Name, "default_paragraph_voice_id": p.Voice, "default_model_id": "eleven_multilingual_v2", "state": "default"})
		}
		answer(w, map[string]any{"projects": list})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := r.ParseMultipartForm(1 << 20); err != nil || r.FormValue("name") == "" { //nolint:gosec // bounded above, and only a fake
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	p := &FakeProject{ID: f.id("project"), Name: r.FormValue("name"), Fields: map[string]string{}}
	for k, v := range r.MultipartForm.Value {
		p.Fields[k] = v[0]
	}
	f.projects = append(f.projects, p)
	answer(w, map[string]any{"project": map[string]any{"project_id": p.ID, "name": p.Name}})
}

func (f *Fake) studioChapters(w http.ResponseWriter, r *http.Request, p *FakeProject) {
	if r.Method == http.MethodGet {
		list := []any{}
		for _, c := range p.Chapters {
			d := describe(c)
			delete(d, "content")
			list = append(list, d)
		}
		answer(w, map[string]any{"chapters": list})
		return
	}
	var body struct {
		Name string `json:"name"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil || body.Name == "" {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	c := &FakeChapter{ID: f.id("chapter"), Name: body.Name}
	p.Chapters = append(p.Chapters, c)
	answer(w, map[string]any{"chapter": describe(c)})
}

func (f *Fake) studioChapter(w http.ResponseWriter, r *http.Request, c *FakeChapter) {
	if r.Method == http.MethodGet {
		answer(w, describe(c))
		return
	}
	var body struct {
		Content struct {
			Blocks []struct {
				ID    string `json:"block_id"`
				Nodes []Part `json:"nodes"`
			} `json:"blocks"`
		} `json:"content"`
	}
	if json.NewDecoder(r.Body).Decode(&body) != nil {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	next := []Paragraph{}
	for _, b := range body.Content.Blocks {
		for i, n := range b.Nodes {
			if n.Type != "tts_node" || n.Voice == "" {
				w.WriteHeader(http.StatusUnprocessableEntity)
				return
			}
			if f.Rewrite != nil {
				b.Nodes[i].Text = f.Rewrite(n.Text)
			}
		}
		if b.ID == "" {
			b.ID = f.id("block")
		}
		next = append(next, Paragraph{ID: b.ID, Parts: b.Nodes})
	}
	c.Paragraphs = next
	answer(w, map[string]any{"chapter": describe(c)})
}
