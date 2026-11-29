package elevenlabs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	// ErrStudio means ElevenLabs refused the Studio API. Its answer does not
	// say whether the key or the account lacks access.
	ErrStudio = errors.New("ElevenLabs refused access to Studio projects: its Studio API is opened on request, through elevenlabs.io/contact-sales, and the key must be allowed to use it")
	// ErrStudioTimeout means no answer came in time, so a change may have been made.
	ErrStudioTimeout = errors.New("ElevenLabs did not answer in time, so a change there may have gone through: look at it before trying again")
)

// TTSNode is the type of a node that speaks.
const TTSNode = "tts_node"

// StudioProject is one project in ElevenLabs Studio.
type StudioProject struct {
	ID   string `json:"project_id"`
	Name string `json:"name"`
	// What new paragraphs are spoken with.
	VoiceID string `json:"default_paragraph_voice_id"`
	ModelID string `json:"default_model_id"`
}

// Chapter is one chapter; Blocks is only filled by Chapter, CreateChapter
// and UpdateChapter.
type Chapter struct {
	ID     string  `json:"chapter_id"`
	Name   string  `json:"name"`
	Video  bool    `json:"has_video"`
	Visual bool    `json:"has_visual_content"`
	Blocks []Block `json:"-"`
}

// Block is one paragraph. ElevenLabs does not tell whether it is a heading.
type Block struct {
	ID    string `json:"block_id,omitempty"`
	Nodes []Node `json:"nodes"`
}

// Node is one piece of a block. Its voice may be missing: the reference marks
// it deprecated in answers, and still requires it in requests.
type Node struct {
	Type    string `json:"type"`
	Text    string `json:"text"`
	VoiceID string `json:"voice_id"`
}

type chapterWithContent struct {
	Chapter
	Content struct {
		Blocks []Block `json:"blocks"`
	} `json:"content"`
}

func (c chapterWithContent) chapter() (Chapter, error) {
	out := c.Chapter
	out.Blocks = c.Content.Blocks
	if !ValidStudioID(out.ID) {
		return Chapter{}, errShape
	}
	for _, b := range out.Blocks {
		if b.ID == "" {
			return Chapter{}, errShape
		}
	}
	return out, nil
}

var errShape = &StatusError{Status: http.StatusOK, Message: "JSON of an unexpected shape"}

// ValidStudioID reports whether id can name a project or chapter; it becomes
// part of a URL.
func ValidStudioID(id string) bool { return voiceID.MatchString(id) }

// StudioProjects lists the account's projects.
func (c *Client) StudioProjects(ctx context.Context, key Key) ([]StudioProject, error) {
	var answer struct {
		Projects []StudioProject `json:"projects"`
	}
	if err := c.studio(ctx, key, http.MethodGet, "", nil, &answer); err != nil {
		return nil, err
	}
	out := []StudioProject{}
	for _, p := range answer.Projects {
		if ValidStudioID(p.ID) {
			out = append(out, p)
		}
	}
	return out, nil
}

// CreateStudioProject makes a blank project. Nothing in it is converted.
func (c *Client) CreateStudioProject(ctx context.Context, key Key, name, voice, model string) (StudioProject, error) {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for _, f := range [][2]string{{"name", name}, {"default_title_voice_id", voice}, {"default_paragraph_voice_id", voice},
		{"default_model_id", model}, {"auto_convert", "false"}} {
		if f[1] == "" {
			continue
		}
		if err := form.WriteField(f[0], f[1]); err != nil {
			return StudioProject{}, fmt.Errorf("encode the request: %w", err)
		}
	}
	if err := form.Close(); err != nil {
		return StudioProject{}, fmt.Errorf("encode the request: %w", err)
	}
	var answer struct {
		Project StudioProject `json:"project"`
	}
	if err := c.studioBody(ctx, key, http.MethodPost, "", form.FormDataContentType(), body.Bytes(), &answer); err != nil {
		return StudioProject{}, err
	}
	if !ValidStudioID(answer.Project.ID) {
		return StudioProject{}, errShape
	}
	return answer.Project, nil
}

// Chapters lists a project's chapters, without their blocks.
func (c *Client) Chapters(ctx context.Context, key Key, project string) ([]Chapter, error) {
	var answer struct {
		Chapters []Chapter `json:"chapters"`
	}
	if err := c.studio(ctx, key, http.MethodGet, studioPath(project, "chapters"), nil, &answer); err != nil {
		return nil, err
	}
	for _, ch := range answer.Chapters {
		if !ValidStudioID(ch.ID) {
			return nil, errShape
		}
	}
	return answer.Chapters, nil
}

// Chapter returns a chapter with its blocks.
func (c *Client) Chapter(ctx context.Context, key Key, project, chapter string) (Chapter, error) {
	var answer chapterWithContent
	if err := c.studio(ctx, key, http.MethodGet, studioPath(project, "chapters", chapter), nil, &answer); err != nil {
		return Chapter{}, err
	}
	return answer.chapter()
}

// CreateChapter adds an empty chapter.
func (c *Client) CreateChapter(ctx context.Context, key Key, project, name string) (Chapter, error) {
	var answer struct {
		Chapter chapterWithContent `json:"chapter"`
	}
	if err := c.studio(ctx, key, http.MethodPost, studioPath(project, "chapters"), map[string]string{"name": name}, &answer); err != nil {
		return Chapter{}, err
	}
	return answer.Chapter.chapter()
}

// UpdateChapter replaces a chapter's blocks and returns what it holds then.
func (c *Client) UpdateChapter(ctx context.Context, key Key, project, chapter string, blocks []Block) (Chapter, error) {
	body := map[string]any{"content": map[string]any{"blocks": blocks}}
	var answer struct {
		Chapter chapterWithContent `json:"chapter"`
	}
	if err := c.studio(ctx, key, http.MethodPost, studioPath(project, "chapters", chapter), body, &answer); err != nil {
		return Chapter{}, err
	}
	return answer.Chapter.chapter()
}

func studioPath(parts ...string) string {
	out := ""
	for _, p := range parts {
		out += "/" + url.PathEscape(p)
	}
	return out
}

func (c *Client) studio(ctx context.Context, key Key, method, path string, body, dst any) error {
	if body == nil {
		return c.studioBody(ctx, key, method, path, "", nil, dst)
	}
	b, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode the request: %w", err)
	}
	return c.studioBody(ctx, key, method, path, jsonType, b, dst)
}

func (c *Client) studioBody(ctx context.Context, key Key, method, path, contentType string, body []byte, dst any) error {
	ctx, cancel := context.WithTimeout(ctx, min(c.timeout, 30*time.Second))
	defer cancel()
	b, err := c.call(ctx, key, method, "/v1/studio/projects"+path, contentType, body, maxListBytes)
	var refused *StatusError
	switch {
	case errors.Is(err, ErrKey):
		return because(ErrStudio, strings.TrimPrefix(strings.TrimPrefix(err.Error(), ErrKey.Error()), ": "))
	case errors.As(err, &refused) && refused.Status == http.StatusForbidden:
		return because(ErrStudio, refused.Message)
	case errors.Is(err, ErrTimeout) && method != http.MethodGet:
		return ErrStudioTimeout
	case err != nil:
		return err
	}
	if json.Unmarshal(b, dst) != nil {
		return errShape
	}
	return nil
}
