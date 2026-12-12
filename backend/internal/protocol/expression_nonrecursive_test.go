package protocol

import "testing"

func TestInterpolateManifestStringIsSinglePassNonRecursive(t *testing.T) {
	env := map[string]any{
		"request": map[string]any{
			"prompt": "hello {{request.prompt}} world",
		},
	}
	got := interpolateManifestString("prefix={{request.prompt}}&tail={{request.prompt}}", env)
	want := "prefix=hello {{request.prompt}} world&tail=hello {{request.prompt}} world"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
