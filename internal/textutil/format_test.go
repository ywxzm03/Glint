package textutil

import "testing"

func TestFormatText(t *testing.T) {
	input := "\r\n first line \r\n\r\n第二行\rthird line\r\n\r\n"
	if got := FormatText(input, true); got != "first line \n\n第二行\nthird line" {
		t.Fatalf("keep paragraphs = %q", got)
	}
	if got := FormatText(input, false); got != "first line \n第二行\nthird line" {
		t.Fatalf("collapse paragraphs = %q", got)
	}
}
