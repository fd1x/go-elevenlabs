package elevenlabs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"mime/multipart"
	"net/http"
	"net/url"
	"time"
	"unicode/utf8"
)

// ErrLabel means ElevenLabs accepted a label but did not store the change.
var ErrLabel = errors.New("ElevenLabs did not keep the change to the voice's labels")

// ErrDescription means the labels were changed, but a description too long to
// be sent back was not kept.
var ErrDescription = errors.New("ElevenLabs changed the label but did not keep the voice's description, which is longer than it accepts")

// maxDescription is the longest description an edit accepts, shorter than some
// ElevenLabs gives its own designs.
const maxDescription = 500

// ErrChangeTimeout means no answer came in time, so the voice may have changed.
var ErrChangeTimeout = errors.New("ElevenLabs did not answer in time, so the voice may have been changed: look at it there before trying again")

// SetVoiceLabel gives a voice the account made a label, or takes it away if the
// value is empty. Its name, description and other labels are sent back as they
// are, since an edit may replace them, and the result is read again. A
// description longer than an edit accepts is left out, which may lose it.
// ElevenLabs documents four label keys; others are sent too, and ErrLabel says
// if they are not kept.
func (c *Client) SetVoiceLabel(ctx context.Context, key Key, id, label, value string) error {
	if !ValidVoiceID(id) || label == "" {
		return errors.New("invalid voice ID or label")
	}
	done, err := c.edit(ctx, id)
	if err != nil {
		return err
	}
	defer done()
	ctx, cancel := context.WithTimeout(ctx, min(c.timeout, 30*time.Second))
	defer cancel()
	v, err := c.voice(ctx, key, id)
	if err != nil || v.Labels[label] == value {
		return err
	}
	labels := maps.Clone(v.Labels)
	if labels == nil {
		labels = map[string]string{}
	}
	if labels[label] = value; value == "" {
		delete(labels, label)
	}
	encoded, err := json.Marshal(labels)
	if err != nil {
		return fmt.Errorf("encode the labels: %w", err)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	err = errors.Join(form.WriteField("name", v.Name), form.WriteField("labels", string(encoded)))
	if keep := v.Description; keep != "" && utf8.RuneCountInString(keep) <= maxDescription {
		err = errors.Join(err, form.WriteField("description", v.Description))
	}
	if err = errors.Join(err, form.Close()); err != nil {
		return fmt.Errorf("encode the request: %w", err)
	}
	if _, err = c.call(ctx, key, http.MethodPost, voicePath(id)+"/edit", form.FormDataContentType(), body.Bytes(), maxListBytes); err != nil {
		return changeTimeout(err)
	}
	after, err := c.voice(ctx, key, id)
	switch {
	case err != nil:
		return err
	case after.Labels[label] != value:
		return ErrLabel
	case after.Description != v.Description:
		return ErrDescription
	}
	return nil
}

// edit waits until no other change to the voice is under way, and keeps others
// waiting until done is called.
func (c *Client) edit(ctx context.Context, id string) (done func(), err error) {
	for {
		c.mu.Lock()
		over, busy := c.editing[id]
		if !busy {
			if c.editing == nil {
				c.editing = map[string]chan struct{}{}
			}
			mine := make(chan struct{})
			c.editing[id] = mine
			c.mu.Unlock()
			return func() {
				c.mu.Lock()
				defer c.mu.Unlock()
				delete(c.editing, id)
				close(mine)
			}, nil
		}
		c.mu.Unlock()
		select {
		case <-over:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// DeleteVoice takes a voice off the account, which frees its slot. A voice
// the account made is gone for good.
func (c *Client) DeleteVoice(ctx context.Context, key Key, id string) error {
	if !ValidVoiceID(id) {
		return errors.New("invalid voice ID")
	}
	ctx, cancel := context.WithTimeout(ctx, min(c.timeout, 30*time.Second))
	defer cancel()
	_, err := c.call(ctx, key, http.MethodDelete, voicePath(id), "", nil, maxListBytes)
	return changeTimeout(err)
}

func (c *Client) voice(ctx context.Context, key Key, id string) (Voice, error) {
	var v Voice
	if err := c.list(ctx, key, voicePath(id), &v); err != nil {
		return Voice{}, changeTimeout(err)
	}
	// An edit must never send one voice's name to another.
	if v.ID != id || v.Name == "" {
		return Voice{}, errShape
	}
	return v, nil
}

func voicePath(id string) string { return "/v1/voices/" + url.PathEscape(id) }

func changeTimeout(err error) error {
	if errors.Is(err, ErrTimeout) {
		return ErrChangeTimeout
	}
	return err
}
