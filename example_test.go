package elevenlabs_test

import (
	"context"
	"fmt"
	"net/http/httptest"
	"time"

	"github.com/fd1x/go-elevenlabs"
	"github.com/fd1x/go-elevenlabs/elevenlabstest"
)

func ExampleClient_Generate() {
	// The fake stands in for elevenlabs.BaseURL, so that this example spends nothing.
	server := httptest.NewServer(&elevenlabstest.Fake{})
	defer server.Close()

	apiKey, err := elevenlabs.ParseKey("sk_0123456789abcdefghijklmn")
	if err != nil {
		fmt.Println(err)
		return
	}
	client := elevenlabs.New(server.URL, time.Minute)
	speech, err := client.Generate(context.Background(), apiKey, elevenlabs.Request{
		VoiceID: "voiceA", ModelID: "eleven_multilingual_v2", Text: "Good morning!", OutputFormat: "mp3_44100_192",
	})
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(len(speech.Audio) > 0)
	// Output: true
}

func ExampleKey() {
	apiKey := elevenlabs.NewKey("sk_0123456789abcdefghijklmn")
	fmt.Println(apiKey)
	fmt.Println(apiKey.Sanitized())
	// Output:
	// [redacted]
	// sk_0...klmn
}
