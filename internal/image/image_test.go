package image

import (
	"bytes"
	"os"
	"testing"
)

// A Messenger photo as the Facebook bot delivers it: WebP content (named .jpg by the bot).
func TestWebPThumbnail(t *testing.T) {
	data, err := os.ReadFile("testdata/photo.webp")
	if err != nil {
		t.Fatal(err)
	}
	if !IsImageByContent(bytes.NewReader(data)) {
		t.Fatal("WebP not recognised as an image")
	}
	w, h, err := GetDimensions(bytes.NewReader(data))
	if err != nil || w != 480 || h != 640 {
		t.Fatalf("dimensions %dx%d, err %v", w, h, err)
	}
	thumb, err := CreateThumb(DefThumbSize, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if thumb.Len() == 0 {
		t.Fatal("empty thumbnail")
	}
}
