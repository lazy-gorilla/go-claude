package conversation

import (
	"encoding/json"
	"testing"
)

func TestEncodeUserBlocksImage(t *testing.T) {
	blocks := []ContentBlock{
		&TextBlock{Text: "what is this?"},
		&ImageBlock{Source: ImageSource{Type: "base64", MediaType: "image/png", Data: "aGk="}},
	}

	raw, err := EncodeUserBlocks(blocks)
	if err != nil {
		t.Fatalf("EncodeUserBlocks: %v", err)
	}

	var items []map[string]any
	if err := json.Unmarshal(raw, &items); err != nil {
		t.Fatalf("unmarshal wire array: %v", err)
	}

	if len(items) != 2 {
		t.Fatalf("want 2 items, got %d", len(items))
	}

	if items[0]["type"] != "text" || items[1]["type"] != "image" {
		t.Fatalf("wrong discriminators: %v", items)
	}

	src, ok := items[1]["source"].(map[string]any)
	if !ok {
		t.Fatalf("image source missing: %v", items[1])
	}

	if src["type"] != "base64" || src["media_type"] != "image/png" || src["data"] != "aGk=" {
		t.Fatalf("image source fields wrong: %v", src)
	}
}

func TestParseUserImageBlockRoundTrip(t *testing.T) {
	raw := []byte(`{
		"type":"user",
		"session_id":"s1",
		"uuid":"u1",
		"message":{"content":[
			{"type":"text","text":"look"},
			{"type":"image","source":{"type":"base64","media_type":"image/jpeg","data":"QUJD"}}
		]}
	}`)

	msg, err := ParseMessage(raw)
	if err != nil {
		t.Fatalf("ParseMessage: %v", err)
	}

	um, ok := msg.(*UserMessage)
	if !ok {
		t.Fatalf("want *UserMessage, got %T", msg)
	}

	if len(um.Content) != 2 {
		t.Fatalf("want 2 blocks, got %d", len(um.Content))
	}

	img, ok := um.Content[1].(*ImageBlock)
	if !ok {
		t.Fatalf("want *ImageBlock, got %T", um.Content[1])
	}

	if img.Source.MediaType != "image/jpeg" || img.Source.Data != "QUJD" {
		t.Fatalf("image source wrong: %+v", img.Source)
	}
}
